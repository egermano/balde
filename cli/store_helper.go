package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/egermano/balde/store"
	"github.com/spf13/cobra"
)

func openBudgetDB(cmd *cobra.Command) (store.Store, error) {
	dbPath, err := budgetDBPath(cmd)
	if err != nil {
		return nil, err
	}

	config, err := store.ReadConfig(dbPath)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}

	return openConfiguredBudgetDB(cmd, dbPath, config)
}

func openConfiguredBudgetDB(cmd *cobra.Command, dbPath string, config store.Config) (store.Store, error) {
	envPassword := os.Getenv("BALDE_PASSWORD")

	s, err := store.OpenStore(dbPath, "", envPassword, config)
	if err == nil {
		return s, nil
	}

	if !config.Encrypted {
		return nil, err
	}

	dir, absErr := filepath.Abs(filepath.Dir(dbPath))
	if absErr == nil {
		guideUnlock(cmd, dir)
	}
	return nil, fmt.Errorf("unlock failed: %w", err)
}

func budgetDBPath(cmd *cobra.Command) (string, error) {
	dir, err := cmd.Flags().GetString("dir")
	if err != nil {
		return "", err
	}
	dbPath := "balde.db"
	if dir != "" {
		dbPath = dir + string(os.PathSeparator) + dbPath
	}
	return dbPath, nil
}
