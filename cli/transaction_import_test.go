package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egermano/balde/app"
	"github.com/egermano/balde/cli"
	"github.com/egermano/balde/store"
)

func TestTransactionImportCreatesUncategorizedTransaction(t *testing.T) {
	dir := setupImportBudget(t)
	path := writeImportCSV(t, dir, "Date,Description,Amount\n2026-03-12,Fixture debit,-12.34\n")
	if _, err := runImportCLI(dir, "transaction", "import", path, "--format", "csv", "--account", "1"); err != nil {
		t.Fatal(err)
	}

	txs := importedTransactions(t, dir)
	if len(txs) != 1 {
		t.Fatalf("got %d transactions, want 1", len(txs))
	}
	tx := txs[0]
	if tx.Amount != -1234 || tx.Description != "Fixture debit" || tx.Date.Format("2006-01-02") != "2026-03-12" ||
		tx.AccountID != "1" || tx.BucketID != "" || tx.Categorized {
		t.Errorf("unexpected imported transaction: %+v", tx)
	}
}

func TestTransactionImportDeduplicatesExactCentsWithinAccount(t *testing.T) {
	dir := setupImportBudget(t)
	if _, err := runImportCLI(dir, "account", "add", "other", "checking", "0"); err != nil {
		t.Fatal(err)
	}
	path := writeImportCSV(t, dir, "Date,Description,Amount\n"+
		"2026-03-12,Fixture debit,-90071992547409.90\n"+
		"2026-03-12,Fixture debit,-90071992547409.91\n"+
		"2026-03-12,Fixture debit,-90071992547409.90\n")
	for _, run := range []struct {
		account, summary string
		total            int
	}{
		{"1", "Imported 2 transaction(s); skipped 1 duplicate(s)", 2},
		{"1", "Imported 0 transaction(s); skipped 3 duplicate(s)", 2},
		{"2", "Imported 2 transaction(s); skipped 1 duplicate(s)", 4},
	} {
		output, err := runImportCLI(dir, "transaction", "import", path, "--format", "csv", "--account", run.account,
			"--map", "date=Date,description=Description,amount=Amount")
		if err != nil || !strings.Contains(output, run.summary) {
			t.Fatalf("import: %v, output %q, want %q", err, output, run.summary)
		}
		txs := importedTransactions(t, dir)
		if len(txs) != run.total {
			t.Fatalf("got %d transactions, want %d", len(txs), run.total)
		}
		amounts := map[int64]int{}
		for _, tx := range txs {
			if tx.AccountID == run.account {
				amounts[tx.Amount]++
			}
		}
		if amounts[-9007199254740990] != 1 || amounts[-9007199254740991] != 1 {
			t.Fatalf("wrong exact amounts in account %s: %v", run.account, amounts)
		}
	}
}

func TestTransactionImportMapOverridesCommonHeaders(t *testing.T) {
	dir := setupImportBudget(t)
	path := writeImportCSV(t, dir, "\ufeff\" Posting Date \",Memo,Transaction Amount,Custom note\r\n"+
		"2026-03-12,Default text,12.3,\"Mapped, exact text \"\r\n")
	for _, flags := range [][]string{nil, {"--map", "description=Custom note"}} {
		args := append([]string{"transaction", "import", path, "--format", "csv", "--account", "1"}, flags...)
		if _, err := runImportCLI(dir, args...); err != nil {
			t.Fatal(err)
		}
	}
	txs := importedTransactions(t, dir)
	descriptions := map[string]int64{}
	for _, tx := range txs {
		descriptions[tx.Description] = tx.Amount
	}
	if len(txs) != 2 || descriptions["Default text"] != 1230 || descriptions["Mapped, exact text "] != 1230 {
		t.Fatalf("unexpected imported rows: %+v", txs)
	}
}

