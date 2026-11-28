package handlers

import (
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/tlud/fossboooks/backend/internal/models"
)

const bankFeedColumns = `id, name, institution, bank_account_id, account_mask, status, last_sync_at, created_at`

const bankFeedTransactionColumns = `id, bank_feed_id, external_id, date::text, payee, memo,
	amount, type, status, bank_transaction_id, created_at`

type bankFeedInput struct {
	Name          string `json:"name"`
	Institution   string `json:"institution"`
	BankAccountID *int64 `json:"bank_account_id"`
	AccountMask   string `json:"account_mask"`
	Status        string `json:"status"`
}

type bankFeedTransactionInput struct {
	ExternalID string  `json:"external_id"`
	Date       string  `json:"date"`
	Payee      string  `json:"payee"`
	Memo       string  `json:"memo"`
	Amount     float64 `json:"amount"`
	Type       string  `json:"type"`
}

type bankFeedDownloadInput struct {
	Content      string                     `json:"content"`
	Transactions []bankFeedTransactionInput `json:"transactions"`
}

type bankFeedAddInput struct {
	BankAccountID int64  `json:"bank_account_id"`
	Type          string `json:"type"`
	AccountID     *int64 `json:"account_id"`
	Cleared       *bool  `json:"cleared"`
}

type bankFeedMatchInput struct {
	BankTransactionID int64 `json:"bank_transaction_id"`
}

// ---------- Connections ----------

func scanBankFeed(row interface{ Scan(...any) error }) (models.BankFeed, error) {
	var f models.BankFeed
	err := row.Scan(&f.ID, &f.Name, &f.Institution, &f.BankAccountID, &f.AccountMask,
		&f.Status, &f.LastSyncAt, &f.CreatedAt)
	return f, err
}

func scanBankFeedTransaction(row interface{ Scan(...any) error }) (models.BankFeedTransaction, error) {
	var t models.BankFeedTransaction
	err := row.Scan(&t.ID, &t.BankFeedID, &t.ExternalID, &t.Date, &t.Payee, &t.Memo,
		&t.Amount, &t.Type, &t.Status, &t.BankTransactionID, &t.CreatedAt)
	return t, err
}

func (h *Handler) getBankFeed(ctx context.Context, id int64) (models.BankFeed, error) {
	return scanBankFeed(h.DB.QueryRow(ctx,
		`SELECT `+bankFeedColumns+` FROM bank_feeds WHERE id=$1`, id))
}

func (h *Handler) ListBankFeeds(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.Query(r.Context(), `SELECT `+bankFeedColumns+` FROM bank_feeds ORDER BY id`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	out := []models.BankFeed{}
	for rows.Next() {
		f, err := scanBankFeed(rows)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		out = append(out, f)
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) GetBankFeed(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	f, err := h.getBankFeed(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "bank feed not found")
		return
	}
	writeJSON(w, http.StatusOK, f)
}

func (h *Handler) validateBankFeedInput(w http.ResponseWriter, r *http.Request, in *bankFeedInput) bool {
	if in.Name == "" {
		writeError(w, http.StatusBadRequest, "name required")
		return false
	}
	if in.Status == "" {
		in.Status = "connected"
	}
	if in.Status != "connected" && in.Status != "disconnected" {
		writeError(w, http.StatusBadRequest, "invalid status")
		return false
	}
	if in.BankAccountID != nil {
		ok, err := exists(r.Context(), h.DB,
			`SELECT EXISTS (SELECT 1 FROM bank_accounts WHERE id=$1)`, *in.BankAccountID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return false
		}
		if !ok {
			writeError(w, http.StatusBadRequest, "bank account not found")
			return false
		}
	}
	return true
}

func (h *Handler) CreateBankFeed(w http.ResponseWriter, r *http.Request) {
	var in bankFeedInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if !h.validateBankFeedInput(w, r, &in) {
		return
	}
	var id int64
	err := h.DB.QueryRow(r.Context(), `
		INSERT INTO bank_feeds (name, institution, bank_account_id, account_mask, status)
		VALUES ($1,$2,$3,$4,$5) RETURNING id`,
		in.Name, in.Institution, in.BankAccountID, in.AccountMask, in.Status,
	).Scan(&id)
	if err != nil {
		dbError(w, err)
		return
	}
	created, err := h.getBankFeed(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "create", "bank_feed", id, in.Name)
	writeJSON(w, http.StatusCreated, created)
}

func (h *Handler) UpdateBankFeed(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in bankFeedInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if !h.validateBankFeedInput(w, r, &in) {
		return
	}
	tag, err := h.DB.Exec(r.Context(), `
		UPDATE bank_feeds SET name=$1, institution=$2, bank_account_id=$3,
			account_mask=$4, status=$5 WHERE id=$6`,
		in.Name, in.Institution, in.BankAccountID, in.AccountMask, in.Status, id)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "bank feed not found")
		return
	}
	updated, err := h.getBankFeed(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "update", "bank_feed", id, in.Name)
	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) DeleteBankFeed(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	tag, err := h.DB.Exec(r.Context(), `DELETE FROM bank_feeds WHERE id=$1`, id)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "bank feed not found")
		return
	}
	h.audit(r.Context(), "delete", "bank_feed", id, "")
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// ---------- Content parsers ----------

