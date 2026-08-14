package patcher

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

// ApplyPatches applies component.ConfigPatches using the provided BuildContext.
// Actions supported: append_unique, replace_or_add
func ApplyPatches(bc entity.BuildContext, comp entity.Component) error {
	for _, p := range comp.ConfigPatches {
		if p.OS != "" && string(bc.TargetOS) != p.OS {
			slog.Debug("skipping patch due to OS mismatch", "component", comp.ID, "patch_os", p.OS, "target", bc.TargetOS)
			continue
		}

		// render file path template
		tmpl, err := template.New("file").Parse(p.File)
		if err != nil {
			return fmt.Errorf("parse file template: %w", err)
		}
		var buf bytes.Buffer
		if err := tmpl.Execute(&buf, bc); err != nil {
			return fmt.Errorf("execute file template: %w", err)
		}
		filePath := filepath.Join(bc.TargetDir, filepath.FromSlash(buf.String()))

		switch p.Action {
		case "append_unique":
			if err := appendUnique(filePath, p.Value); err != nil {
				return err
			}
		case "replace_or_add":
			if err := replaceOrAdd(filePath, p.Key, p.Value); err != nil {
				return err
			}
		default:
			slog.Warn("unknown patch action", "action", p.Action)
		}
	}
	return nil
}

func appendUnique(filePath, value string) error {
	// ensure dir exists
	if err := os.MkdirAll(filepath.Dir(filePath), 0o755); err != nil {
		return fmt.Errorf("create dir for %s: %w", filePath, err)
	}

	existing := map[string]bool{}
	if f, err := os.Open(filePath); err == nil {
		defer f.Close()
		s := bufio.NewScanner(f)
		for s.Scan() {
			existing[s.Text()] = true
		}
	}

	lines := strings.Split(value, "\n")
	toAppend := []string{}
	for _, line := range lines {
		if line == "" {
			continue
		}
		if !existing[line] {
			toAppend = append(toAppend, line)
		}
	}
	if len(toAppend) == 0 {
		return nil
	}

	f, err := os.OpenFile(filePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("open file %s: %w", filePath, err)
	}
	defer f.Close()
	for _, line := range toAppend {
		if _, err := f.WriteString(line + "\n"); err != nil {
			return fmt.Errorf("write file %s: %w", filePath, err)
		}
	}
	return nil
}

// isKeySeparator reports whether the byte after a matched key is a valid
// separator, so "gamedll" does not clobber a "gamedll_linux" line.
func isKeySeparator(b byte) bool {
	return b == ' ' || b == '\t'
}

func replaceOrAdd(filePath, key, value string) error {
	// ensure dir exists
	if err := os.MkdirAll(filepath.Dir(filePath), 0o755); err != nil {
		return fmt.Errorf("create dir for %s: %w", filePath, err)
	}

	// read existing lines
	var lines []string
	found := false
	if f, err := os.OpenFile(filePath, os.O_RDONLY|os.O_CREATE, 0o644); err == nil {
		defer f.Close()
		reader := bufio.NewReader(f)
		for {
			line, err := reader.ReadString('\n')
			if err != nil && err != io.EOF {
				return fmt.Errorf("read file %s: %w", filePath, err)
			}
			lineStr := strings.TrimRight(line, "\n")
			if strings.HasPrefix(lineStr, key) && (len(lineStr) == len(key) || isKeySeparator(lineStr[len(key)])) {
				lines = append(lines, fmt.Sprintf("%s %s", key, value))
				found = true
			} else if lineStr != "" {
				lines = append(lines, lineStr)
			}
			if err == io.EOF {
				break
			}
		}
	} else {
		return fmt.Errorf("open file %s: %w", filePath, err)
	}

	if !found {
		lines = append(lines, fmt.Sprintf("%s %s", key, value))
	}

	// write back
	tmp := filePath + ".tmp"
	if err := os.WriteFile(tmp, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		return fmt.Errorf("write temp file %s: %w", tmp, err)
	}
	if err := os.Rename(tmp, filePath); err != nil {
		return fmt.Errorf("replace file %s: %w", filePath, err)
	}
	return nil
}