func TestTransactionImportPreflightsAccountBalanceWithoutWriting(t *testing.T) {
	for _, tc := range []struct {
		balance, first, second string
	}{
		{"9223372036854775806", "+0.01", "+0.01"},
		{"-9223372036854775807", "-0.01", "-0.01"},
	} {
		t.Run(tc.balance, func(t *testing.T) {
			dir := setupImportBudget(t)
			if _, err := runImportCLI(dir, "account", "add", "--", "near limit", "checking", tc.balance); err != nil {
				t.Fatal(err)
			}
			path := writeImportCSV(t, dir, "Date,Description,Amount\n2026-03-12,First,"+tc.first+"\n2026-03-12,Second,"+tc.second+"\n")
			if _, err := runImportCLI(dir, "transaction", "import", path, "--format", "csv", "--account", "2"); err == nil || !strings.Contains(err.Error(), "balance would overflow") {
				t.Errorf("got %v, want balance overflow error", err)
			}
			if txs := importedTransactions(t, dir); len(txs) != 0 {
				t.Errorf("failed import wrote transactions: %+v", txs)
			}
			status, err := runImportCLI(dir, "status", "--json")
			if err != nil || !strings.Contains(status, `"balance": `+tc.balance) {
				t.Fatalf("account balance changed: %v, %q", err, status)
			}
			path = writeImportCSV(t, dir, "Date,Description,Amount\n2026-03-12,First,"+tc.first+"\n2026-03-12,First,"+tc.first+"\n")
			for range 2 {
				if _, err := runImportCLI(dir, "transaction", "import", path, "--format", "csv", "--account", "2"); err != nil {
					t.Fatalf("duplicates must not contribute to balance: %v", err)
				}
			}
		})
	}
}

func TestTransactionImportReportsEncryptedPersistenceFailure(t *testing.T) {
	dir := setupImportBudget(t)
	const password = "synthetic-fixture"
	t.Setenv("BALDE_PASSWORD", password)
	if _, err := runImportCLI(dir, "encrypt", "--db", filepath.Join(dir, "balde.db"), "--password", password); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dir, "balde.db")
	if err := os.Chmod(dbPath, 0400); err != nil {
		t.Fatal(err)
	}
	if f, err := os.OpenFile(dbPath, os.O_WRONLY, 0); err == nil {
		f.Close()
		t.Skip("filesystem permits writes to a read-only file")
	}
	path := writeImportCSV(t, dir, "Date,Description,Amount\n2026-03-12,Fixture,1.00\n")
	output, err := runImportCLI(dir, "transaction", "import", path, "--format", "csv", "--account", "1")
	if err == nil || !strings.Contains(err.Error(), "write encrypted file") || strings.Contains(output, "Imported 1") {
		t.Fatalf("want persistence error without success message, got err=%v, output=%q", err, output)
	}
	if txs := importedTransactions(t, dir); len(txs) != 0 {
		t.Fatalf("got transactions after failed persistence: %+v", txs)
	}
}

func TestTransactionImportAcceptsDateFormatsAndSkipsBlankRows(t *testing.T) {
	dir := setupImportBudget(t)
	path := writeImportCSV(t, dir, "Date,Description,Amount\n"+
		"\n   \n,,\n\" \", , \n"+
		"2026-03-12,Fixture,1\n"+
		"2026/03/12,Fixture,1\n"+
		"3/12/2026,Fixture,1\n"+
		"12-03-2026,Fixture,1\n"+
		"2026-03-12T23:30:00-05:00,Fixture,1\n")
	output, err := runImportCLI(dir, "transaction", "import", path, "--format", "csv", "--account", "1")
	if err != nil || !strings.Contains(output, "Imported 1 transaction(s); skipped 4 duplicate(s)") {
		t.Fatalf("import: %v, output %q", err, output)
	}
}

