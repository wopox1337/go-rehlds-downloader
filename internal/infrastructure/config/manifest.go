package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
	"gopkg.in/yaml.v3"
)

// ManifestLoader implements port.ManifestLoader over local manifest files.
type ManifestLoader struct{}

// compile-time check that ManifestLoader satisfies the port.
var _ port.ManifestLoader = ManifestLoader{}

// NewManifestLoader builds a filesystem-backed manifest loader.
func NewManifestLoader() ManifestLoader { return ManifestLoader{} }

// LoadManifest reads and validates the manifest document at path. IO failures
// are returned unwrapped so callers can distinguish an unreadable file from a
// bad document (entity.ErrInvalidManifest).
func (ManifestLoader) LoadManifest(path string) (entity.Manifest, error) {
	return LoadManifest(path)
}

// ParseManifest decodes an in-memory manifest document.
func (ManifestLoader) ParseManifest(contents []byte) (entity.Manifest, error) {
	return ParseManifest(contents)
}

// LoadManifest reads the manifest document at path and returns it validated.
// See ParseManifest for the document-level failure semantics.
func LoadManifest(path string) (entity.Manifest, error) {
	slog.Debug("loading environment manifest", "path", path)
	contents, err := os.ReadFile(path)
	if err != nil {
		return entity.Manifest{}, fmt.Errorf("read manifest %q: %w", path, err)
	}
	m, err := ParseManifest(contents)
	if err != nil {
		return entity.Manifest{}, fmt.Errorf("%s: %w", path, err)
	}
	slog.Debug("environment manifest loaded",
		"path", path,
		"schema_version", m.SchemaVersion,
		"game", m.Game,
		"platform", m.Platform,
		"profile", m.Profile,
		"components", len(m.Components),
	)
	return m, nil
}

// ParseManifest decodes and validates one manifest document. Unknown fields
// are rejected so a typo (e.g. "verison") fails loudly instead of silently
// changing behavior; every schema or declarative problem is wrapped with
// entity.ErrInvalidManifest, while transport/IO problems never are.
func ParseManifest(contents []byte) (entity.Manifest, error) {
	var m entity.Manifest
	dec := yaml.NewDecoder(bytes.NewReader(contents))
	dec.KnownFields(true)
	if err := dec.Decode(&m); err != nil {
		if errors.Is(err, io.EOF) {
			return entity.Manifest{}, fmt.Errorf("%w: document is empty", entity.ErrInvalidManifest)
		}
		return entity.Manifest{}, fmt.Errorf("%w: %v", entity.ErrInvalidManifest, err)
	}
	if err := m.Validate(); err != nil {
		return entity.Manifest{}, fmt.Errorf("%w: %v", entity.ErrInvalidManifest, err)
	}
	return m, nil
}
