package employee

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/mohammadalviyan/hris/backend/internal/audit"
	"github.com/mohammadalviyan/hris/backend/internal/employee/employeedb"
	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
	"github.com/mohammadalviyan/hris/backend/internal/storage"
)

// Uploads go straight from the browser to object storage in two steps
// (docs/04-api.md): POST /employees/{id}/uploads signs a PUT URL and
// records the pending object in employee_uploads; the second call
// (document, contract, photo) claims it once, after checking the object
// arrived with the announced size.

const (
	maxUploadBytes = 10 << 20
	maxPhotoBytes  = 2 << 20
)

var fileExtensions = map[httpapi.UploadRequestContentType]string{
	httpapi.UploadRequestContentTypeApplicationPdf: ".pdf",
	httpapi.UploadRequestContentTypeImageJpeg:      ".jpg",
	httpapi.UploadRequestContentTypeImagePng:       ".png",
}

// CreateUpload signs an upload URL for one file of the employee.
func (s *Service) CreateUpload(ctx context.Context, c Caller, id uuid.UUID, in httpapi.UploadRequest) (httpapi.UploadTicket, error) {
	var out httpapi.UploadTicket
	err := s.inTx(ctx, c, func(t *txn) error {
		pl, err := s.reach(ctx, t, c, rbac.EmployeesManage, id)
		if err != nil {
			return err
		}
		// Documents and contract documents are personal documents
		// (decision #19).
		if in.Purpose != httpapi.UploadPurposePhoto && !allows(c, rbac.EmployeeDocumentsView, pl) {
			return httpapi.NewForbiddenError("Dokumen pribadi hanya untuk Super Admin dan HR Admin.")
		}
		var errs []httpapi.FieldError
		name := strings.TrimSpace(in.FileName)
		if name == "" {
			errs = append(errs, required("file_name"))
		} else if utf8.RuneCountInString(name) > 200 {
			errs = append(errs, fieldError("file_name", httpapi.FieldCodeInvalid, "Nama file maksimal 200 karakter."))
		}
		ext, ok := fileExtensions[in.ContentType]
		if !ok {
			errs = append(errs, fieldError("content_type", httpapi.FieldCodeInvalid, "Hanya PDF, JPG, atau PNG."))
		}
		limit := int64(maxUploadBytes)
		if in.Purpose == httpapi.UploadPurposePhoto {
			limit = maxPhotoBytes
			if in.ContentType == httpapi.UploadRequestContentTypeApplicationPdf {
				errs = append(errs, fieldError("content_type", httpapi.FieldCodeInvalid, "Foto harus JPG atau PNG."))
			}
		}
		if in.SizeBytes < 1 || in.SizeBytes > limit {
			errs = append(errs, fieldError("size_bytes", httpapi.FieldCodeInvalid,
				fmt.Sprintf("Ukuran file maksimal %d MB.", limit>>20)))
		}
		if len(errs) > 0 {
			return invalid(errs...)
		}
		if s.store == nil {
			return errNoStorage
		}
		key := fmt.Sprintf("tenants/%s/employees/%s/%s/%s%s", c.Tenant.ID, id, in.Purpose, uuid.New(), ext)
		u, headers, exp, err := s.store.PresignPut(key, string(in.ContentType), in.SizeBytes, uploadTTL)
		if err != nil {
			return fmt.Errorf("employee: presign upload: %w", err)
		}
		if err := t.q.InsertUpload(ctx, employeedb.InsertUploadParams{
			TenantID: c.Tenant.ID, EmployeeID: id, Purpose: string(in.Purpose), ObjectKey: key, FileName: name,
			ContentType: string(in.ContentType), SizeBytes: in.SizeBytes, ExpiresAt: exp, CreatedBy: c.createdBy(),
		}); err != nil {
			return fmt.Errorf("employee: insert upload: %w", err)
		}
		out = httpapi.UploadTicket{
			Method: httpapi.UploadTicketMethodPUT, UploadURL: u, Headers: headers, ObjectKey: key, ExpiresAt: exp,
		}
		return nil
	})
	return out, err
}