var ofxBlockPattern = regexp.MustCompile(`(?is)<STMTTRN>(.*?)</STMTTRN>`)

var ofxFieldPatterns = map[string]*regexp.Regexp{
	"DTPOSTED": regexp.MustCompile(`(?is)<DTPOSTED>\s*([^<\r\n]*)`),
	"TRNAMT":   regexp.MustCompile(`(?is)<TRNAMT>\s*([^<\r\n]*)`),
	"NAME":     regexp.MustCompile(`(?is)<NAME>\s*([^<\r\n]*)`),
	"MEMO":     regexp.MustCompile(`(?is)<MEMO>\s*([^<\r\n]*)`),
	"FITID":    regexp.MustCompile(`(?is)<FITID>\s*([^<\r\n]*)`),
}

func ofxField(block, tag string) string {
	pattern := ofxFieldPatterns[tag]
	if pattern == nil {
		return ""
	}
	match := pattern.FindStringSubmatch(block)
	if len(match) < 2 {
		return ""
	}
	return strings.TrimSpace(match[1])
}

func parseFeedDate(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	for _, layout := range []string{"2006-01-02", "2006/01/02", "01/02/2006", "1/2/2006", "20060102"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Format("2006-01-02"), true
		}
	}
	// OFX dates look like 20261120120000.000[-5:EST]; the leading eight digits
	// are the calendar date.
	digits := strings.Builder{}
	for _, ch := range s {
		if ch >= '0' && ch <= '9' {
			digits.WriteRune(ch)
		}
	}
	if d := digits.String(); len(d) >= 8 {
		if t, err := time.Parse("20060102", d[:8]); err == nil {
			return t.Format("2006-01-02"), true
		}
	}
	return "", false
}

func parseFeedAmount(raw string) (float64, bool) {
	s := strings.TrimSpace(raw)
	negative := strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")")
	s = strings.Trim(s, "()")
	s = strings.ReplaceAll(s, ",", "")
	s = strings.ReplaceAll(s, "$", "")
	s = strings.TrimSpace(s)
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	if negative {
		v = -v
	}
	return v, true
}

func feedFingerprint(t bankFeedTransactionInput) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%s|%s|%.2f",
		t.Date, t.Payee, t.Memo, t.Type, t.Amount)))
	return "feed-" + hex.EncodeToString(sum[:])[:20]
}

