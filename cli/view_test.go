package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/egermano/balde/cli"
	"github.com/egermano/balde/store"
)

func TestViewCmd_Accounts(t *testing.T) {
	t.Chdir(t.TempDir()) // Run from outside each budget directory.
	tests := []struct {
		name     string
		accounts [][]string
		wantText string
		wantJSON string
	}{
		{
			name:     "empty",
			wantJSON: `[]`,
		},
		{
			name: "multiple accounts",
			accounts: [][]string{
				{"My Checking", "checking", "123456"},
				{"Credit Card", "credit", "-50000"},
			},
			wantText: "1\tMy Checking\tchecking\tR$1.234,56\n2\tCredit Card\tcredit\t-R$500,00\n",
			wantJSON: `[
				{"id":"1","name":"My Checking","type":"checking","balance":123456},
				{"id":"2","name":"Credit Card","type":"credit","balance":-50000}
			]`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			budgetDir := t.TempDir()
			run := func(args ...string) []byte {
				t.Helper()
				var buf bytes.Buffer
				cmd := cli.NewRootCmd()
				cmd.SetArgs(append([]string{"--dir", budgetDir}, args...))
				cmd.SetOut(&buf)
				if err := cmd.Execute(); err != nil {
					t.Fatalf("%v: %v", args, err)
				}
				return buf.Bytes()
			}
			run("init", "--no-encryption")

			dbPath := filepath.Join(budgetDir, "balde.db")
			config, err := store.ReadConfig(dbPath)
			if err != nil {
				t.Fatalf("read config: %v", err)
			}
			config.CurrencySymbol = "R$"
			config.DecimalSeparator = ","
			config.ThousandsSeparator = "."
			if err := store.WriteConfig(dbPath, config); err != nil {
				t.Fatalf("write config: %v", err)
			}
			for _, account := range tt.accounts {
				run(append([]string{"account", "add", "--"}, account...)...)
			}

			if got := string(run("view", "accounts")); got != tt.wantText {
				t.Errorf("text output = %q, want %q", got, tt.wantText)
			}

			viewJSON := run("view", "accounts", "--json")
			var status struct {
				Accounts json.RawMessage `json:"accounts"`
			}
			if err := json.Unmarshal(run("status", "--json"), &status); err != nil {
				t.Fatalf("parse status JSON: %v", err)
			}
			decodeAccounts := func(data []byte) []map[string]json.RawMessage {
				t.Helper()
				var accounts []map[string]json.RawMessage
				if err := json.Unmarshal(data, &accounts); err != nil {
					t.Fatalf("parse accounts JSON %s: %v", data, err)
				}
				return accounts
			}
			view := decodeAccounts(viewJSON)
			if !reflect.DeepEqual(view, decodeAccounts([]byte(tt.wantJSON))) {
				t.Errorf("view accounts JSON = %s, want %s", viewJSON, tt.wantJSON)
			}
			if !reflect.DeepEqual(view, decodeAccounts(status.Accounts)) {
				t.Errorf("view accounts JSON = %s, status accounts JSON = %s", viewJSON, status.Accounts)
			}
		})
	}
}

func TestViewCmd_BucketsJSON(t *testing.T) {
	dir := t.TempDir()
	os.Chdir(dir)
	setupInitBudget(t)

	root := cli.NewRootCmd()
	root.SetArgs([]string{"bucket", "add", "extra1", "50000"})
	root.SetOut(os.Stdout)
	root.SetErr(os.Stderr)
	root.Execute()

	root = cli.NewRootCmd()
	root.SetArgs([]string{"bucket", "add", "extra2", "30000"})
	root.SetOut(os.Stdout)
	root.SetErr(os.Stderr)
	root.Execute()

	var buf bytes.Buffer
	cmd := cli.NewRootCmd()
	cmd.SetArgs([]string{"view", "buckets", "--json"})
	cmd.SetOut(&buf)
	cmd.SetErr(os.Stderr)

	if err := cmd.Execute(); err != nil {
		t.Fatalf("view buckets failed: %v", err)
	}

	var buckets []map[string]interface{}
	if err := json.Unmarshal(buf.Bytes(), &buckets); err != nil {
		t.Fatalf("parse JSON: %v\noutput: %s", err, buf.String())
	}
	if len(buckets) != 8 {
		t.Errorf("expected 8 buckets (6 default + 2 added), got %d", len(buckets))
	}
}

func TestViewCmd_TransactionsJSON(t *testing.T) {
	dir := t.TempDir()
	os.Chdir(dir)
	setupInitBudget(t)

	root := cli.NewRootCmd()
	root.SetArgs([]string{"account", "add", "checking", "checking", "100000"})
	root.SetOut(os.Stdout)
	root.SetErr(os.Stderr)
	root.Execute()

	root = cli.NewRootCmd()
	root.SetArgs([]string{"bucket", "add", "housing", "50000"})
	root.SetOut(os.Stdout)
	root.SetErr(os.Stderr)
	root.Execute()

	root = cli.NewRootCmd()
	root.SetArgs([]string{"transaction", "add", "-50000", "rent", "1", "1"})
	root.SetOut(os.Stdout)
	root.SetErr(os.Stderr)
	root.Execute()

	var buf bytes.Buffer
	cmd := cli.NewRootCmd()
	cmd.SetArgs([]string{"view", "transactions", "--json"})
	cmd.SetOut(&buf)
	cmd.SetErr(os.Stderr)

	if err := cmd.Execute(); err != nil {
		t.Fatalf("view transactions failed: %v", err)
	}

	var txs []map[string]interface{}
	if err := json.Unmarshal(buf.Bytes(), &txs); err != nil {
		t.Fatalf("parse JSON: %v\noutput: %s", err, buf.String())
	}
	if len(txs) != 1 {
		t.Errorf("expected 1 transaction, got %d", len(txs))
	}
}
