package filesystem

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

func TestVerifiedAMXXCacheRequiresAllExactArchives(t *testing.T) {
	ctx := context.Background()
	for _, platform := range []entity.OS{entity.OSLinux, entity.OSWin32, ""} {
		t.Run(string(platform), func(t *testing.T) {
			root := t.TempDir()
			c := &AMXXCache{dir: filepath.Join(root, "cache")}
			var sources []entity.ComponentSource
			var arts []entity.Artifact
			var paths []string
			for osName, ext := range map[entity.OS]string{entity.OSLinux: "linux.tar.gz", entity.OSWin32: "windows.zip"} {
				if platform != "" && osName != platform {
					continue
				}
				for _, variant := range []string{"base", "cstrike"} {
					src := entity.ComponentSource{OS: osName, Variant: variant, Kind: "github", BuildSeries: "1.10.0", URL: "https://github.com/alliedmodders/amxmodx"}
					name := "amxmodx-1.10.0-git5491-" + variant + "-" + ext
					body := []byte(name)
					a := entity.Artifact{Source: src, OS: osName, Name: name, Version: "1.10.0.5491", URL: src.URL + "/releases/download/1.10.0.5491/" + name, Size: int64(len(body)), Digest: fmt.Sprintf("sha256:%x", sha256.Sum256(body))}
					path := filepath.Join(root, name)
					if err := os.WriteFile(path, body, 0o600); err != nil {
						t.Fatal(err)
					}
					arts, paths, sources = append(arts, a), append(paths, path), append(sources, src)
				}
			}
			if _, err := c.Latest(ctx, sources); err == nil {
				t.Fatal("empty cache accepted")
			}
			if err := c.Remember(ctx, arts, paths); err != nil {
				t.Fatal(err)
			}
			bundle, err := c.Latest(ctx, sources)
			if err != nil || len(bundle) != len(arts) || bundle[0].Version != "1.10.0.5491" {
				t.Fatalf("bundle %v; %v", bundle, err)
			}
			actual, cleanup, err := c.Restore(ctx, bundle, "")
			if err != nil {
				t.Fatal(err)
			}
			for i, path := range actual {
				if b, e := os.ReadFile(path); e != nil || string(b) != arts[i].Name {
					t.Fatalf("unexpected staged archive %q %v", b, e)
				}
			}
			cleanup()
			slot, _ := cacheSourceKey(sources)
			path := filepath.Join(c.dir, slot, arts[len(arts)-1].Name)
			old := time.Now().Add(-8 * 24 * time.Hour)
			if err := os.Chtimes(path, old, old); err != nil {
				t.Fatal(err)
			}
			if staged, _, err := c.Restore(ctx, bundle, ""); err == nil || len(staged) != 0 || !strings.Contains(err.Error(), "expired") {
				t.Fatalf("expired cached asset accepted: %v %v", staged, err)
			}
			if err := os.WriteFile(path, []byte(strings.Repeat("x", int(arts[len(arts)-1].Size))), 0o600); err != nil {
				t.Fatal(err)
			}
			if staged, _, err := c.Restore(ctx, bundle, ""); err == nil || len(staged) != 0 || !strings.Contains(err.Error(), "SHA-256") {
				t.Fatalf("tampered cached asset accepted: %v %v", staged, err)
			}
			if got, err := c.Latest(ctx, sources); err == nil || len(got) != 0 {
				t.Fatalf("damaged archive passed plan preflight: %v %v", got, err)
			}
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if staged, _, err := c.Restore(ctx, bundle, ""); err == nil || len(staged) != 0 {
				t.Fatalf("partial cache accepted: %v %v", staged, err)
			}
		})
	}
}
