package cli

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/egermano/balde/plugin"
)

func TestExportHelpWithoutDatabase(t *testing.T) {
	cmd := newInstalledPluginCmd(plugin.LockEntry{}, plugin.Capability{
		Type: plugin.CapCommand, Name: "export", ReportExport: true,
	})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"--help"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"status", "rain", "view accounts", "view buckets", "view transactions", "--save", "--format", "Base64", "BALDE_EXPERIMENTAL", "reports/"} {
		if !strings.Contains(out.String(), text) {
			t.Errorf("help missing %q:\n%s", text, &out)
		}
	}
}

func TestLinuxPreviewPassesDataURLUnchangedToDefaultBrowser(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux desktop entry resolution")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("XDG_DATA_HOME", dir)
	t.Setenv("XDG_DATA_DIRS", dir)
	t.Setenv("BALDE_BROWSER_ARGS", filepath.Join(dir, "args"))
	if err := os.Mkdir(filepath.Join(dir, "applications"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"xdg-settings":                 "#!/bin/sh\nprintf '%s\\n' browser.desktop\n",
		"browser bin":                  "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$BALDE_BROWSER_ARGS\"\n",
		"applications/browser.desktop": fmt.Sprintf("[Desktop Entry]\nExec=%q --new-window %%u\n[Desktop Action Other]\nExec=ignored\n", filepath.Join(dir, "browser bin")),
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	data := []byte("<!doctype html><h1>Budget</h1>")
	if err := previewReport(t.Context(), data); err != nil {
		t.Fatal(err)
	}
	args, err := os.ReadFile(filepath.Join(dir, "args"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "--new-window\n" + htmlDataPrefix + base64.StdEncoding.EncodeToString(data) + "\n"; string(args) != want {
		t.Fatal("the configured browser did not receive the original data URL as a single argument")
	}
}

func TestInstalledExport(t *testing.T) {
	if testing.Short() || runtime.GOOS != "linux" {
		t.Skip("builds the real plugin and uses a Linux browser-launch fixture")
	}
	t.Setenv("BALDE_EXPERIMENTAL", "1")
	budget := filepath.Join(t.TempDir(), "budget")
	run := func(cmdArgs ...string) (string, error) {
		var out bytes.Buffer
		cmd := NewRootCmd()
		if cmdArgs[0] == "export" {
			registerInstalledPluginCommandsFrom(cmd, budget)
		}
		if cmdArgs[0] == "transaction" && cmdArgs[1] == "add" {
			cmd.SetArgs(append(cmdArgs, "--dir", budget))
		} else {
			cmd.SetArgs(append([]string{"--dir", budget}, cmdArgs...))
		}
		cmd.SetOut(&out)
		cmd.SetErr(&out)
		err := cmd.Execute()
		return out.String(), err
	}
	if out, err := run("init", "--no-encryption"); err != nil {
		t.Fatalf("init: %v\n%s", err, out)
	}
	repo := makeExportSource(t)
	if out, err := run("plugin", "install", repo, "--path", "plugins/export"); err != nil {
		t.Fatalf("install: %v\n%s", err, out)
	}
	launchers := t.TempDir()
	captured := filepath.Join(launchers, "captured")
	t.Setenv("PATH", launchers)
	t.Setenv("BALDE_TEST_CAPTURE", captured)
	launcher := filepath.Join(launchers, "xdg-open")
	if err := os.WriteFile(launcher, []byte("#!/bin/sh\nprintf '%s' \"$1\" > \"$BALDE_TEST_CAPTURE\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	reports := filepath.Join(budget, "reports")
	preview := func(want string, args ...string) []byte {
		t.Helper()
		out, err := run(append([]string{"export"}, args...)...)
		if err != nil || strings.Contains(out, "base64,") {
			t.Fatalf("preview: %v\n%s", err, out)
		}
		url, err := os.ReadFile(captured)
		if err != nil {
			t.Fatal(err)
		}
		raw, ok := strings.CutPrefix(string(url), "data:text/html;charset=utf-8;base64,")
		html, err := base64.StdEncoding.DecodeString(raw)
		if !ok || err != nil || !bytes.Contains(html, []byte(want)) {
			t.Fatalf("browser did not receive HTML with %q", want)
		}
		return html
	}
	preview("No rows to display.", "view", "transactions")
	if err := os.WriteFile(filepath.Join(budget, "balde.json"), []byte(`{"currency_symbol":"€","decimal_separator":",","thousands_separator":".","frequency":"monthly"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := run("account", "add", "Poupança <script>", "checking", "0"); err != nil {
		t.Fatalf("account: %v\n%s", err, out)
	}
	if out, err := run("transaction", "add", "-123456", "Transação inicial", "1", ""); err != nil {
		t.Fatalf("transaction: %v\n%s", err, out)
	}
	html := preview("Budget status", "status")
	preview("Poupança &lt;script&gt;", "view", "accounts")
	preview("Fill", "view", "buckets")
	preview("Transação inicial", "view", "transactions")
	rain := preview("1.234,56", "rain")
	if !bytes.Contains(rain, []byte(`class="number negative"`)) || bytes.Contains(rain, []byte("Poupança")) {
		t.Fatal("rain should be negative and contain only the selected data")
	}
	if err := os.WriteFile(launcher, []byte("#!/bin/sh\nexit 1\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if out, err := run("export", "status"); err == nil || !strings.Contains(out, "No report was saved") || strings.Contains(out, "base64,") {
		t.Fatalf("expected actionable browser failure: %v\n%s", err, out)
	}
	if _, err := run("export", "status", "--format", "pdf"); err == nil || !strings.Contains(err.Error(), "--save") {
		t.Fatalf("expected PDF usage error, got %v", err)
	}
	if _, err := os.Stat(reports); !os.IsNotExist(err) {
		t.Fatalf("preview created reports directory: %v", err)
	}
	for range 2 {
		if out, err := run("export", "status", "--save"); err != nil || !strings.Contains(out, reports) {
			t.Fatalf("save: %v\n%s", err, out)
		}
	}
	files, err := os.ReadDir(reports)
	if err != nil || len(files) != 2 {
		t.Fatalf("expected two distinct saved files: %v (%v)", files, err)
	}
	for _, file := range files {
		saved, err := os.ReadFile(filepath.Join(reports, file.Name()))
		if err != nil || !bytes.Equal(saved, html) || filepath.Ext(file.Name()) != ".html" {
			t.Fatalf("wrong saved document: %s (%v)", file.Name(), err)
		}
	}
	out, err := run("export", "view", "transactions", "--save", "--format", "pdf")
	if err != nil {
		t.Fatalf("save PDF: %v\n%s", err, out)
	}
	pdfs, err := filepath.Glob(filepath.Join(reports, "*.pdf"))
	if err != nil || len(pdfs) != 1 || !strings.Contains(out, pdfs[0]) {
		t.Fatalf("expected saved PDF path: %v (%v)\n%s", pdfs, err, out)
	}
	pdf, err := os.ReadFile(pdfs[0])
	if err != nil || !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		t.Fatalf("unreadable PDF: %v", err)
	}
	files, err = os.ReadDir(reports)
	if err != nil || len(files) != 3 {
		t.Fatalf("PDF save should leave just one new artifact: %v (%v)", files, err)
	}

	csv := filepath.Join(t.TempDir(), "transactions.csv")
	var batch strings.Builder
	batch.WriteString("Date,Description,Amount\n")
	for i := range 10 {
		fmt.Fprintf(&batch, "2026-03-12,Large row %02d %s,\"-12,34\"\n", i, strings.Repeat("a", 27000))
	}
	if err := os.WriteFile(csv, []byte(batch.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := run("transaction", "import", csv, "--format", "csv", "--account", "1"); err != nil {
		t.Fatalf("transaction import: %v\n%s", err, out)
	}
	if out, err := run("export", "view", "transactions"); err == nil || !strings.Contains(out, "too large") {
		t.Fatalf("expected oversized browser preview error: %v\n%s", err, out)
	}
	files, err = os.ReadDir(reports)
	if err != nil || len(files) != 3 {
		t.Fatalf("oversized preview saved a report: %v (%v)", files, err)
	}
	if out, err := run("export", "view", "transactions", "--save"); err != nil {
		t.Fatalf("save large report: %v\n%s", err, out)
	}
	savedHTML, err := filepath.Glob(filepath.Join(reports, "view-transactions-*.html"))
	if err != nil || len(savedHTML) != 1 {
		t.Fatalf("expected one large HTML file: %v (%v)", savedHTML, err)
	}
	large, err := os.ReadFile(savedHTML[0])
	if err != nil || !bytes.Contains(large, []byte("Large row 09")) || !bytes.HasSuffix(large, []byte("</html>\n")) {
		t.Fatalf("large report was not completely transferred: %v", err)
	}
}

func makeExportSource(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	path := filepath.Join(repo, "plugins", "export")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(path, os.DirFS("../plugins/export")); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"init", "--quiet"},
		{"add", "plugins/export"},
		{"-c", "user.email=test@example.com", "-c", "user.name=Balde Test", "-c", "commit.gpgsign=false", "commit", "--quiet", "--no-verify", "-m", "test fixture"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git fixture: %v\n%s", err, out)
		}
	}
	return repo
}
