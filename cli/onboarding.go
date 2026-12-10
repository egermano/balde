package cli

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egermano/balde/app"
	"github.com/spf13/cobra"
)

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

func onboardingDir(cmd *cobra.Command) string {
	db, _ := budgetDBPath(cmd)
	dir, err := filepath.Abs(filepath.Dir(db))
	if err != nil {
		return filepath.Dir(db)
	}
	return dir
}

func budgetCommand(dir, invocation string) string {
	return "  cd " + shellQuote(dir) + " && balde " + invocation
}

func nextSteps(cmd *cobra.Command, lines ...string) {
	w := cmd.ErrOrStderr()
	fmt.Fprintln(w, "Next steps:")
	for _, line := range lines {
		fmt.Fprintln(w, line)
	}
}

func guideAccount(cmd *cobra.Command, dir string) {
	nextSteps(cmd, "Create an account:",
		budgetCommand(dir, "account add <name> <type> <balance>"),
		"Replace the placeholders with the account name (quote it if it contains spaces), type (checking, savings, or credit), and opening balance in integer cents.")
}

func guideInitRetry(cmd *cobra.Command, dir string) {
	nextSteps(cmd, "Retry setup in a terminal, or see the options for unattended setup:",
		"  balde init --dir "+shellQuote(dir),
		"  balde init --help")
}

func guideWriteRecovery(cmd *cobra.Command, dir string) {
	nextSteps(cmd, "Check what is already saved before changing the input and retrying:",
		budgetCommand(dir, "status --json"))
}

func guideUnlock(cmd *cobra.Command, dir string) {
	nextSteps(cmd, "Unlock this budget:",
		budgetCommand(dir, "unlock"),
		"Enter the password locally in a terminal, or inject BALDE_PASSWORD through your environment's secret mechanism. Then retry the original command.")
}

func guideTransaction(cmd *cobra.Command, dir, accountID string) {
	nextSteps(cmd, "Record a transaction:",
		budgetCommand(dir, "transaction add <amount> <description> "+shellQuote(accountID)+" ''"),
		"Replace <amount> with integer cents (positive for income, negative for an expense) and <description> with a quoted description.",
		"Use '' for an uncategorized transaction, or replace it with a bucket ID from:",
		budgetCommand(dir, "view buckets --json"))
}

func guideReport(cmd *cobra.Command, dir string) {
	nextSteps(cmd, "Read your budget report now, or record more transactions first:",
		budgetCommand(dir, "status --json"))
}

func guideFromStatus(cmd *cobra.Command, dir string, status app.Status) {
	switch {
	case len(status.Accounts) == 0:
		guideAccount(cmd, dir)
	case len(status.Transactions) == 0:
		guideTransaction(cmd, dir, status.Accounts[0].ID)
	default:
		nextSteps(cmd, "No further setup is required. To see individual transactions:",
			budgetCommand(dir, "view transactions --json"))
	}
}
