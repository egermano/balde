package cli

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egermano/balde/app"
	"github.com/egermano/balde/store"
	"github.com/egermano/balde/version"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

type Config struct {
	Frequency          string `json:"frequency"`
	CurrencySymbol     string `json:"currency_symbol"`
	DecimalSeparator   string `json:"decimal_separator"`
	ThousandsSeparator string `json:"thousands_separator"`
}

func DefaultConfig() Config {
	return Config{
		Frequency:          "monthly",
		CurrencySymbol:     "$",
		DecimalSeparator:   ".",
		ThousandsSeparator: ",",
	}
}

func NewRootCmd() *cobra.Command {
	var dir string
	root := &cobra.Command{
		Use:     "balde",
		Short:   "Budget manager CLI using the bucket method",
		Long:    "Budget manager CLI using the bucket method.\n\nRun balde init --help to set up a new budget.",
		Version: fmt.Sprintf("%s (%s, %s)", version.Version, version.Commit, version.BuildDate),
	}
	root.PersistentFlags().StringVarP(&dir, "dir", "d", "", "Budget directory")
	root.PersistentFlags().Bool("experimental", false, "opt in to experimental features")

	root.AddCommand(newInitCmd())
	root.AddCommand(newUnlockCmd())
	root.AddCommand(newLockCmd())
	root.AddCommand(newEncryptCmd())
	root.AddCommand(newAccountCmd())
	root.AddCommand(newBucketCmd())
	root.AddCommand(newTransactionCmd())
	root.AddCommand(newAllocateCmd())
	root.AddCommand(newRainCmd())
	root.AddCommand(newViewCmd())
	root.AddCommand(newStatusCmd())
	root.AddCommand(newPluginCmd())
	registerInstalledPluginCommands(root)
	return root
}

