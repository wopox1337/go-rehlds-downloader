package installer

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

func TestExecute_CreateDir(t *testing.T) {
	targetDir := t.TempDir()
	plan := entity.InstallPlan{{Kind: entity.OpCreateDir, Path: "{{ .GameDir }}/addons/amxmodx/configs"}}
	bc := entity.BuildContext{TargetDir: targetDir, TargetGame: "cstrike", GameDir: "cstrike"}

	if err := runPlan(t, plan, bc, ""); err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(targetDir, "cstrike", "addons", "amxmodx", "configs")); err != nil {
		t.Fatalf("expected directory to be created: %v", err)
	}
}

func TestExecute_CopyMoveDelete(t *testing.T) {
	targetDir := t.TempDir()
	srcDir := filepath.Join(targetDir, "src")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "a.txt"), []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}

	bc := entity.BuildContext{TargetDir: targetDir}

	// copy src/a.txt -> out/a.txt (keeps base name when To ends with "/")
	if err := runPlan(t, entity.InstallPlan{{Kind: entity.OpCopy, From: "src/a.txt", To: "out/"}}, bc, ""); err != nil {
		t.Fatalf("copy failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(targetDir, "out", "a.txt")); err != nil {
		t.Fatalf("expected copied file: %v", err)
	}

	// move out/a.txt -> out2/b.txt
	if err := runPlan(t, entity.InstallPlan{{Kind: entity.OpMove, From: "out/a.txt", To: "out2/b.txt"}}, bc, ""); err != nil {
		t.Fatalf("move failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(targetDir, "out", "a.txt")); !os.IsNotExist(err) {
		t.Errorf("source must be gone after move, stat err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(targetDir, "out2", "b.txt")); err != nil {
		t.Fatalf("expected moved file: %v", err)
	}

	// delete out2/b.txt
	if err := runPlan(t, entity.InstallPlan{{Kind: entity.OpDelete, Path: "out2"}}, bc, ""); err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(targetDir, "out2")); !os.IsNotExist(err) {
		t.Errorf("deleted path must be gone, stat err = %v", err)
	}
}

func TestExecute_PatchAppendUniqueIsIdempotent(t *testing.T) {
	targetDir := t.TempDir()
	cfg := filepath.Join(targetDir, "liblist.gam")
	if err := os.WriteFile(cfg, []byte("gamedll_linux addons/reapi/dlls/cs.so\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	plan := entity.InstallPlan{{Kind: entity.OpPatch, File: "liblist.gam", Action: entity.PatchAppendUnique, Value: "linux addons/regamedll/dlls/cs.so"}}
	bc := entity.BuildContext{TargetDir: targetDir}

	if err := runPlan(t, plan, bc, ""); err != nil {
		t.Fatalf("first patch failed: %v", err)
	}
	if err := runPlan(t, plan, bc, ""); err != nil {
		t.Fatalf("second patch failed: %v", err)
	}

	data, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(data), "linux addons/regamedll/dlls/cs.so"); n != 1 {
		t.Errorf("line must be appended exactly once, got %d occurrences", n)
	}
}

func TestExecute_PatchReplacesExistingConfigFile(t *testing.T) {
	targetDir := t.TempDir()
	cfg := filepath.Join(targetDir, "game_init.cfg")
	if err := os.WriteFile(cfg, []byte("bot_enable 0\nhostage_ai_enable 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	plan := entity.InstallPlan{{Kind: entity.OpPatch, File: "game_init.cfg", Action: entity.PatchReplaceOrAdd, Key: "bot_enable", Value: "1"}}
	bc := entity.BuildContext{TargetDir: targetDir}

	if err := runPlan(t, plan, bc, ""); err != nil {
		t.Fatalf("patch over existing file failed: %v", err)
	}

	data, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "bot_enable 1") {
		t.Errorf("existing key must be replaced, got:\n%s", data)
	}
	if !strings.Contains(string(data), "hostage_ai_enable 0") {
		t.Errorf("unrelated line must be preserved, got:\n%s", data)
	}
}

func TestExecute_PatchReplaceOrAddIsIdempotent(t *testing.T) {
	targetDir := t.TempDir()
	cfg := filepath.Join(targetDir, "game_init.cfg")
	if err := os.WriteFile(cfg, []byte("bot_enable 0\nhostage_ai_enable 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	plan := entity.InstallPlan{{Kind: entity.OpPatch, File: "game_init.cfg", Action: entity.PatchReplaceOrAdd, Key: "bot_enable", Value: "1"}}
	bc := entity.BuildContext{TargetDir: targetDir}

	if err := runPlan(t, plan, bc, ""); err != nil {
		t.Fatalf("first patch failed: %v", err)
	}
	if err := runPlan(t, plan, bc, ""); err != nil {
		t.Fatalf("second patch failed: %v", err)
	}

	data, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(data), "bot_enable"); n != 1 {
		t.Errorf("key must appear exactly once, got %d occurrences", n)
	}
	if !strings.Contains(string(data), "bot_enable 1") {
		t.Errorf("expected updated value, got:\n%s", data)
	}
	if !strings.Contains(string(data), "hostage_ai_enable 0") {
		t.Errorf("unrelated line must be preserved, got:\n%s", data)
	}
}

func TestExecute_PatchReplaceOrAddKeySeparator(t *testing.T) {
	targetDir := t.TempDir()
	cfg := filepath.Join(targetDir, "liblist.gam")
	if err := os.WriteFile(cfg, []byte("gamedll_linux addons/x/cs.so\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	plan := entity.InstallPlan{{Kind: entity.OpPatch, File: "liblist.gam", Action: entity.PatchReplaceOrAdd, Key: "gamedll", Value: "addons/y/cs.so"}}
	bc := entity.BuildContext{TargetDir: targetDir}

	if err := runPlan(t, plan, bc, ""); err != nil {
		t.Fatalf("patch failed: %v", err)
	}

	data, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "gamedll_linux addons/x/cs.so") {
		t.Errorf("gamedll must not clobber gamedll_linux, got:\n%s", data)
	}
	if !strings.Contains(string(data), "gamedll addons/y/cs.so") {
		t.Errorf("new key must be appended, got:\n%s", data)
	}
}

func TestExecute_ExtractSingleFileDestination(t *testing.T) {
	entries := map[string]string{
		"bin/linux32/rehlds.so": "binary",
	}
	zipPath := createTestZip(t, entries)
	defer os.Remove(zipPath)

	targetDir := t.TempDir()
	bc := entity.BuildContext{TargetDir: targetDir}

	// To without trailing slash is a single-file destination.
	plan := entity.InstallPlan{{Kind: entity.OpExtract, From: "bin/linux32/rehlds.so", To: "rehlds.so"}}
	if err := runPlan(t, plan, bc, zipPath); err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(targetDir, "rehlds.so"))
	if err != nil {
		t.Fatalf("expected single-file destination: %v", err)
	}
	if string(data) != "binary" {
		t.Errorf("content = %q, want binary", data)
	}
}

func TestExecute_UnsupportedArchive(t *testing.T) {
	targetDir := t.TempDir()
	archive := filepath.Join(t.TempDir(), "archive.rar")
	if err := os.WriteFile(archive, []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}

	bc := entity.BuildContext{TargetDir: targetDir}
	plan := entity.InstallPlan{{Kind: entity.OpExtract, From: "*", To: "out/"}}
	ictx := entity.InstallContext{Build: bc, ArchivePath: archive}
	if err := Execute(context.Background(), plan, ictx); err == nil {
		t.Fatal("expected unsupported archive error")
	}
}

func TestMakeExecutableRepairsLinuxLauncher(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no POSIX execute permission")
	}
	target := t.TempDir()
	path := filepath.Join(target, "hlds_linux")
	if err := os.WriteFile(path, []byte("launcher"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan := entity.InstallPlan{{Kind: entity.OpMakeExecutable, OS: entity.OSLinux, Path: "hlds_linux"}}
	ictx := entity.InstallContext{Build: entity.BuildContext{TargetDir: target, TargetOS: entity.OSLinux}}
	if err := Execute(context.Background(), plan, ictx); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("launcher permission not repaired: %v, %v", info, err)
	}
	plan[0].Path = "."
	if err := Execute(context.Background(), plan, ictx); err == nil {
		t.Fatal("allowed a directory to be chmodded")
	}
}
