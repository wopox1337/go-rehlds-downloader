package installer

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

// helper to create a zip file with given entries (name->content)
func createTestZip(t *testing.T, entries map[string]string) string {
	t.Helper()
	zipPath := filepath.Join(t.TempDir(), "test.zip")
	z, err := os.Create(zipPath)
	if err != nil {
		t.Fatalf("create zip file: %v", err)
	}
	w := zip.NewWriter(z)
	for name, content := range entries {
		fw, err := w.Create(name)
		if err != nil {
			w.Close()
			t.Fatalf("create zip entry: %v", err)
		}
		if _, err := io.Copy(fw, bytes.NewBufferString(content)); err != nil {
			w.Close()
			t.Fatalf("write zip content: %v", err)
		}
	}
	w.Close()
	z.Close()
	return zipPath
}

func runPlan(t *testing.T, plan entity.InstallPlan, bc entity.BuildContext, archivePath string) error {
	t.Helper()
	ictx := entity.InstallContext{Build: bc, ArchivePath: archivePath}
	return Execute(context.Background(), plan, ictx)
}

func TestExecute_ExtractsFiles(t *testing.T) {
	entries := map[string]string{
		"rehlds/rehlds_bin": "binarycontent",
		"readme.txt":        "hello",
	}
	zipPath := createTestZip(t, entries)
	defer os.Remove(zipPath)

	targetDir := t.TempDir()
	bc := entity.BuildContext{TargetDir: targetDir}

	plan := entity.InstallPlan{{Kind: entity.OpExtract, From: "rehlds/*", To: "bin/"}}
	if err := runPlan(t, plan, bc, zipPath); err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	want := filepath.Join(targetDir, "bin", "rehlds_bin")
	if _, err := os.Stat(want); err != nil {
		t.Fatalf("expected extracted file at %s: %v", want, err)
	}
}

func TestExecute_UsesGameDirTemplate(t *testing.T) {
	entries := map[string]string{
		"bin/linux32/cstrike/dlls/cs.so": "binarycontent",
	}
	zipPath := createTestZip(t, entries)
	defer os.Remove(zipPath)

	targetDir := t.TempDir()
	bc := entity.BuildContext{TargetDir: targetDir, TargetGame: "cstrike", GameDir: "cstrike"}

	plan := entity.InstallPlan{{Kind: entity.OpExtract, From: "bin/linux32/cstrike/dlls/cs.so", To: "{{ .GameDir }}/dlls/cs.so"}}
	if err := runPlan(t, plan, bc, zipPath); err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	want := filepath.Join(targetDir, "cstrike", "dlls", "cs.so")
	if _, err := os.Stat(want); err != nil {
		t.Fatalf("expected extracted file at %s: %v", want, err)
	}
}

func TestExecute_SkipsDirectoryEntries(t *testing.T) {
	entries := map[string]string{
		"addons/amxmodx/":                    "",
		"addons/amxmodx/configs/modules.ini": "module content",
	}
	zipPath := createTestZip(t, entries)
	defer os.Remove(zipPath)

	targetDir := t.TempDir()
	bc := entity.BuildContext{TargetDir: targetDir, TargetGame: "cstrike", GameDir: "cstrike"}

	plan := entity.InstallPlan{{Kind: entity.OpExtract, From: "addons/amxmodx/*", To: "{{ .GameDir }}/addons/amxmodx/"}}
	if err := runPlan(t, plan, bc, zipPath); err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	want := filepath.Join(targetDir, "cstrike", "addons", "amxmodx", "configs", "modules.ini")
	if _, err := os.Stat(want); err != nil {
		t.Fatalf("expected extracted file at %s: %v", want, err)
	}
}

func TestExecute_OSFilterSkipsOps(t *testing.T) {
	entries := map[string]string{
		"bin/linux32/x.so": "linux",
		"bin/win32/x.dll":  "windows",
	}
	zipPath := createTestZip(t, entries)
	defer os.Remove(zipPath)

	targetDir := t.TempDir()
	bc := entity.BuildContext{TargetDir: targetDir, TargetOS: entity.OSLinux}

	plan := entity.InstallPlan{
		{Kind: entity.OpExtract, OS: entity.OSLinux, From: "bin/linux32/*", To: "addons/x/"},
		{Kind: entity.OpExtract, OS: entity.OSWin32, From: "bin/win32/*", To: "addons/x/"},
	}
	if err := runPlan(t, plan, bc, zipPath); err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	if _, err := os.Stat(filepath.Join(targetDir, "addons", "x", "x.so")); err != nil {
		t.Errorf("expected linux file extracted: %v", err)
	}
	if _, err := os.Stat(filepath.Join(targetDir, "addons", "x", "x.dll")); !os.IsNotExist(err) {
		t.Errorf("windows file must be skipped by OS filter, stat err = %v", err)
	}
}
