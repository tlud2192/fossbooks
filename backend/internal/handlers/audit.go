package handlers

import (
	"context"
	"log"
	"time"
)

// audit records a best-effort entry in audit_log. Audit failures are logged but
// never returned to the caller, so they cannot break the main write.
func (h *Handler) audit(ctx context.Context, action, entity string, entityID int64, detail string) {
	if ctx == nil {
		ctx = context.Background()
	}
	auditCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var userID any
	if p, ok := principalFrom(ctx); ok {
		userID = p.ID
	}
	_, err := h.DB.Exec(auditCtx, `
		INSERT INTO audit_log (user_id, action, entity, entity_id, detail)
		VALUES ($1,$2,$3,$4,$5)`, userID, action, entity, entityID, detail)
	if err != nil {
		log.Printf("audit insert failed (%s %s %d): %v", action, entity, entityID, err)
	}
}
