package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/tlud/fossboooks/backend/internal/models"
)

const purchaseOrderSelect = `po.id, po.vendor_id, COALESCE(v.name, ''), po.po_date::text,
	po.expected_date::text, po.status, po.memo, po.total, po.created_at`

type purchaseOrderInput struct {
	VendorID     int64          `json:"vendor_id"`
	PODate       string         `json:"po_date"`
	ExpectedDate string         `json:"expected_date"`
	Status       string         `json:"status"`
	Memo         string         `json:"memo"`
	Items        []documentLine `json:"items"`
}

type receiveInput struct {
	Bill bool   `json:"bill"`
	Date string `json:"date"`
}

type receiveResult struct {
	PurchaseOrder models.PurchaseOrder `json:"purchase_order"`
	Bill          *models.Bill         `json:"bill"`
}

func scanPurchaseOrder(row interface{ Scan(...any) error }) (models.PurchaseOrder, error) {
	var po models.PurchaseOrder
	err := row.Scan(&po.ID, &po.VendorID, &po.VendorName, &po.PODate, &po.ExpectedDate,
		&po.Status, &po.Memo, &po.Total, &po.CreatedAt)
	po.Items = []models.PurchaseOrderItem{}
	return po, err
}

func (h *Handler) loadPurchaseOrderItems(ctx context.Context, poID int64) ([]models.PurchaseOrderItem, error) {
	rows, err := h.DB.Query(ctx, `
		SELECT poi.id, poi.purchase_order_id, poi.item_id, COALESCE(it.name,''), poi.description,
		       poi.quantity, poi.unit_price, poi.amount
		FROM purchase_order_items poi LEFT JOIN items it ON it.id=poi.item_id
		WHERE poi.purchase_order_id=$1 ORDER BY poi.id`, poID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.PurchaseOrderItem{}
	for rows.Next() {
		var it models.PurchaseOrderItem
		if err := rows.Scan(&it.ID, &it.PurchaseOrderID, &it.ItemID, &it.ItemName, &it.Description,
			&it.Quantity, &it.UnitPrice, &it.Amount); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (h *Handler) loadPurchaseOrders(ctx context.Context, where string, args ...any) ([]models.PurchaseOrder, error) {
	rows, err := h.DB.Query(ctx, `SELECT `+purchaseOrderSelect+` FROM purchase_orders po
		LEFT JOIN vendors v ON v.id=po.vendor_id `+where+` ORDER BY po.id DESC`, args...)
	if err != nil {
		return nil, err
	}
	list := []models.PurchaseOrder{}
	for rows.Next() {
		po, err := scanPurchaseOrder(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		list = append(list, po)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	for i := range list {
		items, err := h.loadPurchaseOrderItems(ctx, list[i].ID)
		if err != nil {
			return nil, err
		}
		list[i].Items = items
	}
	return list, nil
}

func (h *Handler) getPurchaseOrder(ctx context.Context, id int64) (models.PurchaseOrder, error) {
	list, err := h.loadPurchaseOrders(ctx, "WHERE po.id=$1", id)
	if err != nil {
		return models.PurchaseOrder{}, err
	}
	if len(list) == 0 {
		return models.PurchaseOrder{}, fmt.Errorf("purchase order not found")
	}
	return list[0], nil
}

func (h *Handler) ListPurchaseOrders(w http.ResponseWriter, r *http.Request) {
	list, err := h.loadPurchaseOrders(r.Context(), "")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) GetPurchaseOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	po, err := h.getPurchaseOrder(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "purchase order not found")
		return
	}
	writeJSON(w, http.StatusOK, po)
}

func validPurchaseOrderStatus(s string) bool {
	switch s {
	case "", "draft", "sent", "received", "closed":
		return true
	}
	return false
}

func (h *Handler) savePurchaseOrder(w http.ResponseWriter, r *http.Request, id int64) {
	creating := id == 0
	var in purchaseOrderInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.VendorID <= 0 || !validDate(in.PODate) || !validDate(in.ExpectedDate) {
		writeError(w, http.StatusBadRequest, "vendor_id, po_date, expected_date required")
		return
	}
	if !validPurchaseOrderStatus(in.Status) {
		writeError(w, http.StatusBadRequest, "invalid status")
		return
	}
	if in.Status == "" {
		in.Status = "draft"
	}
	ok, err := exists(r.Context(), h.DB, `SELECT EXISTS (SELECT 1 FROM vendors WHERE id=$1)`, in.VendorID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !ok {
		writeError(w, http.StatusBadRequest, "vendor not found")
		return
	}
	lines, total, msg := h.prepareLines(r.Context(), in.Items, false)
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}

	tx, err := h.DB.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback(r.Context())
	if creating {
		err = tx.QueryRow(r.Context(), `
			INSERT INTO purchase_orders (vendor_id, po_date, expected_date, status, memo, total)
			VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`,
			in.VendorID, in.PODate, in.ExpectedDate, in.Status, in.Memo, total,
		).Scan(&id)
	} else {
		found, existsErr := exists(r.Context(), tx, `SELECT EXISTS (SELECT 1 FROM purchase_orders WHERE id=$1)`, id)
		if existsErr != nil {
			writeError(w, http.StatusInternalServerError, existsErr.Error())
			return
		}
		if !found {
			writeError(w, http.StatusNotFound, "purchase order not found")
			return
		}
		_, err = tx.Exec(r.Context(), `
			UPDATE purchase_orders SET vendor_id=$1, po_date=$2, expected_date=$3, status=$4,
				memo=$5, total=$6 WHERE id=$7`,
			in.VendorID, in.PODate, in.ExpectedDate, in.Status, in.Memo, total, id)
	}
	if err != nil {
		dbError(w, err)
		return
	}
	if _, err := tx.Exec(r.Context(), `DELETE FROM purchase_order_items WHERE purchase_order_id=$1`, id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	for _, line := range lines {
		if _, err := tx.Exec(r.Context(), `
			INSERT INTO purchase_order_items (purchase_order_id, item_id, description, quantity, unit_price, amount)
			VALUES ($1,$2,$3,$4,$5,$6)`,
			id, line.ItemID, line.Description, line.Quantity, line.UnitPrice, line.Amount); err != nil {
			dbError(w, err)
			return
		}
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	po, err := h.getPurchaseOrder(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), map[bool]string{true: "create", false: "update"}[creating], "purchase_order", id, in.Memo)
	if creating {
		writeJSON(w, http.StatusCreated, po)
	} else {
		writeJSON(w, http.StatusOK, po)
	}
}

func (h *Handler) CreatePurchaseOrder(w http.ResponseWriter, r *http.Request) {
	h.savePurchaseOrder(w, r, 0)
}

func (h *Handler) UpdatePurchaseOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	h.savePurchaseOrder(w, r, id)
}

func (h *Handler) DeletePurchaseOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	tx, err := h.DB.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback(r.Context())
	if _, err := tx.Exec(r.Context(), `DELETE FROM purchase_order_items WHERE purchase_order_id=$1`, id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	tag, err := tx.Exec(r.Context(), `DELETE FROM purchase_orders WHERE id=$1`, id)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "purchase order not found")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "delete", "purchase_order", id, "")
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// ReceivePurchaseOrder records inventory receipts, optionally raises a bill,
// and closes out the PO. The body is optional; empty bodies use today's date.
func (h *Handler) ReceivePurchaseOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in receiveInput
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if len(bytes.TrimSpace(body)) > 0 {
		if err := json.Unmarshal(body, &in); err != nil {
			writeError(w, http.StatusBadRequest, "invalid json")
			return
		}
	}
	if in.Date == "" {
		in.Date = time.Now().Format("2006-01-02")
	}
	if !validDate(in.Date) {
		writeError(w, http.StatusBadRequest, "invalid date")
		return
	}
	po, err := h.getPurchaseOrder(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "purchase order not found")
		return
	}
	if po.Status == "received" || po.Status == "closed" {
		writeError(w, http.StatusBadRequest, "purchase order already received")
		return
	}
	date, _ := time.Parse("2006-01-02", in.Date)
	dueDate := date.AddDate(0, 0, 30).Format("2006-01-02")

	tx, err := h.DB.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback(r.Context())

	for _, line := range po.Items {
		if line.ItemID == nil {
			continue
		}
		var tracked bool
		if err := tx.QueryRow(r.Context(), `SELECT track_inventory FROM items WHERE id=$1`, *line.ItemID).Scan(&tracked); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if !tracked {
			continue
		}
		if _, err := tx.Exec(r.Context(), `
			INSERT INTO inventory_transactions (item_id, date, type, quantity, unit_cost, reference, memo)
			VALUES ($1,$2,'receipt',$3,$4,$5,$6)`,
			*line.ItemID, in.Date, line.Quantity, line.UnitPrice, fmt.Sprintf("PO #%d", id), "Receipt from purchase order"); err != nil {
			dbError(w, err)
			return
		}
		if _, err := tx.Exec(r.Context(), `
			UPDATE items SET quantity_on_hand = quantity_on_hand + $2 WHERE id=$1`, *line.ItemID, line.Quantity); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}

	var billID *int64
	if in.Bill {
		var bid int64
		err = tx.QueryRow(r.Context(), `
			INSERT INTO bills (vendor_id, bill_date, due_date, status, memo, total)
			VALUES ($1,$2,$3,'open',$4,$5) RETURNING id`,
			po.VendorID, in.Date, dueDate, fmt.Sprintf("Bill from PO #%d", id), po.Total,
		).Scan(&bid)
		if err != nil {
			dbError(w, err)
			return
		}
		billID = &bid
		for _, line := range po.Items {
			if _, err := tx.Exec(r.Context(), `
				INSERT INTO bill_items (bill_id, item_id, description, quantity, unit_price, amount)
				VALUES ($1,$2,$3,$4,$5,$6)`,
				bid, line.ItemID, line.Description, line.Quantity, line.UnitPrice, line.Amount); err != nil {
				dbError(w, err)
				return
			}
		}
	}
	if _, err := tx.Exec(r.Context(), `UPDATE purchase_orders SET status='received' WHERE id=$1`, id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	updated, err := h.getPurchaseOrder(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	result := receiveResult{PurchaseOrder: updated}
	if billID != nil {
		bill, err := h.getBill(r.Context(), *billID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		result.Bill = &bill
	}
	h.audit(r.Context(), "receive", "purchase_order", id, fmt.Sprintf("bill=%t", in.Bill))
	writeJSON(w, http.StatusOK, result)
}