// normalizeFeedTransaction validates a downloaded row and gives it a stable
// external id so repeating a download does not duplicate it.
func normalizeFeedTransaction(in bankFeedTransactionInput) (bankFeedTransactionInput, string) {
	date, ok := parseFeedDate(in.Date)
	if !ok {
		return in, "invalid transaction date"
	}
	in.Date = date
	if in.Amount == 0 {
		return in, "invalid transaction amount"
	}
	t := strings.ToLower(strings.TrimSpace(in.Type))
	if t == "" {
		if in.Amount < 0 {
			t = "check"
		} else {
			t = "deposit"
		}
	}
	if !validBankTransactionType(t) {
		return in, "invalid transaction type"
	}
	if in.Amount < 0 {
		in.Amount = math.Abs(in.Amount)
		t = "check"
	}
	in.Type = t
	if in.Payee == "" {
		in.Payee = "Unknown"
	}
	in.ExternalID = strings.TrimSpace(in.ExternalID)
	if in.ExternalID == "" {
		in.ExternalID = feedFingerprint(in)
	}
	return in, ""
}

func parseBankFeedOFX(content string) []bankFeedTransactionInput {
	blocks := ofxBlockPattern.FindAllStringSubmatch(content, -1)
	out := []bankFeedTransactionInput{}
	for _, block := range blocks {
		amount, ok := parseFeedAmount(ofxField(block[1], "TRNAMT"))
		if !ok {
			continue
		}
		payee := ofxField(block[1], "NAME")
		if payee == "" {
			payee = ofxField(block[1], "MEMO")
		}
		out = append(out, bankFeedTransactionInput{
			ExternalID: ofxField(block[1], "FITID"),
			Date:       ofxField(block[1], "DTPOSTED"),
			Payee:      payee,
			Memo:       ofxField(block[1], "MEMO"),
			Amount:     amount,
		})
	}
	return out
}

func parseBankFeedCSV(content string) ([]bankFeedTransactionInput, bool) {
	reader := csv.NewReader(strings.NewReader(content))
	reader.FieldsPerRecord = -1
	records, err := reader.ReadAll()
	if err != nil || len(records) == 0 {
		return nil, false
	}
	columns := map[string]int{}
	for i, name := range records[0] {
		columns[strings.ToLower(strings.TrimSpace(name))] = i
	}
	dateIdx, hasDate := columns["date"]
	payeeIdx, hasPayee := columns["payee"]
	amountIdx, hasAmount := columns["amount"]
	if !hasDate || !hasPayee || !hasAmount {
		return nil, false
	}
	memoIdx, hasMemo := columns["memo"]
	typeIdx, hasType := columns["type"]
	externalIdx, hasExternal := columns["external_id"]
	out := []bankFeedTransactionInput{}
	for _, record := range records[1:] {
		field := func(index int, found bool) string {
			if !found || index >= len(record) {
				return ""
			}
			return strings.TrimSpace(record[index])
		}
		if record == nil || (field(dateIdx, hasDate) == "" && field(amountIdx, hasAmount) == "") {
			continue
		}
		amount, ok := parseFeedAmount(field(amountIdx, hasAmount))
		if !ok {
			continue
		}
		out = append(out, bankFeedTransactionInput{
			ExternalID: field(externalIdx, hasExternal),
			Date:       field(dateIdx, hasDate),
			Payee:      field(payeeIdx, hasPayee),
			Memo:       field(memoIdx, hasMemo),
			Amount:     amount,
			Type:       field(typeIdx, hasType),
		})
	}
	return out, true
}

