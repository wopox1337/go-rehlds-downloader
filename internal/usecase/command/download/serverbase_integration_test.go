package download

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/ulikunitz/xz"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/filesystem"
	"github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/installer"
)

func TestHandlePlanWithDownloadedXZLayers(t *testing.T) {
	files := []struct{ id, path, body string }{
		{"runtime", "steamclient.so", "runtime"},
		{"engine", "hlds_linux", "launcher"},
		{"base", "valve/liblist.gam", "base metadata"},
		{"dod", "dod/liblist.gam", "game metadata"},
	}
	archives := make(map[string][]byte)
	for _, f := range files {
		archives["/"+f.id+".tar.xz"] = layerFixture(t, f.path, f.body)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if data, ok := archives[r.URL.Path]; ok {
			_, _ = w.Write(data)
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	storage := filesystem.NewStorage(0)
	h := NewHandler(nil, storage, installer.NewAdapter())
	cp := entity.ComponentPlan{
		Component: entity.Component{ID: "hlds", Kind: entity.ComponentServerBase, InstallPlan: entity.InstallPlan{{Kind: entity.OpExtract, From: "**", To: "./"}}},
		Version:   "public",
	}
	for _, f := range files {
		name := f.id + ".tar.xz"
		body := archives["/"+name]
		cp.Artifacts = append(cp.Artifacts, entity.Artifact{
			Source: entity.ComponentSource{Variant: f.id, OS: entity.OSLinux}, Name: name,
			Size: int64(len(body)), URL: server.URL + "/" + name, OS: entity.OSLinux,
			Digest: fmt.Sprintf("sha256:%x", sha256.Sum256(body)),
		})
	}
	for _, fault := range []bool{false, true} {
		t.Run(fmt.Sprintf("bad checksum %t", fault), func(t *testing.T) {
			out := t.TempDir()
			cp := cp
			cp.Artifacts = append([]entity.Artifact{}, cp.Artifacts...)
			if fault {
				cp.Artifacts[3].Digest = fmt.Sprintf("sha256:%x", sha256.Sum256([]byte("tampered")))
			}
			cmd := Command{TargetOS: entity.OSLinux, TargetGame: entity.Game{ID: "dod"}, OutputDir: out, ModularBase: true}
			result, err := h.HandlePlan(context.Background(), cmd, entity.DownloadPlan{Components: []entity.ComponentPlan{cp}})
			if fault {
				if err == nil || result[0].Err == nil || result[0].Archives[3].Err == nil {
					t.Fatalf("digest failure was not reported: %v, %v", result, err)
				}
				if _, err := os.Stat(filepath.Join(out, "dist")); !os.IsNotExist(err) {
					t.Fatalf("partial tree published: %v", err)
				}
				return
			}
			if err != nil || len(result) != 1 || result[0].Err != nil {
				t.Fatalf("result %v, error %v", result, err)
			}
			for _, f := range files {
				got, err := os.ReadFile(filepath.Join(out, "dist", f.path))
				if err != nil || string(got) != f.body {
					t.Fatalf("file %q: %q, %v", f.path, got, err)
				}
			}
		})
	}
}

func layerFixture(t *testing.T, path, body string) []byte {
	t.Helper()
	var output bytes.Buffer
	x, err := xz.NewWriter(&output)
	if err != nil {
		t.Fatal(err)
	}
	tw := tar.NewWriter(x)
	if err := tw.WriteHeader(&tar.Header{Name: path, Mode: 0o755, Size: int64(len(body))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(body)); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := x.Close(); err != nil {
		t.Fatal(err)
	}
	return output.Bytes()
}
