package handlers

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/tlud/fossboooks/backend/internal/models"
)

const maxAttachmentSize = 10 << 20 // 10 MB

const attachmentColumns = `a.id, a.entity_type, a.entity_id, a.file_name, a.content_type,
	a.size_bytes, a.uploaded_by,
	COALESCE(NULLIF(u.full_name, ''), u.username, '') AS uploader_name, a.created_at`

const attachmentFrom = ` FROM attachments a LEFT JOIN users u ON u.id = a.uploaded_by`

func scanAttachment(row interface{ Scan(...any) error }) (models.Attachment, error) {
	var a models.Attachment
	err := row.Scan(&a.ID, &a.EntityType, &a.EntityID, &a.FileName, &a.ContentType,
		&a.SizeBytes, &a.UploadedBy, &a.UploaderName, &a.CreatedAt)
	return a, err
}

func validAttachmentEntityType(entityType string) bool {
	switch entityType {
	case "customer", "vendor", "invoice", "estimate", "bill", "purchase_order", "item",
		"account", "employee", "paycheck", "bank_transaction", "company":
		return true
	}
	return false
}

// safeAttachmentFilename keeps a stored filename usable in a quoted
// Content-Disposition header (no paths, quotes or control characters).
func safeAttachmentFilename(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r == '"' || r == '\\' {
			return '_'
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "" {
		return "attachment"
	}
	return name
}

func safeAttachmentContentType(contentType string) string {
	contentType = strings.ReplaceAll(strings.ReplaceAll(contentType, "\r", ""), "\n", "")
	contentType = strings.TrimSpace(contentType)
	if contentType == "" {
		return "application/octet-stream"
	}
	return contentType
}

// ListAttachments returns attachment metadata only; file contents are never
// included in a JSON response.
func (h *Handler) ListAttachments(w http.ResponseWriter, r *http.Request) {
	query := `SELECT ` + attachmentColumns + attachmentFrom + ` WHERE 1=1`
	args := []any{}

	entityType := r.URL.Query().Get("entity_type")
	if entityType != "" {
		args = append(args, entityType)
		query += fmt.Sprintf(` AND a.entity_type=$%d`, len(args))
	}
	if raw := r.URL.Query().Get("entity_id"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id < 0 {
			writeError(w, http.StatusBadRequest, "invalid entity_id")
			return
		}
		args = append(args, id)
		query += fmt.Sprintf(` AND a.entity_id=$%d`, len(args))
	}
	query += ` ORDER BY a.id DESC LIMIT 500`

	rows, err := h.DB.Query(r.Context(), query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	out := []models.Attachment{}
	for rows.Next() {
		a, err := scanAttachment(rows)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		out = append(out, a)
	}
	writeJSON(w, http.StatusOK, out)
}

// GetAttachment returns metadata for a single attachment.
func (h *Handler) GetAttachment(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	a, err := scanAttachment(h.DB.QueryRow(r.Context(),
		`SELECT `+attachmentColumns+attachmentFrom+` WHERE a.id=$1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "attachment not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, a)
}

// UploadAttachment accepts multipart/form-data with entity_type, entity_id and
// file fields and stores the file bytes in BYTEA.
func (h *Handler) UploadAttachment(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxAttachmentSize+(1<<20))
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "invalid multipart form or file too large")
		return
	}

	entityType := strings.TrimSpace(r.FormValue("entity_type"))
	if !validAttachmentEntityType(entityType) {
		writeError(w, http.StatusBadRequest, "invalid entity_type")
		return
	}
	rawID := strings.TrimSpace(r.FormValue("entity_id"))
	entityID, err := strconv.ParseInt(rawID, 10, 64)
	if err != nil || entityID < 0 || (entityType != "company" && entityID == 0) {
		writeError(w, http.StatusBadRequest, "valid entity_id required")
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "file required")
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxAttachmentSize+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "could not read file")
		return
	}
	if len(data) == 0 {
		writeError(w, http.StatusBadRequest, "file must not be empty")
		return
	}
	if len(data) > maxAttachmentSize {
		writeError(w, http.StatusBadRequest, "file too large (max 10 MB)")
		return
	}

	fileName := strings.TrimSpace(header.Filename)
	if fileName == "" {
		fileName = "attachment"
	}
	contentType := strings.TrimSpace(header.Header.Get("Content-Type"))
	if contentType == "" {
		contentType = http.DetectContentType(data)
	}

	var uploadedBy *int64
	if p, ok := principalFrom(r.Context()); ok {
		id := p.ID
		uploadedBy = &id
	}

	var id int64
	err = h.DB.QueryRow(r.Context(), `
		INSERT INTO attachments (entity_type, entity_id, file_name, content_type, size_bytes, content, uploaded_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id`,
		entityType, entityID, fileName, contentType, len(data), data, uploadedBy,
	).Scan(&id)
	if err != nil {
		dbError(w, err)
		return
	}
	a, err := scanAttachment(h.DB.QueryRow(r.Context(),
		`SELECT `+attachmentColumns+attachmentFrom+` WHERE a.id=$1`, id))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "create", "attachment", a.ID,
		fmt.Sprintf("%s %d: %s", entityType, entityID, fileName))
	writeJSON(w, http.StatusCreated, a)
}

// DownloadAttachment streams the stored bytes with download headers.
func (h *Handler) DownloadAttachment(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var contentType string
	var fileName string
	var content []byte
	err := h.DB.QueryRow(r.Context(),
		`SELECT content_type, file_name, content FROM attachments WHERE id=$1`, id,
	).Scan(&contentType, &fileName, &content)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "attachment not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	w.Header().Set("Content-Type", safeAttachmentContentType(contentType))
	w.Header().Set("Content-Disposition",
		fmt.Sprintf(`attachment; filename="%s"`, safeAttachmentFilename(fileName)))
	w.Header().Set("Content-Length", strconv.Itoa(len(content)))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(content)
}

// DeleteAttachment removes an attachment and its bytes.
func (h *Handler) DeleteAttachment(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	tag, err := h.DB.Exec(r.Context(), `DELETE FROM attachments WHERE id=$1`, id)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "attachment not found")
		return
	}
	h.audit(r.Context(), "delete", "attachment", id, "")
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}