// DownloadBankFeed stages rows from an OFX/QFX or CSV document, plus any rows
// supplied directly as JSON. Existing external ids are counted as duplicates.
func (h *Handler) DownloadBankFeed(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, err := h.getBankFeed(ctx, id); err != nil {
		writeError(w, http.StatusNotFound, "bank feed not found")
		return
	}
	var in bankFeedDownloadInput
	if !decodeJSON(w, r, &in) {
		return
	}
	downloaded := []bankFeedTransactionInput{}
	if strings.TrimSpace(in.Content) != "" {
		if strings.Contains(strings.ToLower(in.Content), "<stmttrn>") {
			downloaded = append(downloaded, parseBankFeedOFX(in.Content)...)
		} else if rows, ok := parseBankFeedCSV(in.Content); ok {
			downloaded = append(downloaded, rows...)
		} else {
			writeError(w, http.StatusBadRequest, "unsupported content format")
			return
		}
	}
	downloaded = append(downloaded, in.Transactions...)

	tx, err := h.DB.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback(ctx)
	result := struct {
		Imported   int                          `json:"imported"`
		Duplicates int                          `json:"duplicates"`
		Rows       []models.BankFeedTransaction `json:"rows"`
	}{Rows: []models.BankFeedTransaction{}}

	for _, raw := range downloaded {
		row, msg := normalizeFeedTransaction(raw)
		if msg != "" {
			writeError(w, http.StatusBadRequest, msg)
			return
		}
		duplicate, err := exists(ctx, tx, `
			SELECT EXISTS (SELECT 1 FROM bank_feed_transactions
				WHERE bank_feed_id=$1 AND external_id=$2)`, id, row.ExternalID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if duplicate {
			result.Duplicates++
			continue
		}
		var staged models.BankFeedTransaction
		err = tx.QueryRow(ctx, `
			INSERT INTO bank_feed_transactions (bank_feed_id, external_id, date, payee, memo,
				amount, type, status)
			VALUES ($1,$2,$3,$4,$5,$6,$7,'new') RETURNING `+bankFeedTransactionColumns,
			id, row.ExternalID, row.Date, row.Payee, row.Memo, row.Amount, row.Type,
		).Scan(&staged.ID, &staged.BankFeedID, &staged.ExternalID, &staged.Date, &staged.Payee,
			&staged.Memo, &staged.Amount, &staged.Type, &staged.Status,
			&staged.BankTransactionID, &staged.CreatedAt)
		if err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "duplicate key") {
				result.Duplicates++
				continue
			}
			dbError(w, err)
			return
		}
		result.Imported++
		result.Rows = append(result.Rows, staged)
	}
	if _, err := tx.Exec(ctx, `UPDATE bank_feeds SET last_sync_at=now() WHERE id=$1`, id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := tx.Commit(ctx); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(ctx, "download", "bank_feed", id,
		fmt.Sprintf("imported %d, duplicates %d", result.Imported, result.Duplicates))
	writeJSON(w, http.StatusOK, result)
}

// ---------- Staged transactions ----------

func (h *Handler) getBankFeedTransaction(ctx context.Context, id int64) (models.BankFeedTransaction, error) {
	return scanBankFeedTransaction(h.DB.QueryRow(ctx,
		`SELECT `+bankFeedTransactionColumns+` FROM bank_feed_transactions WHERE id=$1`, id))
}

