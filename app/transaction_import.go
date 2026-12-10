package app

import (
	"fmt"
	"math"
	"time"
)

type TransactionImportRow struct {
	Date        time.Time
	Description string
	Amount      int64
}

// ImportTransactions adds parsed transactions to one account, skipping matches
// on calendar date, exact cents, and description.
func (a *App) ImportTransactions(accountID string, rows []TransactionImportRow) (imported, skipped int, err error) {
	account, err := a.store.GetAccount(accountID)
	if err != nil {
		return 0, 0, err
	}
	history, err := a.store.ListTransactions()
	if err != nil {
		return 0, 0, err
	}

	type key struct {
		day         string
		description string
		amount      int64
	}
	seen := make(map[key]struct{})
	for _, tx := range history {
		if tx.AccountID == account.ID {
			seen[key{tx.Date.Format(time.DateOnly), tx.Description, tx.Amount}] = struct{}{}
		}
	}
	// Plan the writes and check every intermediate balance. Without this
	// check, SQLite can promote overflowing integer arithmetic to REAL.
	balance := account.Balance
	pending := make([]TransactionImportRow, 0, len(rows))
	for _, row := range rows {
		k := key{row.Date.Format(time.DateOnly), row.Description, row.Amount}
		if _, ok := seen[k]; ok {
			skipped++
			continue
		}
		if (row.Amount > 0 && balance > math.MaxInt64-row.Amount) ||
			(row.Amount < 0 && balance < math.MinInt64-row.Amount) {
			return 0, 0, fmt.Errorf("account %s balance would overflow signed 64-bit cents", account.ID)
		}
		balance += row.Amount
		seen[k] = struct{}{}
		pending = append(pending, row)
	}
	for _, row := range pending {
		if _, err := a.budget.AddTransaction(row.Amount, row.Description, row.Date, account.ID, ""); err != nil {
			return imported, skipped, fmt.Errorf("after importing %d transaction(s): %w", imported, err)
		}
		imported++
	}
	return imported, skipped, nil
}
