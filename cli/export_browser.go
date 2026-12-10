package cli

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func desktopBrowser(ctx context.Context, url string) []string {
	setting, err := exec.CommandContext(ctx, "xdg-settings", "get", "default-web-browser").Output()
	if err != nil || len(strings.TrimSpace(string(setting))) == 0 {
		setting, err = exec.CommandContext(ctx, "xdg-mime", "query", "default", "x-scheme-handler/https").Output()
		if err != nil {
			return nil
		}
	}
	id := strings.TrimSpace(string(setting))
	if !strings.HasSuffix(id, ".desktop") || strings.ContainsAny(id, "/\\\x00\t\r\n ") {
		return nil
	}
	dirs := os.Getenv("XDG_DATA_DIRS")
	if dirs == "" {
		dirs = "/usr/local/share:/usr/share"
	}
	home, _ := os.UserHomeDir()
	dataHome := os.Getenv("XDG_DATA_HOME")
	if dataHome == "" {
		dataHome = filepath.Join(home, ".local", "share")
	}
	paths := append([]string{dataHome}, filepath.SplitList(dirs)...)
	paths = append(paths, filepath.Join(home, ".local", "share", "flatpak", "exports", "share"), "/var/lib/flatpak/exports/share")
	for _, path := range paths {
		if !filepath.IsAbs(path) {
			continue
		}
		content, err := os.ReadFile(filepath.Join(path, "applications", id))
		if err == nil {
			return desktopExec(string(content), url)
		}
	}
	return nil
}

func desktopExec(contents, url string) []string {
	inEntry := false
	for line := range strings.SplitSeq(contents, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			inEntry = line == "[Desktop Entry]"
		}
		if value, ok := strings.CutPrefix(line, "Exec="); inEntry && ok {
			words := desktopWords(value)
			if len(words) == 0 {
				return nil
			}
			command := words[:1]
			inserted := false
			for _, word := range words[1:] {
				switch word {
				case "%u", "%U", "%f", "%F":
					command = append(command, url)
					inserted = true
				case "%i", "%c", "%k", "%d", "%D", "%n", "%N", "%v", "%m":
					// The report does not need the desktop entry's metadata.
				default:
					unescaped := strings.ReplaceAll(word, "%%", "")
					if strings.Contains(unescaped, "%") {
						return nil
					}
					command = append(command, strings.ReplaceAll(word, "%%", "%"))
				}
			}
			if !inserted {
				command = append(command, url)
			}
			return command
		}
	}
	return nil
}

// desktopWords handles the double-quoted arguments used by desktop Exec
// entries. It never expands variables or invokes a shell.
func desktopWords(value string) []string {
	var words []string
	var word strings.Builder
	quoted, escape, started := false, false, false
	for _, ch := range value {
		switch {
		case escape:
			word.WriteRune(ch)
			escape = false
		case ch == '\\':
			escape, started = true, true
		case ch == '"':
			quoted, started = !quoted, true
		case !quoted && (ch == ' ' || ch == '\t'):
			if started {
				words = append(words, word.String())
				word.Reset()
				started = false
			}
		default:
			word.WriteRune(ch)
			started = true
		}
	}
	if quoted || escape {
		return nil
	}
	if started {
		words = append(words, word.String())
	}
	return words
}
