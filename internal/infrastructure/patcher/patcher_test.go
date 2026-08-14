package patcher

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

func TestAppendUnique_Idempotent(t *testing.T) {
	tmp := t.TempDir()
	file := filepath.Join(tmp, "plugins.ini")

	// initial empty
	if err := appendUnique(file, "mod1"); err != nil {
		t.Fatalf("appendUnique failed: %v", err)
	}
	// append again - should not duplicate
	if err := appendUnique(file, "mod1"); err != nil {
		t.Fatalf("appendUnique second failed: %v", err)
	}

	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("read plugins.ini: %v", err)
	}
	lines := string(b)
	count := 0
	for _, l := range []string{"mod1"} {
		if strings.Count(lines, l) > 0 {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("expected one occurrence of mod1, got %d", count)
	}
}

func TestReplaceOrAdd_ReplacesAndAdds(t *testing.T) {
	tmp := t.TempDir()
	file := filepath.Join(tmp, "liblist.gam")
	// create file with one line
	if err := os.WriteFile(file, []byte("oldkey oldval\n"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	if err := replaceOrAdd(file, "oldkey", "newval"); err != nil {
		t.Fatalf("replaceOrAdd failed: %v", err)
	}
	if err := replaceOrAdd(file, "another", "value"); err != nil {
		t.Fatalf("replaceOrAdd add failed: %v", err)
	}
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("read file: %v", err)
	}
	content := string(b)
	if !strings.Contains(content, "oldkey newval") {
		t.Fatalf("expected replaced line, got: %s", content)
	}
	if !strings.Contains(content, "another value") {
		t.Fatalf("expected added line, got: %s", content)
	}
}

func TestReplaceOrAdd_DoesNotClobberLongerKey(t *testing.T) {
	tmp := t.TempDir()
	file := filepath.Join(tmp, "liblist.gam")

	// Simulate a linux pass writing gamedll_linux, then a win32 pass writing
	// gamedll. The shorter key must not overwrite the longer one.
	if err := replaceOrAdd(file, "gamedll_linux", "addons/metamod/metamod_i386.so"); err != nil {
		t.Fatalf("replaceOrAdd gamedll_linux failed: %v", err)
	}
	if err := replaceOrAdd(file, "gamedll", "addons/metamod/metamod.dll"); err != nil {
		t.Fatalf("replaceOrAdd gamedll failed: %v", err)
	}

	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("read file: %v", err)
	}
	content := string(b)
	if !strings.Contains(content, "gamedll_linux addons/metamod/metamod_i386.so") {
		t.Fatalf("expected gamedll_linux line preserved, got: %s", content)
	}
	if !strings.Contains(content, "gamedll addons/metamod/metamod.dll") {
		t.Fatalf("expected gamedll line, got: %s", content)
	}
}

func TestApplyPatches_UsesGameDirTemplate(t *testing.T) {
	tmp := t.TempDir()
	bc := entity.BuildContext{TargetDir: tmp, GameDir: "cstrike"}
	comp := entity.Component{
		ID: "p1",
		ConfigPatches: []entity.ConfigPatch{{File: "{{ .GameDir }}/liblist.gam", Action: "replace_or_add", Key: "sv_password", Value: "secret"}},
	}

	if err := ApplyPatches(bc, comp); err != nil {
		t.Fatalf("ApplyPatches failed: %v", err)
	}

	filePath := filepath.Join(tmp, "cstrike", "liblist.gam")
	b, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatalf("read patched file: %v", err)
	}
	if !strings.Contains(string(b), "sv_password secret") {
		t.Fatalf("expected patched content, got: %s", string(b))
	}
}
