package handlers

import (
	"context"
	"net/http"

	"github.com/tlud/fossboooks/backend/internal/models"
)

const itemColumns = `id, name, type, description, price, income_account_id, active, sku,
	track_inventory, quantity_on_hand, reorder_point, cost, inventory_account_id,
	preferred_vendor_id, created_at`

const itemSelect = `i.id, i.name, i.type, i.description, i.price, i.income_account_id, i.active,
	i.sku, i.track_inventory, i.quantity_on_hand, i.reorder_point, i.cost,
	i.inventory_account_id, i.preferred_vendor_id,
	COALESCE(ia.name, ''), COALESCE(pv.name, ''), i.created_at`

const itemFrom = ` FROM items i
	LEFT JOIN accounts ia ON ia.id=i.inventory_account_id
	LEFT JOIN vendors pv ON pv.id=i.preferred_vendor_id `

type itemInput struct {
	Name               string  `json:"name"`
	Type               string  `json:"type"`
	Description        string  `json:"description"`
	Price              float64 `json:"price"`
	IncomeAccountID    *int64  `json:"income_account_id"`
	Active             *bool   `json:"active"`
	SKU                string  `json:"sku"`
	TrackInventory     bool    `json:"track_inventory"`
	QuantityOnHand     float64 `json:"quantity_on_hand"`
	ReorderPoint       float64 `json:"reorder_point"`
	Cost               float64 `json:"cost"`
	InventoryAccountID *int64  `json:"inventory_account_id"`
	PreferredVendorID  *int64  `json:"preferred_vendor_id"`
}

func scanItem(row interface{ Scan(...any) error }) (models.Item, error) {
	var it models.Item
	err := row.Scan(&it.ID, &it.Name, &it.Type, &it.Description, &it.Price,
		&it.IncomeAccountID, &it.Active, &it.SKU, &it.TrackInventory, &it.QuantityOnHand,
		&it.ReorderPoint, &it.Cost, &it.InventoryAccountID, &it.PreferredVendorID,
		&it.InventoryAccountName, &it.PreferredVendorName, &it.CreatedAt)
	return it, err
}

func (h *Handler) ListItems(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.Query(r.Context(), `SELECT `+itemSelect+itemFrom+`ORDER BY i.id DESC`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	out := []models.Item{}
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		out = append(out, it)
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) getItem(ctx context.Context, id int64) (models.Item, error) {
	return scanItem(h.DB.QueryRow(ctx, `SELECT `+itemSelect+itemFrom+`WHERE i.id=$1`, id))
}

func (h *Handler) GetItem(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	it, err := h.getItem(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "item not found")
		return
	}
	writeJSON(w, http.StatusOK, it)
}

func validateItemInput(in itemInput) string {
	if in.Name == "" {
		return "name required"
	}
	if in.Type != "service" && in.Type != "product" {
		return "type must be service or product"
	}
	if in.Price < 0 || in.Cost < 0 || in.ReorderPoint < 0 {
		return "price, cost and reorder_point must not be negative"
	}
	return ""
}

func (h *Handler) validateItemReferences(w http.ResponseWriter, r *http.Request, in itemInput) bool {
	accountIDs := map[int64]string{}
	if in.IncomeAccountID != nil {
		accountIDs[*in.IncomeAccountID] = "income account not found"
	}
	if in.InventoryAccountID != nil {
		accountIDs[*in.InventoryAccountID] = "inventory account not found"
	}
	for id, msg := range accountIDs {
		ok, err := exists(r.Context(), h.DB, `SELECT EXISTS (SELECT 1 FROM accounts WHERE id=$1)`, id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return false
		}
		if !ok {
			writeError(w, http.StatusBadRequest, msg)
			return false
		}
	}
	if in.PreferredVendorID != nil {
		ok, err := exists(r.Context(), h.DB, `SELECT EXISTS (SELECT 1 FROM vendors WHERE id=$1)`, *in.PreferredVendorID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return false
		}
		if !ok {
			writeError(w, http.StatusBadRequest, "preferred vendor not found")
			return false
		}
	}
	return true
}

func (h *Handler) CreateItem(w http.ResponseWriter, r *http.Request) {
	var in itemInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if msg := validateItemInput(in); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	if !h.validateItemReferences(w, r, in) {
		return
	}
	var id int64
	err := h.DB.QueryRow(r.Context(), `
		INSERT INTO items (name, type, description, price, income_account_id, active, sku,
			track_inventory, quantity_on_hand, reorder_point, cost, inventory_account_id, preferred_vendor_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13) RETURNING id`,
		in.Name, in.Type, in.Description, in.Price, in.IncomeAccountID, activeOrDefault(in.Active),
		in.SKU, in.TrackInventory, in.QuantityOnHand, in.ReorderPoint, in.Cost,
		in.InventoryAccountID, in.PreferredVendorID,
	).Scan(&id)
	if err != nil {
		dbError(w, err)
		return
	}
	created, err := h.getItem(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "create", "item", id, in.Name)
	writeJSON(w, http.StatusCreated, created)
}

func (h *Handler) UpdateItem(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in itemInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if msg := validateItemInput(in); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	if !h.validateItemReferences(w, r, in) {
		return
	}
	tag, err := h.DB.Exec(r.Context(), `
		UPDATE items SET name=$1, type=$2, description=$3, price=$4, income_account_id=$5,
			active=$6, sku=$7, track_inventory=$8, quantity_on_hand=$9, reorder_point=$10,
			cost=$11, inventory_account_id=$12, preferred_vendor_id=$13 WHERE id=$14`,
		in.Name, in.Type, in.Description, in.Price, in.IncomeAccountID, activeOrDefault(in.Active),
		in.SKU, in.TrackInventory, in.QuantityOnHand, in.ReorderPoint, in.Cost,
		in.InventoryAccountID, in.PreferredVendorID, id,
	)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "item not found")
		return
	}
	updated, err := h.getItem(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "update", "item", id, in.Name)
	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) DeleteItem(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	tag, err := h.DB.Exec(r.Context(), `DELETE FROM items WHERE id=$1`, id)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "item not found")
		return
	}
	h.audit(r.Context(), "delete", "item", id, "")
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}
