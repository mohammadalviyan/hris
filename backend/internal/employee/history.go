package employee

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/mohammadalviyan/hris/backend/internal/employee/employeedb"
	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
)

// The history tab (K02 "Riwayat perubahan") reads the employee's audit
// entries and turns their masked snapshots into a field diff. Only fields
// listed in a catalog below leave the server: a key added to a snapshot
// later stays hidden until it is added here on purpose.

const (
	kindText      = httpapi.EmployeeHistoryChangeKindText
	kindDate      = httpapi.EmployeeHistoryChangeKindDate
	kindSensitive = httpapi.EmployeeHistoryChangeKindSensitive

	actorSystem  = "Sistem"
	actorUnknown = "Pengguna tidak dikenal"
	refDeleted   = "(sudah dihapus)"
)

// historyActions are the actions the history shows, in the contract's
// order. Salary actions need employees.salary.view and document actions
// employees.documents.view on the employee.
var (
	historyActionsAll = []string{
		ActionCreate, ActionUpdate, ActionReveal, ActionJobCreate, ActionContractCreate,
		ActionFamilyReplace, ActionTaxProfileSet, ActionBpjsSet,
		ActionBankAccountCreate, ActionBankAccountUpdate, ActionBankAccountDelete,
	}
	historyActionsSalary    = []string{ActionSalaryCreate}
	historyActionsDocuments = []string{ActionContractDownload, ActionDocumentCreate, ActionDocumentDelete, ActionDocumentDownload}
)

// historyView is what the caller may see of one employee's history.
type historyView struct {
	salary    bool
	documents bool
}

func (v historyView) actions() []string {
	out := append([]string{}, historyActionsAll...)
	if v.salary {
		out = append(out, historyActionsSalary...)
	}
	if v.documents {
		out = append(out, historyActionsDocuments...)
	}
	return out
}

// fieldSpec is one field of a snapshot that the history may show.
type fieldSpec struct {
	// key is the JSON key in the snapshot; empty means the whole snapshot
	// (the family list).
	key   string
	field string
	label string
	kind  httpapi.EmployeeHistoryChangeKind
	// render turns the decoded JSON value into display text; nil is plain
	// text.
	render func(v any, refs map[uuid.UUID]string) *string
	// ref marks a uuid naming another row, resolved to its name.
	ref bool
	// documentsOnly fields need employees.documents.view.
	documentsOnly bool
}

var (
	genderLabels  = map[string]string{"male": "Laki-laki", "female": "Perempuan"}
	religionLabel = map[string]string{
		"islam": "Islam", "protestant": "Kristen Protestan", "catholic": "Katolik", "hindu": "Hindu",
		"buddhist": "Buddha", "confucian": "Konghucu", "other": "Lainnya",
	}
	maritalLabels = map[string]string{"single": "Belum menikah", "married": "Menikah", "divorced": "Cerai hidup", "widowed": "Cerai mati"}
	statusLabels  = map[string]string{"active": "Aktif", "inactive": "Nonaktif"}
	contractTypes = map[string]string{"pkwtt": "PKWTT", "pkwt": "PKWT", "probation": "Masa percobaan"}
	workPatterns  = map[string]string{"5_day": "5 hari kerja", "6_day": "6 hari kerja"}
	documentTypes = map[string]string{
		"ktp": "KTP", "kk": "Kartu keluarga", "npwp": "NPWP", "ijazah": "Ijazah",
		"certificate": "Sertifikat", "health": "Surat kesehatan", "other": "Lainnya",
	}
	relationLabels = map[string]string{"spouse": "Suami/istri", "child": "Anak", "parent": "Orang tua", "sibling": "Saudara", "other": "Lainnya"}
	//nolint:gosec // G101: UI labels, not credentials
	revealLabels = map[string]string{"nik": "NIK ditampilkan", "npwp": "NPWP ditampilkan", "bank_account": "Nomor rekening ditampilkan"}
)