func TestTransactionImportUsesBudgetSeparators(t *testing.T) {
	dir := setupImportBudget(t)
	dbPath := filepath.Join(dir, "balde.db")
	config, err := store.ReadConfig(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	config.DecimalSeparator, config.ThousandsSeparator = ",", "."
	if err := store.WriteConfig(dbPath, config); err != nil {
		t.Fatal(err)
	}
	path := writeImportCSV(t, dir, "Date,Description,Amount\n2026-03-12,Fixture,\"-1.234,56\"\n")
	if _, err := runImportCLI(dir, "transaction", "import", path, "--format", "csv", "--account", "1"); err != nil {
		t.Fatal(err)
	}
	if txs := importedTransactions(t, dir); len(txs) != 1 || txs[0].Amount != -123456 {
		t.Fatalf("unexpected transactions: %+v", txs)
	}
}

func TestTransactionImportRejectsBadInputBeforeWriting(t *testing.T) {
	const header = "Date,Description,Amount\n"
	const valid = "2026-03-12,Fixture,1.00\n"
	for _, tc := range []struct {
		name, data, want, private string
		flags                     []string
	}{
		{"late bad date", header + valid + "PRIVATE-DATE,Fixture,1\n", "line 3: invalid date", "PRIVATE-DATE", nil},
		{"late bad amount", header + valid + "2026-03-12,Fixture,PRIVATE-AMOUNT\n", "line 3: invalid amount", "PRIVATE-AMOUNT", nil},
		{"late cent overflow", header + valid + "2026-03-12,Fixture,-92233720368547758.09\n", "outside signed 64-bit cents range", "-92233720368547758.09", nil},
		{"late precision", header + valid + "2026-03-12,Fixture,1.234\n", "expected one or two decimal digits", "", nil},
		{"late invalid grouping", header + valid + "2026-03-12,Fixture,\"12,34.56\"\n", "incorrect thousands grouping", "", nil},
		{"late blank required cell", header + valid + "2026-03-12, ,1\n", "missing description", "", nil},
		{"late NUL description", header + valid + "2026-03-12,secret\x00text,1\n", "invalid description", "secret", nil},
		{"late short record", header + valid + "2026-03-12,Fixture\n", "line 3: got 2 fields, expected 3", "", nil},
		{"late malformed CSV", header + valid + "2026-03-12,\"Fixture,1\n", "line 3", "", nil},
		{"missing header", "Date,Description,Currency\n" + valid, "missing amount column", "", nil},
		{"invalid map syntax", header + valid, "invalid column mapping", "", []string{"--map", "date"}},
		{"ambiguous header", "Date,Description,Amount,Amount\n", "ambiguous CSV header", "", nil},
		{"missing mapped header", header + valid, "missing mapped CSV header", "", []string{"--map", "amount=Total"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := setupImportBudget(t)
			path := writeImportCSV(t, dir, tc.data)
			args := append([]string{"transaction", "import", path, "--format", "csv", "--account", "1"}, tc.flags...)
			output, err := runImportCLI(dir, args...)
			if err == nil || !strings.Contains(err.Error(), tc.want) || (tc.private != "" && strings.Contains(output, tc.private)) {
				t.Errorf("got err=%v, output=%q; want %q without private cell data", err, output, tc.want)
			}
			if txs := importedTransactions(t, dir); len(txs) != 0 {
				t.Fatalf("failed import wrote transactions: %+v", txs)
			}
		})
	}
}

func TestTransactionImportRejectsMissingFileAndInvalidOptions(t *testing.T) {
	dir := setupImportBudget(t)
	path := writeImportCSV(t, dir, "Date,Description,Amount\n")
	for _, tc := range []struct {
		path, want string
		flags      []string
	}{
		{path, `"account"`, []string{"--format", "csv"}},
		{path, "must not be empty", []string{"--format", "csv", "--account="}},
		{path, `"format"`, []string{"--account", "1"}},
		{path, "unsupported import format", []string{"--format", "ofx", "--account", "1"}},
		{path, "account not found", []string{"--format", "csv", "--account", "999"}},
		{path + ".missing", "open import file", []string{"--format", "csv", "--account", "1"}},
	} {
		_, err := runImportCLI(dir, append([]string{"transaction", "import", tc.path}, tc.flags...)...)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("got %v, want %q for %v", err, tc.want, tc.flags)
		}
	}
}

func setupImportBudget(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	for _, args := range [][]string{
		{"init", "--no-encryption"},
		{"account", "add", "fixture", "checking", "0"},
	} {
		if _, err := runImportCLI(dir, args...); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
	return dir
}

func writeImportCSV(t *testing.T, dir, data string) string {
	t.Helper()
	path := filepath.Join(dir, "fixture.csv")
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func runImportCLI(dir string, args ...string) (string, error) {
	var output bytes.Buffer
	cmd := cli.NewRootCmd()
	cmd.SetArgs(append([]string{"--dir", dir}, args...))
	cmd.SetIn(bytes.NewBufferString("n\n"))
	cmd.SetOut(&output)
	cmd.SetErr(&output)
	err := cmd.Execute()
	return output.String(), err
}

func importedTransactions(t *testing.T, dir string) []app.Transaction {
	t.Helper()
	output, err := runImportCLI(dir, "view", "transactions", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var txs []app.Transaction
	if err := json.Unmarshal([]byte(output), &txs); err != nil {
		t.Fatalf("decode transactions: %v (output %q)", err, output)
	}
	return txs
}
