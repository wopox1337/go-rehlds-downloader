package installer

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

func TestTargetNameRules(t *testing.T) {
	for _, tc := range []struct {
		name      string
		allowRoot bool
		want      bool
	}{
		{name: "cstrike/addons/file", want: true},
		{name: ".", allowRoot: true, want: true},
		{name: "."},
		{name: "", allowRoot: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := targetName(tc.name, tc.allowRoot)
			if (err == nil) != tc.want {
				t.Fatalf("targetName(%q, %t) error = %v", tc.name, tc.allowRoot, err)
			}
		})
	}
}

func TestExistingInstallTargetMustBeDirectory(t *testing.T) {
	target := filepath.Join(t.TempDir(), "dist")
	if err := os.WriteFile(target, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan := entity.InstallPlan{{Kind: entity.OpCreateDir, Path: "cstrike"}}
	err := runPlan(t, plan, entity.BuildContext{TargetDir: target}, "")
	if err == nil || !strings.Contains(err.Error(), "must be a directory") {
		t.Fatalf("expected a directory error: %v", err)
	}
	if data, err := os.ReadFile(target); err != nil || string(data) != "keep" {
		t.Fatalf("existing file changed: %q, %v", data, err)
	}
}

func TestReplaceFileKeepsPreviousContentOnWriteFailure(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := root.WriteFile("plugins.ini", []byte("previous"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := replaceFile(context.Background(), root, "plugins.ini", 0o644, io.MultiReader(strings.NewReader("partial"), brokenReader{})); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("expected controlled reader failure, got %v", err)
	}
	got, err := root.ReadFile("plugins.ini")
	if err != nil || string(got) != "previous" {
		t.Fatalf("read previous config = %q, %v", got, err)
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 {
		t.Fatalf("unexpected staged files: %v, %v", files, err)
	}
}

type brokenReader struct{}

func (brokenReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestAppendUniqueAddsMissingNewlineAndIgnoresDuplicateInput(t *testing.T) {
	root := t.TempDir()
	name := filepath.Join(root, "plugins.ini")
	if err := os.WriteFile(name, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	op := entity.InstallOp{Kind: entity.OpPatch, File: "plugins.ini", Action: entity.PatchAppendUnique, Value: "plugin.amxx\nplugin.amxx"}
	if err := runPlan(t, entity.InstallPlan{op}, entity.BuildContext{TargetDir: root}, ""); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(name)
	if err != nil || string(got) != "original\nplugin.amxx\n" {
		t.Fatalf("content = %q, %v", got, err)
	}
}