var (
	employeeFields = []fieldSpec{
		{key: "employee_number", field: "employee_number", label: "Nomor karyawan", kind: kindText},
		{key: "full_name", field: "full_name", label: "Nama lengkap", kind: kindText},
		{key: "nik_masked", field: "nik", label: "NIK", kind: kindSensitive},
		{key: "email", field: "email", label: "Email", kind: kindText},
		{key: "birth_place", field: "birth_place", label: "Tempat lahir", kind: kindText},
		{key: "birth_date", field: "birth_date", label: "Tanggal lahir", kind: kindDate},
		{key: "gender", field: "gender", label: "Jenis kelamin", kind: kindText, render: enumOf(genderLabels)},
		{key: "religion", field: "religion", label: "Agama", kind: kindText, render: enumOf(religionLabel)},
		{key: "marital_status", field: "marital_status", label: "Status pernikahan", kind: kindText, render: enumOf(maritalLabels)},
		{key: "phone", field: "phone", label: "Nomor HP", kind: kindText},
		{key: "address", field: "address", label: "Alamat", kind: kindText},
		{key: "has_photo", field: "photo", label: "Foto", kind: kindText, render: boolOf("Ada", "Tidak ada")},
		{key: "join_date", field: "join_date", label: "Tanggal masuk", kind: kindDate},
		{key: "status", field: "status", label: "Status", kind: kindText, render: enumOf(statusLabels)},
		{key: "end_date", field: "end_date", label: "Tanggal berhenti", kind: kindDate},
		{key: "end_reason", field: "end_reason", label: "Alasan berhenti", kind: kindText},
	}
	jobFields = []fieldSpec{
		{key: "entity_id", field: "job.entity", label: "Entitas", kind: kindText, ref: true},
		{key: "branch_id", field: "job.branch", label: "Cabang", kind: kindText, ref: true},
		{key: "department_id", field: "job.department", label: "Departemen", kind: kindText, ref: true},
		{key: "position_id", field: "job.position", label: "Jabatan", kind: kindText, ref: true},
		{key: "grade_id", field: "job.grade", label: "Grade", kind: kindText, ref: true},
		{key: "manager_employee_id", field: "job.manager", label: "Atasan", kind: kindText, ref: true},
		{key: "work_pattern", field: "job.work_pattern", label: "Pola kerja", kind: kindText, render: enumOf(workPatterns)},
	}
	contractFields = []fieldSpec{
		{key: "type", field: "contract.type", label: "Jenis kontrak", kind: kindText, render: enumOf(contractTypes)},
		{key: "start_date", field: "contract.start_date", label: "Tanggal mulai", kind: kindDate},
		{key: "end_date", field: "contract.end_date", label: "Tanggal berakhir", kind: kindDate},
		{key: "has_document", field: "contract.document", label: "Dokumen kontrak", kind: kindText, render: boolOf("Ada", "Tidak ada"), documentsOnly: true},
	}
	familyFields = []fieldSpec{
		{field: "family", label: "Anggota keluarga", kind: kindText, render: familyList},
	}
	taxFields = []fieldSpec{
		{key: "npwp_masked", field: "tax.npwp", label: "NPWP", kind: kindSensitive},
		{key: "ptkp_status", field: "tax.ptkp_status", label: "Status PTKP", kind: kindText},
	}
	bpjsFields = []fieldSpec{
		{key: "bpjs_tk_number", field: "bpjs.tk_number", label: "Nomor BPJS Ketenagakerjaan", kind: kindText},
		{key: "bpjs_kes_number", field: "bpjs.kes_number", label: "Nomor BPJS Kesehatan", kind: kindText},
		{key: "jp_enrolled", field: "bpjs.jp_enrolled", label: "Ikut Jaminan Pensiun", kind: kindText, render: boolOf("Ya", "Tidak")},
		{key: "extra_family_count", field: "bpjs.extra_family_count", label: "Anggota keluarga tambahan BPJS Kesehatan", kind: kindText},
	}
	bankFields = []fieldSpec{
		{key: "bank_code", field: "bank_account.bank_code", label: "Kode bank", kind: kindText},
		{key: "account_name", field: "bank_account.account_name", label: "Nama pemilik rekening", kind: kindText},
		{key: "account_number_masked", field: "bank_account.account_number", label: "Nomor rekening", kind: kindSensitive},
		{key: "is_primary", field: "bank_account.is_primary", label: "Rekening utama", kind: kindText, render: boolOf("Ya", "Tidak")},
	}
	documentFields = []fieldSpec{
		{key: "type", field: "document.type", label: "Jenis dokumen", kind: kindText, render: enumOf(documentTypes)},
		{key: "file_name", field: "document.file_name", label: "Nama file", kind: kindText},
		{key: "expires_at", field: "document.expires_at", label: "Berlaku sampai", kind: kindDate},
	}
	salaryFields = []fieldSpec{
		{key: "below_min_wage", field: "salary.below_min_wage", label: "Di bawah upah minimum", kind: kindText, render: boolOf("Ya", "Tidak")},
		{key: "below_min_wage_reason", field: "salary.below_min_wage_reason", label: "Alasan di bawah upah minimum", kind: kindText},
	}
)

