package cli

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/wopox1337/golang-rehlds-downloader/internal/app"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

func TestParseTargetOS(t *testing.T) {
	cases := []struct {
		raw     string
		want    entity.OS
		wantErr bool
	}{
		{"", "", false},
		{"   ", "", false},
		{"linux", entity.OSLinux, false},
		{"LINUX", entity.OSLinux, false},
		{"win32", entity.OSWin32, false},
		{"win32", entity.OSWin32, false},
		{"windows", entity.OSWin32, false},
		{"darwin", "", true},
		{"all", "", true},
	}
	for _, tc := range cases {
		got, err := parseTargetOS(tc.raw)
		if (err != nil) != tc.wantErr {
			t.Errorf("parseTargetOS(%q) error = %v, wantErr %v", tc.raw, err, tc.wantErr)
			continue
		}
		if err == nil && got != tc.want {
			t.Errorf("parseTargetOS(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestNewRootCommandFlags(t *testing.T) {
	cmd := NewRootCommand(func(*cobra.Command, []string) int { return 0 })
	if err := cmd.Flags().Parse([]string{
		"--all",
		"--component", "rehlds,reapi",
		"--os", "linux",
		"--output", "/tmp/out",
		"--preserve-archives",
		"--export-components",
		"--refresh",
		"--cache-ttl", "30m",
		"--rate-limit", "500k",
		"--log-level", "debug",
	}); err != nil {
		t.Fatalf("parse flags: %v", err)
	}

	wantBool := map[string]bool{"all": true, "preserve-archives": true, "export-components": true, "refresh": true}
	for name, want := range wantBool {
		got, err := cmd.Flags().GetBool(name)
		if err != nil {
			t.Fatalf("GetBool(%q): %v", name, err)
		}
		if got != want {
			t.Errorf("flag %s = %v, want %v", name, got, want)
		}
	}

	wantString := map[string]string{
		"component":  "rehlds,reapi",
		"os":         "linux",
		"output":     "/tmp/out",
		"rate-limit": "500k",
		"log-level":  "debug",
	}
	for name, want := range wantString {
		got, err := cmd.Flags().GetString(name)
		if err != nil {
			t.Fatalf("GetString(%q): %v", name, err)
		}
		if got != want {
			t.Errorf("flag %s = %q, want %q", name, got, want)
		}
	}

	ttl, err := cmd.Flags().GetDuration("cache-ttl")
	if err != nil {
		t.Fatalf("GetDuration: %v", err)
	}
	if ttl.String() != "30m0s" {
		t.Errorf("cache-ttl = %s, want 30m0s", ttl)
	}
}

func TestHelpDoesNotRun(t *testing.T) {
	called := false
	cmd := NewRootCommand(func(*cobra.Command, []string) int {
		called = true
		return 0
	})
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{"--help"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("--help should not error, got %v", err)
	}
	if called {
		t.Fatal("runner must not run for --help")
	}
	if !strings.Contains(buf.String(), "Usage:") {
		t.Errorf("help output missing Usage section:\n%s", buf.String())
	}
	if !strings.Contains(buf.String(), "--component") {
		t.Errorf("help output missing --component flag:\n%s", buf.String())
	}
}

func TestVersionCommand(t *testing.T) {
	cmd := NewRootCommand(func(*cobra.Command, []string) int {
		t.Fatal("runner must not run for the version command")
		return 0
	})
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{"version"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("version command should not error, got %v", err)
	}
	if !strings.Contains(buf.String(), "version") {
		t.Errorf("version output missing 'version': %q", buf.String())
	}
}

func TestHelpQuestionFlag(t *testing.T) {
	cmd := NewRootCommand(func(*cobra.Command, []string) int {
		t.Fatal("runner must not run for -?")
		return 0
	})
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{"-?"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("-? should not error, got %v", err)
	}
	if !strings.Contains(buf.String(), "Usage:") {
		t.Errorf("-? output missing Usage section:\n%s", buf.String())
	}
	if !strings.Contains(buf.String(), "-?, --help") {
		t.Errorf("-? help output missing the -?, --help flag line:\n%s", buf.String())
	}
	if strings.Contains(buf.String(), "-h, --help") {
		t.Errorf("-? help output must not contain the old -h shorthand:\n%s", buf.String())
	}
}

func TestVersionFlag(t *testing.T) {
	cmd := NewRootCommand(func(*cobra.Command, []string) int {
		t.Fatal("runner must not run for --version")
		return 0
	})
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{"--version"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("--version should not error, got %v", err)
	}
	if !strings.Contains(buf.String(), Version) {
		t.Errorf("--version output missing %q: %q", Version, buf.String())
	}
}

func TestUnknownFlagReportsUsageError(t *testing.T) {
	cmd := NewRootCommand(func(*cobra.Command, []string) int {
		t.Fatal("runner must not run for an unknown flag")
		return 0
	})
	var errBuf bytes.Buffer
	cmd.SetErr(&errBuf)
	cmd.SetArgs([]string{"--bogus"})

	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected an error for an unknown flag")
	}
	if !strings.Contains(errBuf.String(), "unknown flag") {
		t.Errorf("stderr missing unknown flag message: %q", errBuf.String())
	}
	if !strings.Contains(errBuf.String(), "--help") {
		t.Errorf("stderr missing usage hint: %q", errBuf.String())
	}
}

func TestPositionalArgsRejected(t *testing.T) {
	cmd := NewRootCommand(func(*cobra.Command, []string) int {
		t.Fatal("runner must not run with positional args")
		return 0
	})
	var errBuf bytes.Buffer
	cmd.SetErr(&errBuf)
	cmd.SetArgs([]string{"all"})

	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected an error for positional args")
	}
	if !strings.Contains(errBuf.String(), "unknown command") {
		t.Errorf("stderr missing unknown command message: %q", errBuf.String())
	}
}

func TestRunExitCodePropagates(t *testing.T) {
	cmd := NewRootCommand(func(*cobra.Command, []string) int { return 7 })
	cmd.SetArgs([]string{"--all"})

	err := cmd.Execute()
	var exitErr *ExitError
	if !errors.As(err, &exitErr) {
		t.Fatalf("expected ExitError, got %v", err)
	}
	if exitErr.Code != 7 {
		t.Errorf("exit code = %d, want 7", exitErr.Code)
	}
}

func TestRunList(t *testing.T) {
	application, err := app.New(app.Options{})
	if err != nil {
		t.Fatalf("app.New: %v", err)
	}

	var code int
	cmd := NewRootCommand(func(c *cobra.Command, _ []string) int {
		code = Run(context.Background(), application, c)
		return code
	})
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{"--list"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if code != 0 {
		t.Errorf("--list exit code = %d, want 0", code)
	}
	for _, want := range []string{"rehlds", "regamedll", "reapi", "amxmodx"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("--list output missing %q:\n%s", want, buf.String())
		}
	}
}

func TestRunRequiresAllOrComponent(t *testing.T) {
	application, err := app.New(app.Options{})
	if err != nil {
		t.Fatalf("app.New: %v", err)
	}

	var code int
	cmd := NewRootCommand(func(c *cobra.Command, _ []string) int {
		code = Run(context.Background(), application, c)
		return code
	})
	var errBuf bytes.Buffer
	cmd.SetErr(&errBuf)
	cmd.SetArgs([]string{"--os", "linux"})

	err = cmd.Execute()
	var exitErr *ExitError
	if !errors.As(err, &exitErr) {
		t.Fatalf("expected ExitError, got %v", err)
	}
	if exitErr.Code != 1 {
		t.Errorf("exit code = %d, want 1", exitErr.Code)
	}
	if !strings.Contains(errBuf.String(), "--all or --component") {
		t.Errorf("stderr missing usage hint: %q", errBuf.String())
	}
}
