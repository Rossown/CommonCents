package budget

import (
	"context"
	"crypto/sha256"
	"encoding/csv"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"io"
	"strings"
)

type importInput struct {
	AccountID int64  `json:"account_id"`
	CSV       string `json:"csv"`
}

func importCSV(ctx context.Context, tx pgx.Tx, h int64, v importInput) error {
	csvText := strings.TrimPrefix(v.CSV, "\ufeff")
	if len(csvText) > 256<<10 {
		return invalid("CSV file is too large (maximum 256 KiB)")
	}
	reader := csv.NewReader(strings.NewReader(csvText))
	reader.FieldsPerRecord = 4
	header, e := reader.Read()
	if e != nil {
		return invalid("Invalid CSV header")
	}
	for i, want := range []string{"date", "description", "amount", "category"} {
		if strings.ToLower(strings.TrimSpace(header[i])) != want {
			return invalid("CSV header must be date,description,amount,category")
		}
	}
	var exists bool
	if e = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM accounts WHERE household_id=$1 AND id=$2)", h, v.AccountID).Scan(&exists); e != nil {
		return e
	}
	if !exists {
		return notFound()
	}
	digest := sha256.Sum256([]byte(strings.ReplaceAll(csvText, "\r\n", "\n")))
	tag, e := tx.Exec(ctx, "INSERT INTO import_receipts(household_id,account_id,digest) VALUES($1,$2,$3) ON CONFLICT DO NOTHING", h, v.AccountID, digest[:])
	if e != nil {
		return e
	}
	if tag.RowsAffected() == 0 {
		return conflict("This CSV has already been imported into this account")
	}
	for row := 2; ; row++ {
		fields, e := reader.Read()
		if errors.Is(e, io.EOF) {
			if row == 2 {
				return invalid("CSV contains no transactions")
			}
			return nil
		}
		if e != nil || row > 1001 {
			return invalid(fmt.Sprintf("Invalid CSV row %d (maximum 1000 rows)", row))
		}
		amount, e := decimalCents(fields[2])
		if e != nil || amount == 0 {
			return invalid(fmt.Sprintf("Invalid amount on row %d", row))
		}
		t := transactionInput{AccountID: v.AccountID, Date: strings.TrimSpace(fields[0]), Description: fields[1], Amount: amount, Kind: "income", Split: "none"}
		category := strings.TrimSpace(fields[3])
		if amount < 0 {
			t.Kind = "expense"
			t.Amount = -amount
		}
		if category != "" {
			if t.Kind != "expense" {
				return invalid(fmt.Sprintf("Income row %d must have an empty category", row))
			}
			var id int64
			e = tx.QueryRow(ctx, "SELECT id FROM categories WHERE household_id=$1 AND lower(name)=lower($2)", h, category).Scan(&id)
			if errors.Is(e, pgx.ErrNoRows) {
				return invalid(fmt.Sprintf("Unknown category on row %d", row))
			}
			if e != nil {
				return e
			}
			t.CategoryID = &id
		}
		if e = saveTransaction(ctx, tx, h, t, nil); e != nil {
			var validation apiError
			if errors.As(e, &validation) {
				return invalid(fmt.Sprintf("Row %d: %s", row, validation.message))
			}
			return e
		}
	}
}
