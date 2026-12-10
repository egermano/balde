package cli

import (
	"fmt"
	"strconv"

	"github.com/egermano/balde/app"
	"github.com/egermano/balde/core"
	"github.com/egermano/balde/plugin"
	"github.com/egermano/balde/store"
)

type reportMoney store.Config

func (m reportMoney) cell(cents int64) plugin.ReportCell {
	return plugin.ReportCell{
		Text:     core.FormatAmount(cents, m.DecimalSeparator, m.ThousandsSeparator, m.CurrencySymbol),
		Negative: cents < 0,
	}
}

func textCell(text string) plugin.ReportCell { return plugin.ReportCell{Text: text} }

func statusReport(a *app.App, money reportMoney) ([]plugin.ReportTable, error) {
	status, err := a.Status()
	if err != nil {
		return nil, err
	}
	return []plugin.ReportTable{
		{
			Title: "Summary",
			Columns: []plugin.ReportColumn{{Label: "Accounts", Numeric: true}, {Label: "Buckets", Numeric: true},
				{Label: "Transactions", Numeric: true}, {Label: "Rain", Numeric: true}},
			Rows: [][]plugin.ReportCell{{textCell(strconv.Itoa(len(status.Accounts))),
				textCell(strconv.Itoa(len(status.Buckets))), textCell(strconv.Itoa(len(status.Transactions))), money.cell(status.Rain)}},
		},
		accountTable(status.Accounts, money), bucketTable(status.Buckets, money), transactionTable(status.Transactions, money),
	}, nil
}

func rainReport(a *app.App, money reportMoney) ([]plugin.ReportTable, error) {
	rain, err := a.Rain()
	if err != nil {
		return nil, err
	}
	return []plugin.ReportTable{{
		Title: "Available to allocate", Columns: []plugin.ReportColumn{{Label: "Amount", Numeric: true}},
		Rows: [][]plugin.ReportCell{{money.cell(rain)}},
	}}, nil
}

func accountsReport(a *app.App, money reportMoney) ([]plugin.ReportTable, error) {
	rows, err := a.ListAccounts()
	return []plugin.ReportTable{accountTable(rows, money)}, err
}

func bucketsReport(a *app.App, money reportMoney) ([]plugin.ReportTable, error) {
	rows, err := a.ListBuckets()
	return []plugin.ReportTable{bucketTable(rows, money)}, err
}

func transactionsReport(a *app.App, money reportMoney) ([]plugin.ReportTable, error) {
	rows, err := a.ListTransactions()
	return []plugin.ReportTable{transactionTable(rows, money)}, err
}

func accountTable(accounts []app.Account, money reportMoney) plugin.ReportTable {
	t := plugin.ReportTable{
		Title:   "Accounts",
		Columns: []plugin.ReportColumn{{Label: "Name", Wide: true}, {Label: "Type"}, {Label: "Balance", Numeric: true}, {Label: "ID"}},
	}
	for _, a := range accounts {
		t.Rows = append(t.Rows, []plugin.ReportCell{textCell(a.Name), textCell(string(a.Type)), money.cell(a.Balance), textCell(a.ID)})
	}
	return t
}

func bucketTable(buckets []app.Bucket, money reportMoney) plugin.ReportTable {
	t := plugin.ReportTable{
		Title: "Buckets",
		Columns: []plugin.ReportColumn{{Label: "Name", Wide: true}, {Label: "Target", Numeric: true}, {Label: "Balance", Numeric: true},
			{Label: "Fill", Numeric: true}, {Label: "State"}, {Label: "ID"}},
	}
	for _, b := range buckets {
		fill := "Not set"
		if b.Target > 0 {
			fill = fmt.Sprintf("%.1f%%", b.FillPercent)
		}
		state := "Active"
		if b.Archived {
			state = "Archived"
		}
		t.Rows = append(t.Rows, []plugin.ReportCell{textCell(b.Name), money.cell(b.Target), money.cell(b.Balance),
			textCell(fill), textCell(state), textCell(b.ID)})
	}
	return t
}

func transactionTable(transactions []app.Transaction, money reportMoney) plugin.ReportTable {
	t := plugin.ReportTable{
		Title: "Transactions",
		Columns: []plugin.ReportColumn{{Label: "Date"}, {Label: "Description", Wide: true}, {Label: "Amount", Numeric: true},
			{Label: "Account ID"}, {Label: "Bucket ID"}, {Label: "ID"}},
	}
	for _, tx := range transactions {
		bucket := "Uncategorized"
		if tx.Categorized {
			bucket = tx.BucketID
		}
		t.Rows = append(t.Rows, []plugin.ReportCell{textCell(tx.Date.Format("2006-01-02")), textCell(tx.Description),
			money.cell(tx.Amount), textCell(tx.AccountID), textCell(bucket), textCell(tx.ID)})
	}
	return t
}
