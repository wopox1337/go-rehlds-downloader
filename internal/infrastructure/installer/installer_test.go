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
	f, err := os.CreateTemp("", "test-*.zip")
	if err != nil {
		t.Fatalf("create temp zip: %v", err)
	}
	f.Close()
	zipPath := f.Name()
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

func TestApplyInstallMappings_ExtractsFiles(t *testing.T) {
	entries := map[string]string{
		"rehlds/rehlds_bin": "binarycontent",
		"readme.txt":        "hello",
	}
	zipPath := createTestZip(t, entries)
	defer os.Remove(zipPath)

	// create target dir
	targetDir := t.TempDir()

	comp := entity.Component{
		ID:              "c1",
		InstallMappings: []entity.InstallMapping{{From: "rehlds/*", To: "bin/", OS: ""}},
	}
	bc := entity.BuildContext{TargetDir: targetDir, TargetOS: entity.OS("")}

	if err := ApplyInstallMappings(context.Background(), bc, comp, zipPath); err != nil {
		t.Fatalf("ApplyInstallMappings failed: %v", err)
	}

	// check that file was extracted to targetDir/bin/rehlds_bin
	want := filepath.Join(targetDir, "bin", "rehlds_bin")
	if _, err := os.Stat(want); err != nil {
		t.Fatalf("expected extracted file at %s: %v", want, err)
	}
}

func TestApplyInstallMappings_UsesGameDirTemplate(t *testing.T) {
	entries := map[string]string{
		"bin/linux32/cstrike/dlls/cs.so": "binarycontent",
	}
	zipPath := createTestZip(t, entries)
	defer os.Remove(zipPath)

	targetDir := t.TempDir()

	comp := entity.Component{
		ID: "c2",
		InstallMappings: []entity.InstallMapping{{From: "bin/linux32/cstrike/dlls/cs.so", To: "{{ .GameDir }}/dlls/cs.so", OS: ""}},
	}
	bc := entity.BuildContext{TargetDir: targetDir, TargetGame: "cstrike", GameDir: "cstrike", TargetOS: entity.OS("")}

	if err := ApplyInstallMappings(context.Background(), bc, comp, zipPath); err != nil {
		t.Fatalf("ApplyInstallMappings failed: %v", err)
	}

	want := filepath.Join(targetDir, "cstrike", "dlls", "cs.so")
	if _, err := os.Stat(want); err != nil {
		t.Fatalf("expected extracted file at %s: %v", want, err)
	}
}

func TestApplyInstallMappings_SkipsDirectoryEntries(t *testing.T) {
	entries := map[string]string{
		"addons/amxmodx/":                         "",
		"addons/amxmodx/configs/modules.ini":      "module content",
	}
	zipPath := createTestZip(t, entries)
	defer os.Remove(zipPath)

	targetDir := t.TempDir()

	comp := entity.Component{
		ID: "c3",
		InstallMappings: []entity.InstallMapping{{From: "addons/amxmodx/*", To: "{{ .GameDir }}/addons/amxmodx/", OS: ""}},
	}
	bc := entity.BuildContext{TargetDir: targetDir, TargetGame: "cstrike", GameDir: "cstrike", TargetOS: entity.OS("")}

	if err := ApplyInstallMappings(context.Background(), bc, comp, zipPath); err != nil {
		t.Fatalf("ApplyInstallMappings failed: %v", err)
	}

	want := filepath.Join(targetDir, "cstrike", "addons", "amxmodx", "configs", "modules.ini")
	if _, err := os.Stat(want); err != nil {
		t.Fatalf("expected extracted file at %s: %v", want, err)
	}
}
