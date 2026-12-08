package employee

import (
	"strings"
	"unicode"

	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
)

// importField describes one column of the K04 CSV import (HRIS-012): the
// field it fills, the template header and the guide text of the screen.
type importField struct {
	key      httpapi.EmployeeImportField
	header   string
	required bool
	format   string
	example  string
	// salary fields need rbac.EmployeeSalaryManage.
	salary bool
	// aliases are extra headers the auto-mapping recognizes.
	aliases []string
}

// importFields is the template, in column order. Examples are fictitious.
var importFields = []importField{
	{key: httpapi.EmployeeImportFieldEmployeeNumber, header: "Nomor karyawan",
		format: "Huruf, angka, titik, garis miring, tanda hubung, garis bawah (maks. 30). Kosong: nomor berikutnya dibuat otomatis.", example: "00042",
		aliases: []string{"no karyawan", "nomor induk karyawan", "nip"}},
	{key: httpapi.EmployeeImportFieldFullName, header: "Nama lengkap", required: true,
		format: "Teks, maks. 200 karakter.", example: "Budi Santoso", aliases: []string{"nama"}},
	{key: httpapi.EmployeeImportFieldNik, header: "NIK", required: true,
		format: "16 digit. Format kolom sebagai Teks di Excel agar digit tidak berubah.", example: "3174010101900012"},
	{key: httpapi.EmployeeImportFieldBirthPlace, header: "Tempat lahir", format: "Teks, maks. 100 karakter.", example: "Jakarta"},
	{key: httpapi.EmployeeImportFieldBirthDate, header: "Tanggal lahir", format: "YYYY-MM-DD atau DD/MM/YYYY.", example: "1990-01-31",
		aliases: []string{"tgl lahir"}},
	{key: httpapi.EmployeeImportFieldGender, header: "Jenis kelamin", format: "L atau P (laki-laki, perempuan).", example: "L"},
	{key: httpapi.EmployeeImportFieldReligion, header: "Agama",
		format: "Islam, Kristen, Katolik, Hindu, Buddha, Konghucu, atau Lainnya.", example: "Islam"},
	{key: httpapi.EmployeeImportFieldMaritalStatus, header: "Status pernikahan",
		format: "Belum kawin, Kawin, Cerai hidup, atau Cerai mati.", example: "Kawin", aliases: []string{"status perkawinan"}},
	{key: httpapi.EmployeeImportFieldEmail, header: "Email", required: true,
		format: "Alamat email, unik per perusahaan.", example: "budi.santoso@contoh.co.id", aliases: []string{"e-mail"}},
	{key: httpapi.EmployeeImportFieldPhone, header: "Nomor HP",
		format: "Angka, boleh diawali + dan berisi spasi atau tanda hubung, 6–20 karakter.", example: "081234567890",
		aliases: []string{"no hp", "telepon", "nomor telepon"}},
	{key: httpapi.EmployeeImportFieldAddress, header: "Alamat", format: "Teks, maks. 500 karakter.", example: "Jl. Merdeka No. 1, Jakarta"},
	{key: httpapi.EmployeeImportFieldJoinDate, header: "Tanggal masuk", required: true,
		format: "YYYY-MM-DD atau DD/MM/YYYY. Jabatan awal berlaku sejak tanggal ini.", example: "2026-01-05",
		aliases: []string{"tgl masuk", "tanggal bergabung"}},
	{key: httpapi.EmployeeImportFieldEntity, header: "Entitas", required: true,
		format: "Nama legal entitas, persis seperti di Pengaturan (tanpa beda huruf besar).", example: "PT Nusantara Jaya"},
	{key: httpapi.EmployeeImportFieldBranch, header: "Cabang", required: true,
		format: "Nama cabang di entitas tersebut.", example: "Jakarta Pusat"},
	{key: httpapi.EmployeeImportFieldDepartment, header: "Departemen", format: "Nama departemen.", example: "Keuangan"},
	{key: httpapi.EmployeeImportFieldPosition, header: "Jabatan", format: "Nama jabatan.", example: "Staf keuangan"},
	{key: httpapi.EmployeeImportFieldGrade, header: "Grade", format: "Nama grade.", example: "G3"},
	{key: httpapi.EmployeeImportFieldManagerEmployeeNumber, header: "Nomor karyawan atasan",
		format: "Nomor karyawan atasan yang sudah ada, atau nomor karyawan di baris lain file ini.", example: "00001"},
	{key: httpapi.EmployeeImportFieldWorkPattern, header: "Pola kerja", required: true,
		format: "5 atau 6 (hari kerja seminggu).", example: "5"},
	{key: httpapi.EmployeeImportFieldContractType, header: "Status kerja", required: true,
		format: "PKWTT (tetap), PKWT (kontrak), atau Probation (percobaan).", example: "PKWT",
		aliases: []string{"jenis kontrak", "status karyawan"}},
	{key: httpapi.EmployeeImportFieldContractStartDate, header: "Tanggal mulai kontrak",
		format: "YYYY-MM-DD atau DD/MM/YYYY. Kosong: sama dengan tanggal masuk.", example: "2026-01-05"},
	{key: httpapi.EmployeeImportFieldContractEndDate, header: "Tanggal akhir kontrak",
		format: "Wajib untuk PKWT dan probation, kosong untuk PKWTT.", example: "2026-12-31"},
	{key: httpapi.EmployeeImportFieldNpwp, header: "NPWP",
		format: "16 digit, atau 15 digit format lama; titik dan tanda hubung boleh.", example: "0012345678901000"},
	{key: httpapi.EmployeeImportFieldPtkpStatus, header: "Status PTKP",
		format: "TK/0–TK/3 atau K/0–K/3. Wajib bila NPWP diisi; profil pajak berlaku sejak tanggal masuk.", example: "K/1"},
	{key: httpapi.EmployeeImportFieldBankCode, header: "Kode bank",
		format: "3 digit kode bank. Kode bank, nomor rekening, dan nama pemilik diisi ketiganya atau tidak sama sekali.", example: "014"},
	{key: httpapi.EmployeeImportFieldBankAccountNumber, header: "Nomor rekening", format: "5–20 digit.", example: "1234567890",
		aliases: []string{"no rekening"}},
	{key: httpapi.EmployeeImportFieldBankAccountName, header: "Nama pemilik rekening", format: "Teks, maks. 200 karakter.", example: "Budi Santoso",
		aliases: []string{"atas nama rekening"}},
	{key: httpapi.EmployeeImportFieldBaseSalary, header: "Gaji pokok", salary: true,
		format: "Rupiah penuh per bulan, mis. 12500000 atau 12.500.000. Berlaku sejak tanggal masuk.", example: "12500000"},
	{key: httpapi.EmployeeImportFieldBelowMinWageReason, header: "Alasan di bawah upah minimum", salary: true,
		format: "Wajib bila gaji pokok di bawah upah minimum cabang; maks. 500 karakter.", example: "Pekerja paruh waktu"},
}

