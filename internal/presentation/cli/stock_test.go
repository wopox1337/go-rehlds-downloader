package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/command/stock"
)

func TestStockCommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	c := NewRootCommand(func(*cobra.Command, []string) int { t.Fatal("ran the component installer"); return 1 }, WithStockInstaller(func(_ *cobra.Command, request stock.Command) (stock.Result, error) {
		if request.Game != "dod" || request.Platform != "windows" || request.Branch != "steam_legacy" || request.Output != "test-server" {
			t.Fatalf("bad request: %#v", request)
		}
		request.Progress("stock", 1024, 1024, "")
		return stock.Result{Asset: entity.Asset{Name: "build.tar.xz"}, Directory: "test-server/dist"}, nil
	}))
	c.SetArgs([]string{"stock", "--game", "dod", "--os", "windows", "--branch", "steam_legacy", "--output", "test-server"})
	c.SetOut(&stdout)
	c.SetErr(&stderr)
	if err := c.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), "Installed build.tar.xz in test-server/dist") || !strings.Contains(stderr.String(), "Downloading verified stock build") {
		t.Fatalf("stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
}
