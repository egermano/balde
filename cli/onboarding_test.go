package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egermano/balde/app"
)

func runOnboardingCommand(t *testing.T, input string, args ...string) (string, string, error) {
	t.Helper()
	var out, guidance bytes.Buffer
	cmd := NewRootCmd()
	cmd.SetArgs(args)
	cmd.SetIn(strings.NewReader(input))
	cmd.SetOut(&out)
	cmd.SetErr(&guidance)
	err := cmd.Execute()
	return out.String(), guidance.String(), err
}

func TestOnboardingThroughFirstReport(t *testing.T) {
	t.Setenv("BALDE_ENCRYPTION", "")
	dir := filepath.Join(t.TempDir(), "new budget")
	run := func(hints []string, args ...string) string {
		t.Helper()
		out, guidance, err := runOnboardingCommand(t, "", args...)
		if err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		for _, hint := range hints {
			if !strings.Contains(guidance, hint) {
				t.Fatalf("%v: stderr %q missing %q", args, guidance, hint)
			}
		}
		return out
	}
	if help := run(nil, "--help"); !strings.Contains(help, "balde init") {
		t.Fatalf("root help does not show how to start: %s", help)
	}
	run([]string{"Next steps:", "'" + dir + "'", "Encryption: disabled", "balde account add", "integer cents"}, "init", "--non-interactive", "--dir", dir)
	t.Chdir(dir)
	run([]string{"Next steps:", "balde transaction add <amount> <description> '1' ''", "balde view buckets --json"}, "account", "add", "Checking", "checking", "10000")
	run([]string{"Next steps:", "balde status --json"}, "transaction", "add", "-100", "Coffee", "1", "")
	out := run([]string{"Next steps:", "No further setup is required", "balde view transactions --json"}, "status", "--json")
	var report app.Status
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatalf("invalid report JSON %q: %v", out, err)
	}
	if len(report.Accounts) != 1 || len(report.Transactions) != 1 ||
		report.Accounts[0].Name != "Checking" || report.Transactions[0].Amount != -100 {
		t.Fatalf("report does not contain the expected account and transaction: %+v", report)
	}
}

func TestOnboardingResumesAfterUnlock(t *testing.T) {
	const secret = "test-onboarding-secret"
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("BALDE_ENCRYPTION", "true")
	t.Setenv("BALDE_PASSWORD", secret)
	dir := filepath.Join(t.TempDir(), "encrypted budget")
	run := func(wantError bool, hint string, args ...string) {
		t.Helper()
		out, guidance, err := runOnboardingCommand(t, "", args...)
		if (err != nil) != wantError || !strings.Contains(guidance, hint) ||
			strings.Contains(out+guidance, secret) || (err != nil && strings.Contains(err.Error(), secret)) {
			t.Fatalf("%v: stdout=%q stderr=%q err=%v; expected guidance %q and error=%t without secrets", args, out, guidance, err, hint, wantError)
		}
	}
	run(false, "Encryption: enabled", "init", "--non-interactive", "--dir", dir)
	t.Chdir(dir)
	run(false, "balde transaction add", "account", "add", "Checking", "checking", "0")
	t.Setenv("BALDE_PASSWORD", "")
	if _, _, err := runOnboardingCommand(t, "", "lock"); err != nil {
		t.Fatal(err)
	}
	run(true, "&& balde unlock", "status", "--json")
	t.Setenv("BALDE_PASSWORD", secret)
	run(false, "balde transaction add <amount> <description> '1' ''", "unlock")
	t.Setenv("BALDE_PASSWORD", "")
	run(false, "balde status --json", "transaction", "add", "100", "Income", "1", "")
	run(false, "No further setup is required", "status", "--json")
}

func TestOnboardingRecoversWithoutRepeatingWrites(t *testing.T) {
	t.Setenv("BALDE_ENCRYPTION", "")
	dir := filepath.Join(t.TempDir(), "budget")
	checkFailure := func(hint string, args ...string) {
		t.Helper()
		out, guidance, err := runOnboardingCommand(t, "", args...)
		if err == nil || !strings.Contains(guidance, hint) ||
			strings.Contains(out, "Budget initialized.") || strings.Contains(out, "created:") {
			t.Fatalf("%v: stdout=%q stderr=%q err=%v; expected %q without success", args, out, guidance, err, hint)
		}
	}
	checkFailure("balde init --dir '"+dir+"'", "init", "--dir", dir)
	_, guidance, err := runOnboardingCommand(t, "n\n", "init", "--dir", dir)
	if err != nil || !strings.Contains(guidance, "balde account add") {
		t.Fatalf("interactive init after cancellation: guidance=%q err=%v", guidance, err)
	}
	t.Chdir(dir)
	checkFailure("integer cents", "account", "add", "Checking", "checking", "invalid")
	if _, _, err := runOnboardingCommand(t, "", "account", "add", "Checking", "checking", "0"); err != nil {
		t.Fatal(err)
	}
	checkFailure("&& balde status --json", "init")
	checkFailure("integer cents", "transaction", "add", "invalid", "Coffee", "1", "")
	out, guidance, err := runOnboardingCommand(t, "", "status", "--json")
	var report app.Status
	if err != nil || json.Unmarshal([]byte(out), &report) != nil || len(report.Accounts) != 1 ||
		len(report.Transactions) != 0 || !strings.Contains(guidance, "balde transaction add") {
		t.Fatalf("unexpected state after invalid edits: stdout=%q stderr=%q err=%v", out, guidance, err)
	}
}

func TestOnboardingDoesNotInitializeOverPartialBudget(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "balde.db")
	original := []byte("recoverable budget fixture")
	if err := os.WriteFile(dbPath, original, 0600); err != nil {
		t.Fatal(err)
	}
	out, guidance, err := runOnboardingCommand(t, "", "init", "--no-encryption", "--dir", dir)
	if err == nil || strings.Contains(out, "Budget initialized.") || !strings.Contains(guidance, "Recover the original files") {
		t.Fatalf("stdout=%q stderr=%q err=%v", out, guidance, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "balde.json")); !os.IsNotExist(err) {
		t.Fatalf("no config should be created in a partial budget: %v", err)
	}
	current, err := os.ReadFile(dbPath)
	if err != nil || !bytes.Equal(current, original) {
		t.Fatalf("original database changed: %v", err)
	}
}