func (h *Handler) ListBankFeedTransactions(w http.ResponseWriter, r *http.Request) {
	feedID, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, err := h.getBankFeed(r.Context(), feedID); err != nil {
		writeError(w, http.StatusNotFound, "bank feed not found")
		return
	}
	query := `SELECT ` + bankFeedTransactionColumns + ` FROM bank_feed_transactions WHERE bank_feed_id=$1`
	args := []any{feedID}
	if status := r.URL.Query().Get("status"); status != "" {
		args = append(args, status)
		query += ` AND status=$2`
	}
	query += ` ORDER BY date DESC, id DESC`
	rows, err := h.DB.Query(r.Context(), query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	out := []models.BankFeedTransaction{}
	for rows.Next() {
		t, err := scanBankFeedTransaction(rows)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		out = append(out, t)
	}
	writeJSON(w, http.StatusOK, out)
}

// AddBankFeedTransaction creates a bank transaction from a staged row and
// records the link, keeping the external reference visible in the memo.
func (h *Handler) AddBankFeedTransaction(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	staged, err := h.getBankFeedTransaction(ctx, id)
	if err != nil {
		writeError(w, http.StatusNotFound, "bank feed transaction not found")
		return
	}
	if staged.Status != "new" {
		writeError(w, http.StatusBadRequest, "bank feed transaction already processed")
		return
	}
	var in bankFeedAddInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.BankAccountID <= 0 {
		writeError(w, http.StatusBadRequest, "bank_account_id required")
		return
	}
	ok, err = exists(ctx, h.DB, `SELECT EXISTS (SELECT 1 FROM bank_accounts WHERE id=$1)`, in.BankAccountID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !ok {
		writeError(w, http.StatusBadRequest, "bank account not found")
		return
	}
	txType := strings.ToLower(strings.TrimSpace(in.Type))
	if txType == "" {
		txType = staged.Type
	}
	if !validBankTransactionType(txType) {
		writeError(w, http.StatusBadRequest, "invalid type")
		return
	}
	if in.AccountID != nil {
		ok, err = exists(ctx, h.DB, `SELECT EXISTS (SELECT 1 FROM accounts WHERE id=$1)`, *in.AccountID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if !ok {
			writeError(w, http.StatusBadRequest, "account not found")
			return
		}
	}
	memo := staged.Memo
	if staged.ExternalID != "" {
		ref := "bank feed " + staged.ExternalID
		if memo == "" {
			memo = ref
		} else {
			memo = memo + " (" + ref + ")"
		}
	}
	cleared := in.Cleared != nil && *in.Cleared
	tx, err := h.DB.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback(ctx)
	var bt models.BankTransaction
	err = tx.QueryRow(ctx, `
		INSERT INTO bank_transactions (bank_account_id, date, type, payee, memo, amount, account_id, cleared)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING `+bankTransactionColumns,
		in.BankAccountID, staged.Date, txType, staged.Payee, memo, staged.Amount, in.AccountID, cleared,
	).Scan(&bt.ID, &bt.BankAccountID, &bt.Date, &bt.Type, &bt.Payee, &bt.Memo,
		&bt.Amount, &bt.AccountID, &bt.Cleared, &bt.CreatedAt)
	if err != nil {
		dbError(w, err)
		return
	}
	if _, err := tx.Exec(ctx, `
		UPDATE bank_feed_transactions SET status='added', bank_transaction_id=$2 WHERE id=$1`,
		id, bt.ID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := tx.Commit(ctx); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(ctx, "add", "bank_feed_transaction", id, fmt.Sprintf("bank transaction %d", bt.ID))
	writeJSON(w, http.StatusCreated, bt)
}

func (h *Handler) MatchBankFeedTransaction(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, err := h.getBankFeedTransaction(ctx, id); err != nil {
		writeError(w, http.StatusNotFound, "bank feed transaction not found")
		return
	}
	var in bankFeedMatchInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.BankTransactionID <= 0 {
		writeError(w, http.StatusBadRequest, "bank_transaction_id required")
		return
	}
	ok, err := exists(ctx, h.DB,
		`SELECT EXISTS (SELECT 1 FROM bank_transactions WHERE id=$1)`, in.BankTransactionID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !ok {
		writeError(w, http.StatusBadRequest, "bank transaction not found")
		return
	}
	tag, err := h.DB.Exec(ctx, `
		UPDATE bank_feed_transactions SET status='matched', bank_transaction_id=$2 WHERE id=$1`,
		id, in.BankTransactionID)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "bank feed transaction not found")
		return
	}
	updated, err := h.getBankFeedTransaction(ctx, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(ctx, "match", "bank_feed_transaction", id,
		fmt.Sprintf("bank transaction %d", in.BankTransactionID))
	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) IgnoreBankFeedTransaction(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	tag, err := h.DB.Exec(ctx,
		`UPDATE bank_feed_transactions SET status='ignored' WHERE id=$1`, id)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "bank feed transaction not found")
		return
	}
	updated, err := h.getBankFeedTransaction(ctx, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(ctx, "ignore", "bank_feed_transaction", id, "")
	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) DeleteBankFeedTransaction(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	tag, err := h.DB.Exec(r.Context(), `DELETE FROM bank_feed_transactions WHERE id=$1`, id)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "bank feed transaction not found")
		return
	}
	h.audit(r.Context(), "delete", "bank_feed_transaction", id, "")
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}
