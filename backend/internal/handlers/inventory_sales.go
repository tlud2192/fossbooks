package handlers

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

const (
	saleCOGSDocInvoice      = "invoice"
	saleCOGSDocSalesReceipt = "sales_receipt"
)

// saleCOGSLine is the minimal line shape shared by invoice items and sales
// receipt lines. LineID is the source line's id; callers without an id can
// leave it zero and the line's position is used instead.
type saleCOGSLine struct {
	ItemID   *int64
	Quantity float64
	LineID   int64
}

func saleCOGSReference(docType, docNumber string) string {
	switch docType {
	case saleCOGSDocInvoice:
		return "Invoice #" + docNumber
	case saleCOGSDocSalesReceipt:
		return "Sales Receipt #" + docNumber
	default:
		return docNumber
	}
}

// postSaleCOGS records stock decrements, inventory transactions and balanced
// COGS journal entries for the inventory lines of a completed sale. It runs in
// the caller's transaction and never lets quantity_on_hand go negative.
func postSaleCOGS(ctx context.Context, tx pgx.Tx, docType string, docID int64,
	txnDate string, docNumber string, lines []saleCOGSLine) error {
	if docType != saleCOGSDocInvoice && docType != saleCOGSDocSalesReceipt {
		return fmt.Errorf("unsupported COGS document type %q", docType)
	}
	if len(lines) == 0 {
		return nil
	}

	reference := saleCOGSReference(docType, docNumber)
	var cogsAccountID *int64

	for i, line := range lines {
		if line.ItemID == nil || *line.ItemID <= 0 || line.Quantity <= 0 {
			continue
		}
		lineID := line.LineID
		if lineID <= 0 {
			lineID = int64(i + 1)
		}

		var posted bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM sale_cogs_postings
				WHERE doc_type=$1 AND doc_id=$2 AND line_id=$3)`,
			docType, docID, lineID,
		).Scan(&posted); err != nil {
			return err
		}
		if posted {
			continue
		}

		var tracked bool
		var cost, available float64
		var inventoryAccountID *int64
		err := tx.QueryRow(ctx, `
			SELECT track_inventory, cost, quantity_on_hand, inventory_account_id
			FROM items WHERE id=$1`, *line.ItemID,
		).Scan(&tracked, &cost, &available, &inventoryAccountID)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		if !tracked || available <= 0 {
			continue
		}
		quantity := line.Quantity
		if quantity > available {
			quantity = available
		}
		amount := roundMoney(quantity * cost)

		if cogsAccountID == nil {
			var id int64
			if err := tx.QueryRow(ctx, `SELECT id FROM accounts WHERE code='5000'`).Scan(&id); err != nil {
				return fmt.Errorf("COGS account 5000: %w", err)
			}
			cogsAccountID = &id
		}
		creditAccountID := inventoryAccountID
		if creditAccountID == nil {
			var id int64
			if err := tx.QueryRow(ctx, `SELECT id FROM accounts WHERE code='1200'`).Scan(&id); err != nil {
				return fmt.Errorf("inventory account 1200: %w", err)
			}
			creditAccountID = &id
		}

		var inventoryTransactionID int64
		if err := tx.QueryRow(ctx, `
			INSERT INTO inventory_transactions
				(item_id, date, type, quantity, unit_cost, reference, memo)
			VALUES ($1,$2,'sale',$3,$4,$5,'COGS') RETURNING id`,
			*line.ItemID, txnDate, -quantity, cost, reference,
		).Scan(&inventoryTransactionID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE items SET quantity_on_hand = GREATEST(0, quantity_on_hand - $2)
			WHERE id=$1`, *line.ItemID, quantity); err != nil {
			return err
		}

		var journalEntryID int64
		if err := tx.QueryRow(ctx, `
			INSERT INTO journal_entries (txn_date, number, memo, total)
			VALUES ($1,$2,$3,$4) RETURNING id`,
			txnDate, fmt.Sprintf("COGS-%s-%d-%d", docType, docID, lineID), reference, amount,
		).Scan(&journalEntryID); err != nil {
			return err
		}
		for _, entryLine := range []struct {
			accountID     int64
			debit, credit float64
		}{
			{*cogsAccountID, amount, 0},
			{*creditAccountID, 0, amount},
		} {
			var journalLineID int64
			if err := tx.QueryRow(ctx, `
				INSERT INTO journal_entry_lines
					(journal_entry_id, account_id, debit, credit, memo)
				VALUES ($1,$2,$3,$4,'COGS') RETURNING id`,
				journalEntryID, entryLine.accountID, entryLine.debit, entryLine.credit,
			).Scan(&journalLineID); err != nil {
				return err
			}
		}

		var insertedDocType string
		err = tx.QueryRow(ctx, `
			INSERT INTO sale_cogs_postings
				(doc_type, doc_id, line_id, item_id, quantity, unit_cost, amount,
				 inventory_transaction_id, journal_entry_id)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
			ON CONFLICT (doc_type, doc_id, line_id) DO NOTHING RETURNING doc_type`,
			docType, docID, lineID, *line.ItemID, quantity, cost, amount,
			inventoryTransactionID, journalEntryID,
		).Scan(&insertedDocType)
		if errors.Is(err, pgx.ErrNoRows) {
			// A duplicate posting won the race: unwind everything created above.
			if _, err := tx.Exec(ctx, `DELETE FROM journal_entries WHERE id=$1`, journalEntryID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `DELETE FROM inventory_transactions WHERE id=$1`, inventoryTransactionID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				UPDATE items SET quantity_on_hand = quantity_on_hand + $2 WHERE id=$1`,
				*line.ItemID, quantity); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// reverseSaleCOGS undoes every posting for a document inside the caller's
// transaction. It is a no-op when the document never posted COGS.
func reverseSaleCOGS(ctx context.Context, tx pgx.Tx, docType string, docID int64) error {
	rows, err := tx.Query(ctx, `
		SELECT item_id, quantity, inventory_transaction_id, journal_entry_id
		FROM sale_cogs_postings WHERE doc_type=$1 AND doc_id=$2`, docType, docID)
	if err != nil {
		return err
	}
	type postedCOGS struct {
		itemID                 int64
		quantity               float64
		inventoryTransactionID *int64
		journalEntryID         *int64
	}
	postings := []postedCOGS{}
	for rows.Next() {
		var p postedCOGS
		if err := rows.Scan(&p.itemID, &p.quantity, &p.inventoryTransactionID, &p.journalEntryID); err != nil {
			rows.Close()
			return err
		}
		postings = append(postings, p)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	for _, p := range postings {
		if p.quantity > 0 {
			if _, err := tx.Exec(ctx, `
				UPDATE items SET quantity_on_hand = quantity_on_hand + $2 WHERE id=$1`,
				p.itemID, p.quantity); err != nil {
				return err
			}
		}
		if p.inventoryTransactionID != nil {
			if _, err := tx.Exec(ctx, `DELETE FROM inventory_transactions WHERE id=$1`, *p.inventoryTransactionID); err != nil {
				return err
			}
		}
		if p.journalEntryID != nil {
			if _, err := tx.Exec(ctx, `DELETE FROM journal_entries WHERE id=$1`, *p.journalEntryID); err != nil {
				return err
			}
		}
	}
	_, err = tx.Exec(ctx, `DELETE FROM sale_cogs_postings WHERE doc_type=$1 AND doc_id=$2`, docType, docID)
	return err
}