func newInitCmd() *cobra.Command {
	var password string
	var noEncryption bool
	var nonInteractive bool

	cmd := &cobra.Command{
		Use:   "init",
		Short: "Initialize a new budget",
		Long: `Initialize a new budget in the current directory or choose a directory with --dir.
Use a private directory that will survive future sessions, outside any Git repository.

Run balde init in a terminal to choose whether to enable encryption.
For unattended setup, use balde init --no-encryption for a plain budget.
For an encrypted budget, inject BALDE_PASSWORD through your environment's secret
mechanism, set BALDE_ENCRYPTION=true, and run balde init --non-interactive.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			dir := ""
			var err error
			if cmd.Flags().Lookup("dir") != nil {
				dir, err = cmd.Flags().GetString("dir")
				if err != nil {
					return err
				}
			}
			origDir, err := os.Getwd()
			if err != nil {
				return err
			}
			defer os.Chdir(origDir)

			if dir != "" {
				if err := os.MkdirAll(dir, 0755); err != nil {
					return fmt.Errorf("create directory: %w", err)
				}
				if err := os.Chdir(dir); err != nil {
					return fmt.Errorf("change directory: %w", err)
				}
			}

			budgetDir, err := os.Getwd()
			if err != nil {
				return err
			}
			configPath := "balde.json"
			dbPath := "balde.db"

			_, configErr := os.Lstat(configPath)
			_, dbErr := os.Lstat(dbPath)
			switch {
			case configErr == nil && dbErr == nil:
				nextSteps(cmd, "Resume the existing budget:",
					budgetCommand(budgetDir, "status --json"))
				return fmt.Errorf("budget already initialized in this directory")
			case configErr == nil || dbErr == nil:
				nextSteps(cmd, "Check that balde.json and balde.db are both present. Recover the original files before continuing; do not initialize over them.")
				return fmt.Errorf("incomplete budget in this directory")
			case !os.IsNotExist(configErr):
				return fmt.Errorf("check config: %w", configErr)
			case !os.IsNotExist(dbErr):
				return fmt.Errorf("check database: %w", dbErr)
			}

			var s store.Store
			encrypted := false

			encryptionEnv := os.Getenv("BALDE_ENCRYPTION")
			if noEncryption {
				encrypted = false
			} else if password != "" {
				encrypted = true
			} else if encryptionEnv == "true" {
				password = os.Getenv("BALDE_PASSWORD")
				if password == "" {
					return fmt.Errorf("password required when encryption enabled (use --password flag or BALDE_PASSWORD env var)")
				}
				encrypted = true
			} else if encryptionEnv == "false" || (nonInteractive && encryptionEnv == "") {
				encrypted = false
			} else if encryptionEnv != "" {
				return fmt.Errorf("BALDE_ENCRYPTION must be 'true' or 'false'")
			} else {
				w := cmd.ErrOrStderr()
				input := cmd.InOrStdin()
				fmt.Fprint(w, "Enable encryption? (y/N): ")
				scanner := bufio.NewScanner(input)
				if !scanner.Scan() {
					fmt.Fprintln(w)
					guideInitRetry(cmd, budgetDir)
					return fmt.Errorf("initialization canceled before choosing encryption")
				}
				response := strings.ToLower(strings.TrimSpace(scanner.Text()))
				switch response {
				case "", "n", "no":
				case "y", "yes":
					encrypted = true

					in, ok := input.(*os.File)
					if !ok || !term.IsTerminal(int(in.Fd())) {
						guideInitRetry(cmd, budgetDir)
						return fmt.Errorf("interactive password entry requires a terminal")
					}
					fmt.Fprint(w, "Enter password: ")
					bytePassword, err := term.ReadPassword(int(in.Fd()))
					fmt.Fprintln(w)
					if err != nil {
						guideInitRetry(cmd, budgetDir)
						return fmt.Errorf("read password: %w", err)
					}
					password = string(bytePassword)
					if password == "" {
						guideInitRetry(cmd, budgetDir)
						return fmt.Errorf("password must not be empty")
					}

					fmt.Fprint(w, "Confirm password: ")
					bytePassword2, err := term.ReadPassword(int(in.Fd()))
					fmt.Fprintln(w)
					if err != nil {
						guideInitRetry(cmd, budgetDir)
						return fmt.Errorf("read password: %w", err)
					}
					if password != string(bytePassword2) {
						guideInitRetry(cmd, budgetDir)
						return fmt.Errorf("passwords do not match")
					}
				default:
					fmt.Fprintln(w)
					guideInitRetry(cmd, budgetDir)
					return fmt.Errorf("answer yes or no to the encryption prompt")
				}
			}

			cfg := DefaultConfig()

			if encrypted {
				cfgEnc := store.Config{
					Frequency:          cfg.Frequency,
					CurrencySymbol:     cfg.CurrencySymbol,
					DecimalSeparator:   cfg.DecimalSeparator,
					ThousandsSeparator: cfg.ThousandsSeparator,
					Encrypted:          true,
				}
				if err := store.WriteConfig(dbPath, cfgEnc); err != nil {
					return fmt.Errorf("write config: %w", err)
				}

				s, err = store.OpenStore(dbPath, password, os.Getenv("BALDE_PASSWORD"), cfgEnc)
			} else {
				cfgPlain := store.Config{
					Frequency:          cfg.Frequency,
					CurrencySymbol:     cfg.CurrencySymbol,
					DecimalSeparator:   cfg.DecimalSeparator,
					ThousandsSeparator: cfg.ThousandsSeparator,
					Encrypted:          false,
				}
				if err := store.WriteConfig(dbPath, cfgPlain); err != nil {
					return fmt.Errorf("write config: %w", err)
				}

				s, err = store.NewSQLiteStore(dbPath)
			}

			if err != nil {
				return fmt.Errorf("create db: %w", err)
			}
			defer s.Close()

			a := app.New("default", s)
			defaultBuckets := []struct {
				name   string
				target int64
			}{
				{"financial freedom", 0},
				{"fixed costs", 0},
				{"pleasures", 0},
				{"comfort", 0},
				{"knowledge", 0},
				{"goals", 0},
			}
			for _, db := range defaultBuckets {
				if _, err := a.AddBucket(db.name, db.target); err != nil {
					return fmt.Errorf("create default bucket %s: %w", db.name, err)
				}
			}

			fmt.Fprintln(cmd.OutOrStdout(), "Budget initialized.")
			encryption := "disabled"
			if encrypted {
				encryption = "enabled"
			}
			fmt.Fprintf(cmd.ErrOrStderr(), "Budget directory: %s\nEncryption: %s\n", budgetDir, encryption)
			guideAccount(cmd, budgetDir)
			return nil
		},
	}

	cmd.Flags().StringVarP(&password, "password", "p", "", "Password for encryption")
	cmd.Flags().BoolVar(&noEncryption, "no-encryption", false, "Disable encryption (useful for automation)")
	cmd.Flags().BoolVar(&nonInteractive, "non-interactive", false, "Run in non-interactive mode (reads from BALDE_ENCRYPTION env var)")
	return cmd
}

func newUnlockCmd() *cobra.Command {
	var password string
	var dbPath string

	cmd := &cobra.Command{
		Use:   "unlock",
		Short: "Unlock an encrypted budget database",
		RunE: func(cmd *cobra.Command, args []string) error {
			if dbPath == "" {
				dbPath = "balde.db"
			}

			config, err := store.ReadConfig(dbPath)
			if err != nil {
				return fmt.Errorf("read config: %w", err)
			}

			if !config.Encrypted {
				return fmt.Errorf("database is not encrypted")
			}

			envPassword := os.Getenv("BALDE_PASSWORD")
			if password == "" && envPassword == "" {
				in, ok := cmd.InOrStdin().(*os.File)
				if !ok || !term.IsTerminal(int(in.Fd())) {
					return fmt.Errorf("password required: run balde unlock locally or inject BALDE_PASSWORD through your secret mechanism")
				}
				w := cmd.ErrOrStderr()
				fmt.Fprint(w, "Enter password: ")
				value, err := term.ReadPassword(int(in.Fd()))
				fmt.Fprintln(w)
				if err != nil {
					return fmt.Errorf("read password: %w; retry balde unlock", err)
				}
				password = string(value)
				if password == "" {
					return fmt.Errorf("password required; retry balde unlock")
				}
			}

			if password == "" {
				password = envPassword
			}

			s, err := store.OpenStore(dbPath, password, "", config)
			if err != nil {
				return fmt.Errorf("unlock failed: %w", err)
			}
			defer s.Close()

			sessionPath := store.GetSessionPath(dbPath)
			fmt.Fprintln(cmd.OutOrStdout(), "Successfully unlocked database. Session valid for 30 minutes.")
			fmt.Fprintf(cmd.OutOrStdout(), "Session file: %s\n", sessionPath)

			if filepath.Base(dbPath) == "balde.db" {
				dir, dirErr := filepath.Abs(filepath.Dir(dbPath))
				status, statusErr := app.New("default", s).Status()
				if dirErr == nil && statusErr == nil {
					guideFromStatus(cmd, dir, status)
				} else if dirErr == nil {
					guideReport(cmd, dir)
				}
			}
			return nil
		},
	}

	cmd.Flags().StringVarP(&password, "password", "p", "", "Password for encryption")
	cmd.Flags().StringVarP(&dbPath, "db", "", "balde.db", "Path to budget database")

	return cmd
}

func newEncryptCmd() *cobra.Command {
	var password string
	var dbPath string

	cmd := &cobra.Command{
		Use:   "encrypt",
		Short: "Convert a plain budget database to encrypted",
		RunE: func(cmd *cobra.Command, args []string) error {
			if dbPath == "" {
				dbPath = "balde.db"
			}

			config, err := store.ReadConfig(dbPath)
			if err != nil {
				return fmt.Errorf("read config: %w", err)
			}

			if config.Encrypted {
				return fmt.Errorf("database is already encrypted")
			}

			envPassword := os.Getenv("BALDE_PASSWORD")
			if password == "" && envPassword == "" {
				fmt.Print("Enter encryption password: ")
				bytePassword, err := term.ReadPassword(int(os.Stdin.Fd()))
				if err != nil {
					return fmt.Errorf("read password: %w", err)
				}
				password = string(bytePassword)
				fmt.Println()

				fmt.Print("Confirm password: ")
				bytePassword2, err := term.ReadPassword(int(os.Stdin.Fd()))
				if err != nil {
					return fmt.Errorf("read password: %w", err)
				}
				password2 := string(bytePassword2)
				fmt.Println()

				if password != password2 {
					return fmt.Errorf("passwords do not match")
				}
			} else if password == "" {
				password = envPassword
			}

			plainStore, err := store.NewSQLiteStore(dbPath)
			if err != nil {
				return fmt.Errorf("open plain store: %w", err)
			}
			defer plainStore.Close()

			encDbPath := dbPath + ".encrypted"
			encryptedConfig := store.Config{
				Frequency:          config.Frequency,
				CurrencySymbol:     config.CurrencySymbol,
				DecimalSeparator:   config.DecimalSeparator,
				ThousandsSeparator: config.ThousandsSeparator,
				Encrypted:          true,
			}

			encStore, err := store.OpenStore(encDbPath, password, "", encryptedConfig)
			if err != nil {
				return fmt.Errorf("create encrypted store: %w", err)
			}

			// Copy rows verbatim (same IDs, same balances, archived
			// buckets included). The previous Create*-based loop re-applied
			// transaction deltas onto remapped IDs — silently corrupting
			// balances — and failed outright on archived-bucket references
			// (#51).
			if err := store.CopyBudget(plainStore, encStore); err != nil {
				encStore.Discard()
				os.Remove(encDbPath)
				os.Remove(store.GetSessionPath(encDbPath))
				return fmt.Errorf("migrate data: %w", err)
			}

			if err := encStore.Close(); err != nil {
				os.Remove(encDbPath)
				return fmt.Errorf("close encrypted store: %w", err)
			}

			backupPath := dbPath + ".backup"
			backupNum := 1
			for {
				if _, err := os.Stat(backupPath); os.IsNotExist(err) {
					break
				}
				backupNum++
				backupPath = dbPath + ".backup." + fmt.Sprintf("%d", backupNum)
			}

			if err := os.Rename(dbPath, backupPath); err != nil {
				return fmt.Errorf("backup original: %w", err)
			}

			if err := os.Rename(encDbPath, dbPath); err != nil {
				os.Rename(backupPath, dbPath)
				return fmt.Errorf("replace with encrypted: %w", err)
			}

			encryptedConfig.CurrencySymbol = config.CurrencySymbol
			encryptedConfig.DecimalSeparator = config.DecimalSeparator
			encryptedConfig.ThousandsSeparator = config.ThousandsSeparator
			if err := store.WriteConfig(dbPath, encryptedConfig); err != nil {
				return fmt.Errorf("update config: %w", err)
			}

			// OpenStore wrote a session keyed to the pre-rename path; drop it
			// and issue one for the final database path instead.
			os.Remove(store.GetSessionPath(encDbPath))
			session := store.Session{Password: password, LastAccessed: time.Now()}
			if err := store.WriteSession(store.GetSessionPath(dbPath), session, 30*time.Minute); err != nil {
				return fmt.Errorf("write session: %w", err)
			}

			fmt.Printf("Database encrypted successfully.\n")
			fmt.Printf("Original backed up to: %s\n", backupPath)
			fmt.Printf("Session created for 30 minutes.\n")

			return nil
		},
	}

	cmd.Flags().StringVarP(&password, "password", "p", "", "Password for encryption")
	cmd.Flags().StringVarP(&dbPath, "db", "", "balde.db", "Path to budget database")

	return cmd
}

func newLockCmd() *cobra.Command {
	var dbPath string

	cmd := &cobra.Command{
		Use:   "lock",
		Short: "Lock an encrypted budget database by invalidating session",
		RunE: func(cmd *cobra.Command, args []string) error {
			if dbPath == "" {
				dbPath = "balde.db"
			}

			config, err := store.ReadConfig(dbPath)
			if err != nil {
				return fmt.Errorf("read config: %w", err)
			}

			if !config.Encrypted {
				return fmt.Errorf("database is not encrypted")
			}

			sessionPath := store.GetSessionPath(dbPath)
			if _, err := os.Stat(sessionPath); os.IsNotExist(err) {
				return fmt.Errorf("no active session")
			}

			if err := os.Remove(sessionPath); err != nil {
				return fmt.Errorf("remove session: %w", err)
			}

			fmt.Println("Database locked. Session invalidated.")
			return nil
		},
	}

	cmd.Flags().StringVarP(&dbPath, "db", "", "balde.db", "Path to budget database")

	return cmd
}
