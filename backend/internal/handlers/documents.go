package handlers

import (
	"context"
	"fmt"
)

// documentLine is the shared line-item shape for estimates, purchase orders,
// bills and recurring payloads. Totals are always quantity * unit_price.
type documentLine struct {
	ItemID           *int64  `json:"item_id"`
	Description      string  `json:"description"`
	Quantity         float64 `json:"quantity"`
	UnitPrice        float64 `json:"unit_price"`
	Amount           float64 `json:"amount"`
	ExpenseAccountID *int64  `json:"expense_account_id"`
}

// prepareLines drops blank editor rows, validates the rest and computes amounts.
// It returns an error message suitable for a 400 response in the third value.
func (h *Handler) prepareLines(ctx context.Context, in []documentLine, expenseAccounts bool) ([]documentLine, float64, string) {
	lines := make([]documentLine, 0, len(in))
	total := 0.0
	for _, line := range in {
		if line.Description == "" && line.Quantity <= 0 && line.UnitPrice == 0 && line.ItemID == nil {
			continue
		}
		if line.Description == "" || line.Quantity <= 0 || line.UnitPrice < 0 {
			return nil, 0, "each item needs description, quantity>0, unit_price>=0"
		}
		if line.ItemID != nil {
			ok, err := exists(ctx, h.DB, `SELECT EXISTS (SELECT 1 FROM items WHERE id=$1)`, *line.ItemID)
			if err != nil {
				return nil, 0, err.Error()
			}
			if !ok {
				return nil, 0, fmt.Sprintf("item %d not found", *line.ItemID)
			}
		}
		if expenseAccounts && line.ExpenseAccountID != nil {
			ok, err := exists(ctx, h.DB, `SELECT EXISTS (SELECT 1 FROM accounts WHERE id=$1)`, *line.ExpenseAccountID)
			if err != nil {
				return nil, 0, err.Error()
			}
			if !ok {
				return nil, 0, fmt.Sprintf("expense account %d not found", *line.ExpenseAccountID)
			}
		}
		line.Amount = line.Quantity * line.UnitPrice
		total += line.Amount
		lines = append(lines, line)
	}
	return lines, total, ""
}