// claimUpload attaches an uploaded object to its record once. A problem
// with the key is a field error under field; err is for failures.
func (s *Service) claimUpload(ctx context.Context, t *txn, employeeID uuid.UUID, purpose httpapi.UploadPurpose, key, field string) (employeedb.EmployeeUpload, *httpapi.FieldError, error) {
	fail := func(msg string) (employeedb.EmployeeUpload, *httpapi.FieldError, error) {
		fe := fieldError(field, httpapi.FieldCodeInvalid, msg)
		return employeedb.EmployeeUpload{}, &fe, nil
	}
	up, err := t.q.GetUploadForUse(ctx, employeedb.GetUploadForUseParams{ObjectKey: key, EmployeeID: employeeID, Purpose: string(purpose)})
	if isNoRows(err) {
		return fail("File tidak ditemukan. Unggah ulang file.")
	}
	if err != nil {
		return up, nil, fmt.Errorf("employee: upload: %w", err)
	}
	if up.UsedAt != nil {
		return fail("File ini sudah dipakai. Unggah ulang file.")
	}
	if s.now().After(up.CreatedAt.Add(uploadClaimWindow)) {
		return fail("Unggahan sudah kedaluwarsa. Unggah ulang file.")
	}
	if s.store == nil {
		return up, nil, errNoStorage
	}
	info, err := s.store.Stat(ctx, key)
	if errors.Is(err, storage.ErrNotFound) {
		return fail("File belum selesai diunggah.")
	}
	if err != nil {
		return up, nil, fmt.Errorf("employee: stat upload: %w", err)
	}
	if info.Size != up.SizeBytes {
		return fail("Ukuran file tidak sesuai dengan yang diminta. Unggah ulang file.")
	}
	if err := t.q.MarkUploadUsed(ctx, up.ID); err != nil {
		return up, nil, fmt.Errorf("employee: mark upload: %w", err)
	}
	return up, nil, nil
}

func documentOut(d employeedb.EmployeeDocument) httpapi.EmployeeDocument {
	return httpapi.EmployeeDocument{
		ID: d.ID, Type: httpapi.DocumentType(d.Type), FileName: d.FileName, ContentType: d.ContentType,
		SizeBytes: d.SizeBytes, ExpiresAt: apiDatePtr(d.ExpiresAt), CreatedAt: d.CreatedAt,
	}
}

type documentSnapshot struct {
	Type      string  `json:"type"`
	FileName  string  `json:"file_name"`
	SizeBytes int64   `json:"size_bytes"`
	ExpiresAt *string `json:"expires_at,omitempty"`
}

func documentSnap(d employeedb.EmployeeDocument) documentSnapshot {
	var exp *string
	if d.ExpiresAt != nil {
		exp = strPtr(d.ExpiresAt.Format(time.DateOnly))
	}
	return documentSnapshot{Type: d.Type, FileName: d.FileName, SizeBytes: d.SizeBytes, ExpiresAt: exp}
}

// ListDocuments returns the personal documents (Super Admin, HR Admin).
func (s *Service) ListDocuments(ctx context.Context, c Caller, id uuid.UUID) ([]httpapi.EmployeeDocument, error) {
	out := []httpapi.EmployeeDocument{}
	err := s.inTx(ctx, c, func(t *txn) error {
		if _, err := s.reach(ctx, t, c, rbac.EmployeeDocumentsView, id); err != nil {
			return err
		}
		rows, err := t.q.ListDocuments(ctx, id)
		if err != nil {
			return fmt.Errorf("employee: documents: %w", err)
		}
		for _, d := range rows {
			out = append(out, documentOut(d))
		}
		return nil
	})
	return out, err
}

