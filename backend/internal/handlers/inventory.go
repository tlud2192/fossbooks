package handlers

import (
	"context"
	"fmt"
	"net/http"
	"strconv"

	"github.com/tlud/fossboooks/backend/internal/models"
)

const inventoryTransactionSelect = `it.id, it.item_id, COALESCE(i.name, ''), it.date::text,
	it.type, it.quantity, it.unit_cost, it.reference, it.memo, it.created_at`

type inventoryAdjustmentInput struct {
	ItemID    int64   `json:"item_id"`
	Date      string  `json:"date"`
	Quantity  float64 `json:"quantity"`
	UnitCost  float64 `json:"unit_cost"`
	Memo      string  `json:"memo"`
	Reference string  `json:"reference"`
}

func scanInventoryTransaction(row interface{ Scan(...any) error }) (models.InventoryTransaction, error) {
	var t models.InventoryTransaction
	err := row.Scan(&t.ID, &t.ItemID, &t.ItemName, &t.Date, &t.Type, &t.Quantity,
		&t.UnitCost, &t.Reference, &t.Memo, &t.CreatedAt)
	return t, err
}

// InventoryValuation reports tracked items at their current cost.
func (h *Handler) InventoryValuation(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.Query(r.Context(), `
		SELECT i.id, i.name, i.sku, i.quantity_on_hand, i.cost
		FROM items i WHERE i.track_inventory ORDER BY i.name, i.id`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	rep := models.InventoryValuationReport{Rows: []models.InventoryValuationRow{}}
	for rows.Next() {
		var row models.InventoryValuationRow
		if err := rows.Scan(&row.ItemID, &row.ItemName, &row.SKU, &row.Quantity, &row.Cost); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		row.TotalValue = row.Quantity * row.Cost
		rep.Total += row.TotalValue
		rep.Rows = append(rep.Rows, row)
	}
	writeJSON(w, http.StatusOK, rep)
}

func (h *Handler) loadInventoryTransactions(ctx context.Context, where string, args ...any) ([]models.InventoryTransaction, error) {
	rows, err := h.DB.Query(ctx, `SELECT `+inventoryTransactionSelect+` FROM inventory_transactions it
		LEFT JOIN items i ON i.id=it.item_id `+where+` ORDER BY it.date DESC, it.id DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.InventoryTransaction{}
	for rows.Next() {
		t, err := scanInventoryTransaction(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (h *Handler) ListInventoryTransactions(w http.ResponseWriter, r *http.Request) {
	where := ""
	args := []any{}
	if raw := r.URL.Query().Get("item_id"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			writeError(w, http.StatusBadRequest, "invalid item_id")
			return
		}
		where = "WHERE it.item_id=$1"
		args = append(args, id)
	}
	list, err := h.loadInventoryTransactions(r.Context(), where, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) getInventoryTransaction(ctx context.Context, id int64) (models.InventoryTransaction, error) {
	list, err := h.loadInventoryTransactions(ctx, "WHERE it.id=$1", id)
	if err != nil {
		return models.InventoryTransaction{}, err
	}
	if len(list) == 0 {
		return models.InventoryTransaction{}, fmt.Errorf("inventory transaction not found")
	}
	return list[0], nil
}

// InventoryAdjustment applies a quantity delta and records the adjustment in
// the same transaction. Negative quantities reduce stock.
func (h *Handler) InventoryAdjustment(w http.ResponseWriter, r *http.Request) {
	var in inventoryAdjustmentInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.ItemID <= 0 || !validDate(in.Date) || in.Quantity == 0 || in.UnitCost < 0 {
		writeError(w, http.StatusBadRequest, "item_id, date, nonzero quantity, unit_cost>=0 required")
		return
	}
	var tracked bool
	err := h.DB.QueryRow(r.Context(), `SELECT track_inventory FROM items WHERE id=$1`, in.ItemID).Scan(&tracked)
	if err != nil {
		writeError(w, http.StatusBadRequest, "item not found")
		return
	}
	reference := in.Reference
	if reference == "" {
		reference = "Adjustment"
	}

	tx, err := h.DB.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback(r.Context())
	var id int64
	err = tx.QueryRow(r.Context(), `
		INSERT INTO inventory_transactions (item_id, date, type, quantity, unit_cost, reference, memo)
		VALUES ($1,$2,'adjustment',$3,$4,$5,$6) RETURNING id`,
		in.ItemID, in.Date, in.Quantity, in.UnitCost, reference, in.Memo,
	).Scan(&id)
	if err != nil {
		dbError(w, err)
		return
	}
	if tracked {
		if _, err := tx.Exec(r.Context(), `
			UPDATE items SET quantity_on_hand = quantity_on_hand + $2 WHERE id=$1`, in.ItemID, in.Quantity); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	t, err := h.getInventoryTransaction(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "create", "inventory_transaction", id, in.Memo)
	writeJSON(w, http.StatusCreated, t)
}