var importFieldByKey = func() map[httpapi.EmployeeImportField]importField {
	m := make(map[httpapi.EmployeeImportField]importField, len(importFields))
	for _, f := range importFields {
		m[f.key] = f
	}
	return m
}()

// importFieldByHeader finds the field of a normalized header: the template
// header, the field key or an alias.
var importFieldByHeader = func() map[string]httpapi.EmployeeImportField {
	m := map[string]httpapi.EmployeeImportField{}
	for _, f := range importFields {
		m[normalizeHeader(f.header)] = f.key
		m[normalizeHeader(string(f.key))] = f.key
		for _, a := range f.aliases {
			m[normalizeHeader(a)] = f.key
		}
	}
	return m
}()

// normalizeHeader keeps letters and digits in lower case, so "Nama
// lengkap", "nama_lengkap" and "NAMA LENGKAP" compare equal.
func normalizeHeader(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// importFieldAllowed reports whether the caller may map the field: salary
// fields need employees.salary.manage.
func importFieldAllowed(c Caller, f httpapi.EmployeeImportField) bool {
	def, ok := importFieldByKey[f]
	return ok && (!def.salary || c.Subject.Can(rbac.EmployeeSalaryManage))
}

// importTemplate is the template for the caller.
func importTemplate(c Caller) httpapi.EmployeeImportTemplate {
	out := httpapi.EmployeeImportTemplate{
		Columns: []httpapi.EmployeeImportTemplateColumn{}, MaxRows: importMaxRows, MaxBytes: importMaxBytes,
	}
	for _, f := range importFields {
		if !importFieldAllowed(c, f.key) {
			continue
		}
		out.Columns = append(out.Columns, httpapi.EmployeeImportTemplateColumn{
			Field: f.key, Header: f.header, Required: f.required, Format: f.format, Example: f.example,
		})
	}
	return out
}

// guessMapping maps each header to the field it names, skipping fields the
// caller may not map and fields already taken by an earlier column.
func guessMapping(c Caller, headers []string) []*httpapi.EmployeeImportField {
	out := make([]*httpapi.EmployeeImportField, len(headers))
	taken := map[httpapi.EmployeeImportField]bool{}
	for i, h := range headers {
		f, ok := importFieldByHeader[normalizeHeader(h)]
		if !ok || taken[f] || !importFieldAllowed(c, f) {
			continue
		}
		taken[f] = true
		out[i] = &f
	}
	return out
}

// missingFields lists the required fields no column maps to.
func missingFields(mapping []*httpapi.EmployeeImportField) []httpapi.EmployeeImportField {
	mapped := map[httpapi.EmployeeImportField]bool{}
	for _, f := range mapping {
		if f != nil {
			mapped[*f] = true
		}
	}
	out := []httpapi.EmployeeImportField{}
	for _, f := range importFields {
		if f.required && !mapped[f.key] {
			out = append(out, f.key)
		}
	}
	return out
}
