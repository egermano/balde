package cli

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

const htmlDataPrefix = "data:text/html;charset=utf-8;base64,"

func previewReport(ctx context.Context, data []byte) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	const cannotPreview = "Could not open the report in your browser. No report was saved. Run again with --save to save it as HTML."
	urlLength := len(htmlDataPrefix) + base64.StdEncoding.EncodedLen(len(data))
	limit := 120 * 1024 // Leave room for platform and launcher argument overhead.
	if runtime.GOOS == "windows" {
		limit = 30 * 1024
	}
	if urlLength > limit {
		return fmt.Errorf("report is too large for browser preview. %s", cannotPreview)
	}
	url := htmlDataPrefix + base64.StdEncoding.EncodeToString(data)
	name, args := browserCommand(ctx, url)
	cmd := exec.Command(name, args...)
	for _, pair := range os.Environ() {
		key, _, _ := strings.Cut(pair, "=")
		if !strings.EqualFold(key, "BALDE_PASSWORD") {
			cmd.Env = append(cmd.Env, pair)
		}
	}
	if err := launchBrowser(ctx, cmd); err != nil {
		// Do not include command arguments or launcher diagnostics in errors.
		if errors.Is(err, syscall.E2BIG) {
			return fmt.Errorf("report is too large for browser preview. %s", cannotPreview)
		}
		return errors.New(cannotPreview)
	}
	return nil
}

func launchBrowser(ctx context.Context, cmd *exec.Cmd) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	// A new browser instance may stay open. Wait only for immediate
	// launch errors, not for the browser to exit.
	timer := time.NewTimer(400 * time.Millisecond)
	defer timer.Stop()
	select {
	case err := <-done:
		return err
	case <-timer.C:
		return nil
	}
}

func browserCommand(ctx context.Context, url string) (string, []string) {
	switch runtime.GOOS {
	case "darwin":
		return "open", []string{url}
	case "windows":
		return "rundll32.exe", []string{"url.dll,FileProtocolHandler", url}
	default:
		// GIO-based launchers can turn data: into data:/// (an invalid
		// report URL). Send the original URI directly to the browser.
		if browser := desktopBrowser(ctx, url); len(browser) > 0 {
			return browser[0], browser[1:]
		}
		return "xdg-open", []string{url}
	}
}

func saveReport(dir, source, format string, data []byte) (string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	budget, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer budget.Close()
	if err := budget.Mkdir("reports", 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return "", err
	}
	info, err := budget.Lstat("reports")
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("reports must be a directory, not a link or file")
	}
	reports, err := budget.OpenRoot("reports")
	if err != nil {
		return "", err
	}
	defer reports.Close()

	temp := ".report-" + rand.Text() + ".tmp"
	file, err := reports.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	defer reports.Remove(temp)
	if _, err := file.Write(data); err != nil {
		file.Close()
		return "", err
	}
	if err := file.Close(); err != nil {
		return "", err
	}
	base := strings.ReplaceAll(source, " ", "-") + "-" + time.Now().Format("2006-01-02")
	for i := 1; ; i++ {
		name := base + "." + format
		if i > 1 {
			name = fmt.Sprintf("%s-%d.%s", base, i, format)
		}
		// Publish a complete file atomically, without replacing an existing file.
		if err := reports.Link(temp, name); errors.Is(err, fs.ErrExist) {
			continue
		} else if err != nil {
			return "", err
		}
		return filepath.Join(dir, "reports", name), nil
	}
}
