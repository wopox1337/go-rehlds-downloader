package installer

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

// ApplyInstallMappings applies component.InstallMappings by extracting files from the provided
// archive and placing them into the target directory using template-driven from/to patterns
// that receive an entity.BuildContext as data.
// Supported archive formats: .zip, .tar, .tar.gz, .tgz
func ApplyInstallMappings(ctx context.Context, bc entity.BuildContext, comp entity.Component, archivePath string) error {
	if len(comp.InstallMappings) == 0 {
		slog.Debug("no install mappings for component", "component", comp.ID)
		return nil
	}

	lower := strings.ToLower(archivePath)
	isZip := strings.HasSuffix(lower, ".zip")
	isTarGz := strings.HasSuffix(lower, ".tar.gz") || strings.HasSuffix(lower, ".tgz")
	isTar := strings.HasSuffix(lower, ".tar") && !isTarGz

	if !isZip && !isTarGz && !isTar {
		return fmt.Errorf("unsupported archive format: %s", archivePath)
	}

	// prepare all mappings templates up-front per mapping
	for _, mapping := range comp.InstallMappings {
		// OS filter
		if mapping.OS != "" && string(bc.TargetOS) != mapping.OS {
			slog.Debug("skipping mapping due to OS mismatch", "component", comp.ID, "mapping_os", mapping.OS, "target", bc.TargetOS)
			continue
		}

		// prepare templates
		fromTmpl, err := template.New("from").Parse(mapping.From)
		if err != nil {
			return fmt.Errorf("parse from template: %w", err)
		}
		toTmpl, err := template.New("to").Parse(mapping.To)
		if err != nil {
			return fmt.Errorf("parse to template: %w", err)
		}

		var fromBuf bytes.Buffer
		if err := fromTmpl.Execute(&fromBuf, bc); err != nil {
			return fmt.Errorf("execute from template: %w", err)
		}
		fromPattern := fromBuf.String()

		var toBuf bytes.Buffer
		if err := toTmpl.Execute(&toBuf, bc); err != nil {
			return fmt.Errorf("execute to template: %w", err)
		}
		toPath := filepath.Join(bc.TargetDir, filepath.FromSlash(toBuf.String()))

		isToDir := strings.HasSuffix(mapping.To, "/") || strings.HasSuffix(mapping.To, "\\")
		// Ensure target dir exists for file or directory destination parents.
		if err := os.MkdirAll(filepath.Dir(toPath), 0o755); err != nil {
			return fmt.Errorf("create target dir %s: %w", filepath.Dir(toPath), err)
		}

		// Handle zip archives
		if isZip {
			r, err := zip.OpenReader(archivePath)
			if err != nil {
				return fmt.Errorf("open zip %s: %w", archivePath, err)
			}
			defer r.Close()

			for _, f := range r.File {
				// skip directories, since we only want file content extraction
				if f.FileInfo().IsDir() {
					continue
				}

				name := filepath.ToSlash(f.Name)
				matched, err := filepath.Match(fromPattern, name)
				if err != nil {
					return fmt.Errorf("match pattern %s: %w", fromPattern, err)
				}
				if !matched {
					if !strings.Contains(name, strings.TrimRight(fromPattern, "*")) {
						continue
					}
				}

				rc, err := f.Open()
				if err != nil {
					return fmt.Errorf("open zip file %s: %w", f.Name, err)
				}
				defer rc.Close()

				destination := toPath
				if isToDir {
					relName := extractRelativeName(name, fromPattern)
					if relName == "" {
						relName = filepath.Base(name)
					}
					destination = filepath.Join(toPath, filepath.FromSlash(relName))
				} else {
					if strings.HasSuffix(toPath, string(filepath.Separator)) {
						destination = filepath.Join(toPath, filepath.Base(name))
					}
				}

				if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
					rc.Close()
					return fmt.Errorf("create destination dir %s: %w", filepath.Dir(destination), err)
				}

				out, err := os.Create(destination)
				if err != nil {
					rc.Close()
					return fmt.Errorf("create destination %s: %w", destination, err)
				}
				if _, err := io.Copy(out, rc); err != nil {
					out.Close()
					rc.Close()
					return fmt.Errorf("copy to %s: %w", destination, err)
				}
				out.Close()
				slog.Info("extracted file from archive", "component", comp.ID, "file", name, "to", destination)
			}
			continue
		}

		// Handle tar / tar.gz
		var fileReader io.Reader
		f, err := os.Open(archivePath)
		if err != nil {
			return fmt.Errorf("open archive %s: %w", archivePath, err)
		}
		defer f.Close()

		if isTarGz {
			gz, err := gzip.NewReader(f)
			if err != nil {
				return fmt.Errorf("open gzip %s: %w", archivePath, err)
			}
			defer gz.Close()
			fileReader = gz
		} else {
			fileReader = f
		}

		tr := tar.NewReader(fileReader)
		for {
			hdr, err := tr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return fmt.Errorf("read tar %s: %w", archivePath, err)
			}

			if hdr.FileInfo().IsDir() {
				continue
			}

			name := filepath.ToSlash(hdr.Name)
			matched, err := filepath.Match(fromPattern, name)
			if err != nil {
				return fmt.Errorf("match pattern %s: %w", fromPattern, err)
			}
			if !matched {
				if !strings.Contains(name, strings.TrimRight(fromPattern, "*")) {
					continue
				}
			}

			destination := toPath
			if isToDir {
				relName := extractRelativeName(name, fromPattern)
				if relName == "" {
					relName = filepath.Base(name)
				}
				destination = filepath.Join(toPath, filepath.FromSlash(relName))
			} else {
				if strings.HasSuffix(toPath, string(filepath.Separator)) {
					destination = filepath.Join(toPath, filepath.Base(name))
				}
			}

			if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
				return fmt.Errorf("create destination dir %s: %w", filepath.Dir(destination), err)
			}

			out, err := os.Create(destination)
			if err != nil {
				return fmt.Errorf("create destination %s: %w", destination, err)
			}
			// copy file content from tar reader
			if _, err := io.Copy(out, tr); err != nil {
				out.Close()
				return fmt.Errorf("copy to %s: %w", destination, err)
			}
			out.Close()
			slog.Info("extracted file from archive", "component", comp.ID, "file", name, "to", destination)
		}
	}

	return nil
}

func extractRelativeName(name, fromPattern string) string {
	if strings.Contains(fromPattern, "*") {
		prefix := strings.SplitN(fromPattern, "*", 2)[0]
		if strings.HasPrefix(name, prefix) {
			return strings.TrimPrefix(name, prefix)
		}
	}
	return filepath.Base(name)
}