// historyFields maps an action to the fields its snapshots may show.
// Reveals and downloads show none.
var historyFields = map[string][]fieldSpec{
	ActionCreate:            employeeFields,
	ActionUpdate:            employeeFields,
	ActionJobCreate:         jobFields,
	ActionContractCreate:    contractFields,
	ActionFamilyReplace:     familyFields,
	ActionTaxProfileSet:     taxFields,
	ActionBpjsSet:           bpjsFields,
	ActionBankAccountCreate: bankFields,
	ActionBankAccountUpdate: bankFields,
	ActionBankAccountDelete: bankFields,
	ActionDocumentCreate:    documentFields,
	ActionDocumentDelete:    documentFields,
	ActionSalaryCreate:      salaryFields,
}

var historyLabels = map[string]string{
	ActionCreate:            "Karyawan ditambahkan",
	ActionUpdate:            "Data karyawan diubah",
	ActionReveal:            "Data sensitif ditampilkan",
	ActionJobCreate:         "Jabatan baru dicatat",
	ActionContractCreate:    "Kontrak ditambahkan",
	ActionContractDownload:  "Dokumen kontrak diunduh",
	ActionFamilyReplace:     "Data keluarga diubah",
	ActionTaxProfileSet:     "Profil pajak diubah",
	ActionBpjsSet:           "Data BPJS diubah",
	ActionBankAccountCreate: "Rekening ditambahkan",
	ActionBankAccountUpdate: "Rekening diubah",
	ActionBankAccountDelete: "Rekening dihapus",
	ActionDocumentCreate:    "Dokumen diunggah",
	ActionDocumentDelete:    "Dokumen dihapus",
	ActionDocumentDownload:  "Dokumen diunduh",
	ActionSalaryCreate:      "Gaji baru dicatat",
}

// ListHistory returns one page of the employee's history, newest first.
// Reach and permission follow GET /employees/{id}; salary and document
// entries are dropped for callers who may not see them.
func (s *Service) ListHistory(ctx context.Context, c Caller, id uuid.UUID, p httpapi.ListEmployeeHistoryParams) (httpapi.EmployeeHistoryPage, error) {
	out := httpapi.EmployeeHistoryPage{Items: []httpapi.EmployeeHistoryEntry{}}
	limit := defaultPageSize
	if p.Limit != nil {
		limit = int(*p.Limit)
	}
	var curAt *time.Time
	var curID *uuid.UUID
	if p.Cursor != nil {
		at, cid, ok := decodeHistoryCursor(*p.Cursor)
		if !ok {
			return out, invalid(fieldError("cursor", httpapi.FieldCodeInvalid,
				"Cursor tidak berlaku. Muat ulang riwayat dari halaman pertama."))
		}
		curAt, curID = &at, &cid
	}
	err := s.inTx(ctx, c, func(t *txn) error {
		pl, err := s.reach(ctx, t, c, rbac.EmployeesView, id)
		if err != nil {
			return err
		}
		view := historyView{
			salary:    allows(c, rbac.EmployeeSalaryView, pl),
			documents: allows(c, rbac.EmployeeDocumentsView, pl),
		}
		rows, err := t.q.ListHistory(ctx, employeedb.ListHistoryParams{
			TenantID: c.Tenant.ID, EmployeeID: &id, Actions: view.actions(),
			CursorAt: curAt, CursorID: curID, PageSize: int32(limit + 1), //nolint:gosec // G115: limit is at most 100
		})
		if err != nil {
			return fmt.Errorf("employee: history: %w", err)
		}
		if len(rows) > limit {
			rows = rows[:limit]
			last := rows[limit-1]
			next := encodeHistoryCursor(last.At, last.ID)
			out.NextCursor = &next
		}
		entries := make([]historyEntry, 0, len(rows))
		for _, r := range rows {
			e, err := decodeHistoryEntry(r)
			if err != nil {
				return err
			}
			entries = append(entries, e)
		}
		refs, err := historyRefs(ctx, t, entries)
		if err != nil {
			return err
		}
		for _, e := range entries {
			out.Items = append(out.Items, e.render(view, refs))
		}
		return nil
	})
	return out, err
}

