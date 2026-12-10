package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/egermano/balde/app"
	csvimport "github.com/egermano/balde/import"
	"github.com/egermano/balde/store"
	"github.com/spf13/cobra"
)

func newTransactionImportCmd() *cobra.Command {
	var format, accountID, mapping string
	cmd := &cobra.Command{
		Use:   "import <file>",
		Short: "Import uncategorized transactions from a CSV file",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if format != "csv" {
				return fmt.Errorf("unsupported import format %q (expected csv)", format)
			}
			if strings.TrimSpace(accountID) == "" {
				return fmt.Errorf("--account must not be empty")
			}
			file, err := os.Open(args[0])
			if err != nil {
				return fmt.Errorf("open import file: %w", err)
			}
			defer file.Close()

			dbPath, err := budgetDBPath(cmd)
			if err != nil {
				return err
			}
			config, err := store.ReadConfig(dbPath)
			if err != nil {
				return fmt.Errorf("read config: %w", err)
			}
			rows, err := csvimport.Parse(file, csvimport.Options{
				Mapping:            mapping,
				DecimalSeparator:   config.DecimalSeparator,
				ThousandsSeparator: config.ThousandsSeparator,
			})
			if err != nil {
				return fmt.Errorf("import CSV: %w", err)
			}

			s, err := openConfiguredBudgetDB(cmd, dbPath, config)
			if err != nil {
				return fmt.Errorf("open db: %w", err)
			}
			a := app.New("default", s)
			input := make([]app.TransactionImportRow, len(rows))
			for i, row := range rows {
				input[i] = app.TransactionImportRow(row)
			}
			imported, skipped, importErr := a.ImportTransactions(accountID, input)
			closeErr := s.Close() // Closing an encrypted store persists the changes.
			if importErr != nil && closeErr != nil {
				return fmt.Errorf("import transactions: %w; close db: %w", importErr, closeErr)
			}
			if importErr != nil {
				return fmt.Errorf("import transactions: %w", importErr)
			}
			if closeErr != nil {
				return fmt.Errorf("close db: %w", closeErr)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Imported %d transaction(s); skipped %d duplicate(s)\n", imported, skipped)
			return nil
		},
	}
	cmd.Flags().StringVar(&format, "format", "", "import format (csv)")
	cmd.Flags().StringVar(&accountID, "account", "", "target account ID")
	cmd.Flags().StringVar(&mapping, "map", "", "override CSV headers (date=Date,description=Memo,amount=Amount)")
	_ = cmd.MarkFlagRequired("format")
	_ = cmd.MarkFlagRequired("account")
	return cmd
}