// CreateDocument records an uploaded object as a document.
func (s *Service) CreateDocument(ctx context.Context, c Caller, id uuid.UUID, in httpapi.EmployeeDocumentCreate) (httpapi.EmployeeDocument, error) {
	var out httpapi.EmployeeDocument
	err := s.inTx(ctx, c, func(t *txn) error {
		pl, err := s.reach(ctx, t, c, rbac.EmployeesManage, id)
		if err != nil {
			return err
		}
		if !allows(c, rbac.EmployeeDocumentsView, pl) {
			return httpapi.NewForbiddenError("Dokumen pribadi hanya untuk Super Admin dan HR Admin.")
		}
		up, ferr, err := s.claimUpload(ctx, t, id, httpapi.UploadPurposeDocument, in.ObjectKey, "object_key")
		if err != nil {
			return err
		}
		if ferr != nil {
			return invalid(*ferr)
		}
		d, err := t.q.InsertDocument(ctx, employeedb.InsertDocumentParams{
			TenantID: c.Tenant.ID, EmployeeID: id, Type: string(in.Type), ObjectKey: up.ObjectKey,
			FileName: up.FileName, ContentType: up.ContentType, SizeBytes: up.SizeBytes,
			ExpiresAt: dayPtr(in.ExpiresAt), CreatedBy: c.createdBy(),
		})
		if err != nil {
			return fmt.Errorf("employee: insert document: %w", err)
		}
		out = documentOut(d)
		return writeAudit(ctx, t, c, id, audit.Entry{
			Action: ActionDocumentCreate, EntityType: auditEntityDocument, EntityID: d.ID, After: documentSnap(d),
		})
	})
	return out, err
}

var errDocumentNotFound = httpapi.NewNotFoundError("Dokumen tidak ditemukan.")

// DeleteDocument removes the document record. The object stays in storage;
// cleaning up unreferenced objects is a follow-up (docs/08-decisions.md).
func (s *Service) DeleteDocument(ctx context.Context, c Caller, id, documentID uuid.UUID) error {
	return s.inTx(ctx, c, func(t *txn) error {
		pl, err := s.reach(ctx, t, c, rbac.EmployeesManage, id)
		if err != nil {
			return err
		}
		if !allows(c, rbac.EmployeeDocumentsView, pl) {
			return httpapi.NewForbiddenError("Dokumen pribadi hanya untuk Super Admin dan HR Admin.")
		}
		d, err := t.q.GetDocument(ctx, employeedb.GetDocumentParams{ID: documentID, EmployeeID: id})
		if isNoRows(err) {
			return errDocumentNotFound
		}
		if err != nil {
			return fmt.Errorf("employee: document: %w", err)
		}
		if err := t.q.DeleteDocument(ctx, documentID); err != nil {
			return fmt.Errorf("employee: delete document: %w", err)
		}
		return writeAudit(ctx, t, c, id, audit.Entry{
			Action: ActionDocumentDelete, EntityType: auditEntityDocument, EntityID: documentID, Before: documentSnap(d),
		})
	})
}

// DownloadDocument signs a download URL and audits it.
func (s *Service) DownloadDocument(ctx context.Context, c Caller, id, documentID uuid.UUID) (httpapi.DownloadTicket, error) {
	var out httpapi.DownloadTicket
	err := s.inTx(ctx, c, func(t *txn) error {
		if _, err := s.reach(ctx, t, c, rbac.EmployeeDocumentsView, id); err != nil {
			return err
		}
		d, err := t.q.GetDocument(ctx, employeedb.GetDocumentParams{ID: documentID, EmployeeID: id})
		if isNoRows(err) {
			return errDocumentNotFound
		}
		if err != nil {
			return fmt.Errorf("employee: document: %w", err)
		}
		if s.store == nil {
			return errNoStorage
		}
		u, exp, err := s.store.PresignGet(d.ObjectKey, d.FileName, downloadTTL)
		if err != nil {
			return fmt.Errorf("employee: presign document: %w", err)
		}
		out = httpapi.DownloadTicket{URL: u, ExpiresAt: exp}
		return writeAudit(ctx, t, c, id, audit.Entry{
			Action: ActionDocumentDownload, EntityType: auditEntityDocument, EntityID: documentID,
			After: map[string]any{"employee_id": id, "type": d.Type},
		})
	})
	return out, err
}
