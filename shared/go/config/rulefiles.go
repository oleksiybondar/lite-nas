package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

// RuleFiles returns one configured JSON file or the regular JSON drop-ins in a
// directory. A common.json drop-in precedes the remaining files, which are
// loaded in lexical order. Non-JSON entries are ignored.
func RuleFiles(path string) ([]string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("rules path %q is not a regular file", path)
		}
		return []string{path}, nil
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	files := make([]string, 0, len(entries))
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		if !entry.Type().IsRegular() {
			return nil, fmt.Errorf("rules drop-in %q is not a regular file", entry.Name())
		}
		files = append(files, filepath.Join(path, entry.Name()))
	}
	if len(files) == 0 {
		return nil, errors.New("rules directory has no JSON files")
	}
	sort.Strings(files)
	for index, file := range files {
		if filepath.Base(file) == "common.json" {
			copy(files[1:index+1], files[:index])
			files[0] = file
			break
		}
	}
	return files, nil
}
