package pxweb

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// DiscoverManifestPaths tìm manifest của từng bảng Silver.
//
// data/pxweb/_runs chứa manifest tổng hợp của một lần decode,
// không phải manifest của một bảng PXWeb, nên phải được loại bỏ.
func DiscoverManifestPaths(root string) ([]string, error) {
	absoluteRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve data directory: %w", err)
	}

	info, err := os.Stat(absoluteRoot)
	if err != nil {
		return nil, fmt.Errorf("stat data directory %q: %w", absoluteRoot, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("data path %q is not a directory", absoluteRoot)
	}

	paths := make([]string, 0, 127)

	err = filepath.WalkDir(
		absoluteRoot,
		func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}

			if entry.IsDir() {
				if entry.Name() == "_runs" {
					return filepath.SkipDir
				}

				return nil
			}

			if !strings.EqualFold(entry.Name(), "manifest.json") {
				return nil
			}

			paths = append(paths, path)
			return nil
		},
	)
	if err != nil {
		return nil, fmt.Errorf("discover manifests: %w", err)
	}

	sort.Strings(paths)

	return paths, nil
}
