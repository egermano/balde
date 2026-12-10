package cli

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/egermano/balde/app"
	"github.com/egermano/balde/plugin"
	"github.com/egermano/balde/store"
	"github.com/spf13/cobra"
)

type reportSource struct {
	name, title string
	load        func(*app.App, reportMoney) ([]plugin.ReportTable, error)
}

var reportSources = []reportSource{
	{"status", "Budget status", statusReport},
	{"rain", "Unallocated money (rain)", rainReport},
	{"view accounts", "Accounts", accountsReport},
	{"view buckets", "Buckets", bucketsReport},
	{"view transactions", "Transactions", transactionsReport},
}

func newReportExportCmd(entry plugin.LockEntry, capability plugin.Capability) *cobra.Command {
	var save bool
	var format string
	var sources strings.Builder
	for _, source := range reportSources {
		fmt.Fprintf(&sources, "\n  %-18s %s", source.name, source.title)
	}
	name := capability.Name
	cmd := &cobra.Command{
		Use:   name + " <source>",
		Short: "Preview or save a budget report",
		RunE: func(cmd *cobra.Command, args []string) error {
			source, err := selectReport(args, save, format)
			if err != nil {
				return err
			}
			if err := requireExperimental(cmd); err != nil {
				return err
			}
			dbPath, err := budgetDBPath(cmd)
			if err != nil {
				return err
			}
			dir, err := projectDir(cmd)
			if err != nil {
				return err
			}
			tables, err := loadReport(cmd, dbPath, source)
			if err != nil {
				return err
			}
			runner := plugin.Runner{
				Entry: entry, SrcDir: plugin.SourceDir(dir, entry.Name),
				// Renderer diagnostics are not user output: they could include
				// report contents. Surface the protocol error instead.
				Stderr: io.Discard,
			}
			data, err := runner.RenderReport(name, format, plugin.Report{
				Title: source.title, Source: source.name, Tables: tables,
			})
			if err != nil {
				return err
			}
			if !save {
				return previewReport(cmd.Context(), data)
			}
			path, err := saveReport(filepath.Dir(dbPath), source.name, format, data)
			if err != nil {
				return fmt.Errorf("save report: %w", err)
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), path)
			return err
		},
		Long: `Preview a standalone HTML report in the default browser using a Base64 data URL.
No report file is written unless you pass --save. Saving writes under reports/
beside the active database (use --dir to select a budget) and prints the path.

Available sources (no source-specific options):` + sources.String() + `

Enable experimental plugins with --experimental or BALDE_EXPERIMENTAL=1.
If a preview is too large or your browser blocks data URLs, retry with --save.
Base64 is not encryption. Saved reports contain readable financial data even
when the database is encrypted.`,
		Example: fmt.Sprintf("  balde %[1]s status\n  balde %[1]s view accounts --save\n  balde %[1]s view transactions --save --format pdf", name),
	}
	cmd.Flags().BoolVar(&save, "save", false, "save a report file instead of opening a preview")
	cmd.Flags().StringVar(&format, "format", "html", "report format: html or pdf (pdf requires --save)")
	return cmd
}

func selectReport(args []string, save bool, format string) (reportSource, error) {
	if format != "html" && format != "pdf" {
		return reportSource{}, fmt.Errorf("unsupported report format %q; use --format html or --format pdf", format)
	}
	if format == "pdf" && !save {
		return reportSource{}, fmt.Errorf("PDF requires --save --format pdf")
	}
	for _, source := range reportSources {
		if strings.Join(args, " ") == source.name {
			return source, nil
		}
	}
	return reportSource{}, fmt.Errorf("choose a report source from --help")
}

func loadReport(cmd *cobra.Command, path string, source reportSource) ([]plugin.ReportTable, error) {
	config, err := store.ReadConfig(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	s, err := openConfiguredBudgetDB(cmd, path, config)
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}
	defer s.Close()
	tables, err := source.load(app.New("default", s), reportMoney(config))
	if err != nil {
		return nil, fmt.Errorf("read %s report: %w", source.name, err)
	}
	return tables, nil
}
