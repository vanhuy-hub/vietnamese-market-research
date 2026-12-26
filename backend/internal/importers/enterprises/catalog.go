// Catalog registry describes enterprise datasets without hard-coded Go switches.
// One catalog is one reported directory, not a provider or a company identity.
package enterprises

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	catalogAliasPattern = regexp.MustCompile("^[a-z][a-z0-9_-]{0,63}$")
	catalogSourcePattern = regexp.MustCompile("^[a-z][a-z0-9_]{0,63}$")
)

type CatalogSpec struct {
	Alias string `json:"alias"`
	Source string `json:"source"`
	Label string `json:"label"`
	Description string `json:"description"`
	AllowedManifestFilenames []string `json:"allowed_manifest_filenames"`
	DefaultInputDir string `json:"default_input_dir"`
}

type catalogFile struct {
	Catalogs []CatalogSpec `json:"catalogs"`
}

func (c CatalogSpec) validate() error {
	switch c.Source {
	case "all", "supporting", "industrial":
		return errors.New("reserved catalog source")
	}
	if !catalogAliasPattern.MatchString(c.Alias) || !catalogSourcePattern.MatchString(c.Source) {
		return errors.New("unsafe catalog alias/source code")
	}
	if strings.TrimSpace(c.Label) == "" || strings.TrimSpace(c.Description) == "" {
		return errors.New("catalog label and description are required")
	}
	dir := filepath.Clean(c.DefaultInputDir)
	relative, err := filepath.Rel("data", dir)
	if c.DefaultInputDir == "" || filepath.IsAbs(c.DefaultInputDir) || filepath.VolumeName(c.DefaultInputDir) != "" ||
		err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return errors.New("default_input_dir must be a subdirectory of backend/data")
	}
	if len(c.AllowedManifestFilenames) == 0 {
		return errors.New("catalog must allow at least one manifest source filename")
	}
	seen := make(map[string]bool)
	for _, file := range c.AllowedManifestFilenames {
		if strings.TrimSpace(file) != file || file == "" || file == "." || file == ".." ||
			filepath.Base(file) != file || strings.ContainsAny(file, "/\\:") || seen[file] {
			return fmt.Errorf("invalid or duplicate allowed manifest filename %q", file)
		}
		seen[file] = true
	}
	return nil
}

func (c CatalogSpec) validateManifest(file string) error {
	for _, allowed := range c.AllowedManifestFilenames {
		if file == allowed {
			return nil
		}
	}
	return fmt.Errorf("source %s expects one of %q, got %q", c.Alias, c.AllowedManifestFilenames, file)
}

func LoadCatalogRegistry(path string) (map[string]CatalogSpec, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open enterprise catalog registry: %w", err)
	}
	defer f.Close()
	return decodeCatalogRegistry(f)
}

func decodeCatalogRegistry(r io.Reader) (map[string]CatalogSpec, error) {
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	var config catalogFile
	if err := dec.Decode(&config); err != nil {
		return nil, fmt.Errorf("decode enterprise catalog registry: %w", err)
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return nil, errors.New("unexpected trailing data in enterprise catalog registry")
	}
	if len(config.Catalogs) == 0 {
		return nil, errors.New("enterprise catalog registry is empty")
	}
	result := make(map[string]CatalogSpec, len(config.Catalogs))
	sources := make(map[string]bool)
	for _, spec := range config.Catalogs {
		if err := spec.validate(); err != nil {
			return nil, fmt.Errorf("catalog %q: %w", spec.Alias, err)
		}
		if _, exists := result[spec.Alias]; exists || sources[spec.Source] {
			return nil, fmt.Errorf("duplicate catalog alias or source %q (%q)", spec.Alias, spec.Source)
		}
		result[spec.Alias] = spec
		sources[spec.Source] = true
	}
	return result, nil
}
