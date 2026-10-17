package addon

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

const ADDON_BASE_FILE_NAME = "manifest.json"

var addonTypeMap = map[string]string{
	"data":      "behavior",
	"script":    "behavior",
	"resources": "resource",
}

func findAddonDirs(targetPath string) ([]string, error) {
	var foundDirs []string

	entries, err := os.ReadDir(targetPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read directory %q: %w", targetPath, err)
	}
	// check exist manifest.json
	for _, e := range entries {
		if !e.IsDir() && e.Name() == ADDON_BASE_FILE_NAME {
			foundDirs := append(foundDirs, targetPath)
			return foundDirs, nil
		}
	}

	// if not exist manifest.json
	for _, e := range entries {
		if e.IsDir() {
			subPath := filepath.Join(targetPath, e.Name())
			subFound, err := findAddonDirs(subPath)
			if err != nil {
				return nil, err
			}
			foundDirs = append(foundDirs, subFound...)
		}
	}

	return foundDirs, nil
}

func createAddonEntries(addonDirs []string) ([]AddonEntry, error) {
	var addonEntries []AddonEntry

	for _, a := range addonDirs {
		manifestPath := filepath.Join(a, ADDON_BASE_FILE_NAME)
		manifest, err := LoadManifest(manifestPath)
		if err != nil {
			return nil, err
		}

		var flag string
		// pack flag
		for _, m := range manifest.Modules {
			if addonTypeMap[m.Type] != "" {
				flag = addonTypeMap[m.Type]
				break
			}
		}
		if flag == "" {
			return nil, fmt.Errorf("missing addon type from (%q). requires type ('data','script' or 'resources') in manifest.modules", manifestPath)
		}

		addonEntries = append(addonEntries, AddonEntry{Dir: a, Manifest: manifest, Type: flag})
	}

	return addonEntries, nil
}

func SearchAddons(rootPath string) ([]Addon, error) {
	if info, err := os.Stat(rootPath); errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("missing path %q: %w", rootPath, err)
	} else if err != nil {
		return nil, err
	} else if !info.IsDir() {
		return nil, fmt.Errorf("%q is not a directory", rootPath)
	}

	addonDirs, err := findAddonDirs(rootPath)
	if err != nil {
		return nil, err
	}
	if len(addonDirs) == 0 {
		return nil, fmt.Errorf("missing addon directory %q", rootPath)
	}

	addonEntries, err := createAddonEntries(addonDirs)
	if err != nil {
		return nil, err
	}

	var addons []Addon
	var skipUUID []string

	for _, addon := range addonEntries {

	}

	return nil, nil
}