// historyEntry is an audit row with its snapshots decoded.
type historyEntry struct {
	row           employeedb.ListHistoryRow
	before, after any
}

func decodeHistoryEntry(r employeedb.ListHistoryRow) (historyEntry, error) {
	e := historyEntry{row: r}
	var err error
	if e.before, err = decodeSnapshot(r.Before); err != nil {
		return e, fmt.Errorf("employee: history %s before: %w", r.ID, err)
	}
	if e.after, err = decodeSnapshot(r.After); err != nil {
		return e, fmt.Errorf("employee: history %s after: %w", r.ID, err)
	}
	return e, nil
}

// decodeSnapshot decodes jsonb keeping numbers exact (json.Number).
func decodeSnapshot(b []byte) (any, error) {
	if len(b) == 0 {
		return nil, nil
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var v any
	if err := d.Decode(&v); err != nil {
		return nil, err
	}
	return v, nil
}

// historyRefs loads the names of the rows job snapshots refer to.
func historyRefs(ctx context.Context, t *txn, entries []historyEntry) (map[uuid.UUID]string, error) {
	seen := map[uuid.UUID]bool{}
	var ids []uuid.UUID
	for _, e := range entries {
		for _, spec := range historyFields[e.row.Action] {
			if !spec.ref {
				continue
			}
			for _, snap := range []any{e.before, e.after} {
				if id, ok := uuidOf(lookup(snap, spec.key)); ok && !seen[id] {
					seen[id] = true
					ids = append(ids, id)
				}
			}
		}
	}
	refs := map[uuid.UUID]string{}
	if len(ids) == 0 {
		return refs, nil
	}
	rows, err := t.q.HistoryRefNames(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("employee: history names: %w", err)
	}
	for _, r := range rows {
		refs[r.ID] = r.Name
	}
	return refs, nil
}

func (e historyEntry) render(v historyView, refs map[uuid.UUID]string) httpapi.EmployeeHistoryEntry {
	r := e.row
	out := httpapi.EmployeeHistoryEntry{
		ID: r.ID, At: r.At, Action: httpapi.EmployeeHistoryAction(r.Action),
		Label: e.label(), Detail: e.detail(), Changes: []httpapi.EmployeeHistoryChange{},
		Actor: httpapi.EmployeeHistoryActor{UserID: r.ActorUserID, Name: actorSystem},
	}
	if r.ActorUserID != nil {
		out.Actor.Name = r.ActorName
		if out.Actor.Name == "" {
			out.Actor.Name = actorUnknown
		}
	}
	for _, spec := range historyFields[r.Action] {
		if spec.documentsOnly && !v.documents {
			continue
		}
		before, after := spec.value(e.before, refs), spec.value(e.after, refs)
		if equalPtr(before, after) {
			continue
		}
		out.Changes = append(out.Changes, httpapi.EmployeeHistoryChange{
			Field: spec.field, Label: spec.label, Kind: spec.kind, Before: before, After: after,
		})
	}
	return out
}

func (e historyEntry) label() string {
	switch e.row.Action {
	case ActionReveal:
		if l, ok := revealLabels[stringAt(e.after, "field")]; ok {
			return l
		}
	case ActionUpdate:
		from, to := stringAt(e.before, "status"), stringAt(e.after, "status")
		switch {
		case from == "active" && to == "inactive":
			return "Karyawan dinonaktifkan"
		case from == "inactive" && to == "active":
			return "Karyawan diaktifkan kembali"
		}
	case ActionContractCreate:
		if stringAt(e.after, "extension_of_id") != "" {
			return "Kontrak diperpanjang"
		}
	}
	return historyLabels[e.row.Action]
}

// detail names the object involved, without sensitive data.
func (e historyEntry) detail() *string {
	pick := func(key string) string {
		if v := stringAt(e.after, key); v != "" {
			return v
		}
		return stringAt(e.before, key)
	}
	switch e.row.Action {
	case ActionJobCreate, ActionTaxProfileSet, ActionSalaryCreate:
		if d, err := time.Parse(time.DateOnly, stringAt(e.after, "effective_from")); err == nil {
			return strPtr("Berlaku mulai " + formatDate(d))
		}
	case ActionBankAccountCreate, ActionBankAccountUpdate, ActionBankAccountDelete:
		if b := pick("bank_code"); b != "" {
			return strPtr("Kode bank " + b)
		}
	case ActionDocumentCreate, ActionDocumentDelete, ActionDocumentDownload:
		if l, ok := documentTypes[pick("type")]; ok {
			return strPtr(l)
		}
	}
	return nil
}

func (spec fieldSpec) value(snap any, refs map[uuid.UUID]string) *string {
	v := snap
	if spec.key != "" {
		v = lookup(snap, spec.key)
	}
	if v == nil {
		return nil
	}
	if spec.ref {
		id, ok := uuidOf(v)
		if !ok {
			return nil
		}
		if name, ok := refs[id]; ok {
			return strPtr(name)
		}
		return strPtr(refDeleted)
	}
	if spec.render != nil {
		return spec.render(v, refs)
	}
	return plainText(v)
}

func lookup(snap any, key string) any {
	m, ok := snap.(map[string]any)
	if !ok {
		return nil
	}
	return m[key]
}

func stringAt(snap any, key string) string {
	s, _ := lookup(snap, key).(string)
	return s
}

func uuidOf(v any) (uuid.UUID, bool) {
	s, ok := v.(string)
	if !ok {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(s)
	return id, err == nil
}

// plainText shows strings and numbers; empty strings count as no value.
func plainText(v any) *string {
	switch x := v.(type) {
	case string:
		if strings.TrimSpace(x) == "" {
			return nil
		}
		return strPtr(x)
	case json.Number:
		return strPtr(x.String())
	case bool:
		return boolOf("Ya", "Tidak")(x, nil)
	}
	return nil
}

func enumOf(labels map[string]string) func(any, map[uuid.UUID]string) *string {
	return func(v any, _ map[uuid.UUID]string) *string {
		s, ok := v.(string)
		if !ok || s == "" {
			return nil
		}
		if l, ok := labels[s]; ok {
			return strPtr(l)
		}
		return strPtr(s)
	}
}

func boolOf(yes, no string) func(any, map[uuid.UUID]string) *string {
	return func(v any, _ map[uuid.UUID]string) *string {
		b, ok := v.(bool)
		if !ok {
			return nil
		}
		if b {
			return strPtr(yes)
		}
		return strPtr(no)
	}
}

// familyList shows the family snapshot as "Siti (Suami/istri), Budi (Anak)".
func familyList(v any, _ map[uuid.UUID]string) *string {
	items, ok := v.([]any)
	if !ok || len(items) == 0 {
		return nil
	}
	parts := make([]string, 0, len(items))
	for _, it := range items {
		name := stringAt(it, "name")
		rel := stringAt(it, "relation")
		if l, ok := relationLabels[rel]; ok {
			rel = l
		}
		parts = append(parts, fmt.Sprintf("%s (%s)", name, rel))
	}
	return strPtr(strings.Join(parts, ", "))
}

func equalPtr(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// History cursors are opaque: base64url of "h1|<at RFC 3339 nano>|<id>",
// the last entry of the previous page.
const historyCursorVersion = "h1"

func encodeHistoryCursor(at time.Time, id uuid.UUID) string {
	raw := historyCursorVersion + "|" + at.UTC().Format(time.RFC3339Nano) + "|" + id.String()
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func decodeHistoryCursor(c string) (time.Time, uuid.UUID, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil {
		return time.Time{}, uuid.Nil, false
	}
	parts := strings.Split(string(raw), "|")
	if len(parts) != 3 || parts[0] != historyCursorVersion {
		return time.Time{}, uuid.Nil, false
	}
	at, err := time.Parse(time.RFC3339Nano, parts[1])
	if err != nil {
		return time.Time{}, uuid.Nil, false
	}
	id, err := uuid.Parse(parts[2])
	if err != nil {
		return time.Time{}, uuid.Nil, false
	}
	return at, id, true
}
