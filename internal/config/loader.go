package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

var (
	oldConfigFiles = []string{"akhsync.config.ts", "akhsync.config.mts", "akhsync.config.js", "akhsync.config.mjs", "akhsync.config.cjs"}
	configFile     = "akhsync.config.json"
	utf8BOM        = []byte{0xEF, 0xBB, 0xBF}
)

func defaultSyncTargetDir() (string, error) {
	appDataPath, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(appDataPath, "Minecraft Bedrock", "Users", "Shared", "games", "com.mojang"), nil
}

func validateWorldDirName(name string) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("worldDirName must not be empty")
	}
	if name == "." || name == ".." || strings.ContainsAny(name, `/\`) || filepath.Base(name) != name || filepath.VolumeName(name) != "" {
		return fmt.Errorf("invalid worldDirName %q: must be a single directory name without path separators", name)
	}
	return nil
}

func searchConfigFile(currentDir string) (string, error) {
	path := filepath.Join(currentDir, configFile)
	if info, err := os.Stat(path); err == nil {
		if info.IsDir() {
			return "", fmt.Errorf("%q is a directory, expected config file %s", path, configFile)
		}
		return path, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("failed to check %s: %w", path, err)
	}

	for _, oldConfigFile := range oldConfigFiles {
		oldPath := filepath.Join(currentDir, oldConfigFile)
		if info, err := os.Stat(oldPath); err == nil {
			if !info.IsDir() {
				return "", fmt.Errorf("found %q is old config filename. Please use new config: %s", oldPath, configFile)
			}
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("failed to check %s: %w", oldPath, err)
		}
	}

	return "", nil
}

func parseConfigJSON(data []byte, configPath, currentDir string) (cfg fileConfig, hasSyncTargetDir bool, err error) {
	cfg.WorldDirName = "world"

	trimmed := bytes.TrimPrefix(data, utf8BOM)
	dec := json.NewDecoder(bytes.NewReader(trimmed))

	tok, err := dec.Token()
	if err != nil {
		return fileConfig{}, false, fmt.Errorf("failed to parse %s: %w", configPath, err)
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '{' {
		return fileConfig{}, false, fmt.Errorf("failed to parse %s: config must be a JSON object", configPath)
	}

	seen := make(map[string]bool, 3)
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return fileConfig{}, false, fmt.Errorf("failed to parse %s: %w", configPath, err)
		}
		key, ok := keyTok.(string)
		if !ok {
			return fileConfig{}, false, fmt.Errorf("failed to parse %s: expected string key", configPath)
		}
		if seen[key] {
			return fileConfig{}, false, fmt.Errorf("failed to parse %s: duplicate field %q", configPath, key)
		}
		seen[key] = true

		var rawVal json.RawMessage
		if err := dec.Decode(&rawVal); err != nil {
			return fileConfig{}, false, fmt.Errorf("failed to parse %s: %w", configPath, err)
		}

		switch key {
		case "$schema", "syncTargetDir", "worldDirName":
		default:
			return fileConfig{}, false, fmt.Errorf("failed to parse %s: unknown field %q", configPath, key)
		}

		if bytes.Equal(bytes.TrimSpace(rawVal), []byte("null")) {
			return fileConfig{}, false, fmt.Errorf("failed to parse %s: field %q must be a string, got null", configPath, key)
		}

		var val string
		if err := json.Unmarshal(rawVal, &val); err != nil {
			return fileConfig{}, false, fmt.Errorf("failed to parse %s: field %q must be a string: %w", configPath, key, err)
		}

		switch key {
		case "$schema":
			// Allowed by schema.json; no runtime effect.
		case "syncTargetDir":
			if strings.TrimSpace(val) == "" {
				return fileConfig{}, false, fmt.Errorf("failed to parse %s: syncTargetDir must not be empty", configPath)
			}
			if !filepath.IsAbs(val) {
				val = filepath.Join(currentDir, val)
			}
			cfg.SyncTargetDir = filepath.Clean(val)
			hasSyncTargetDir = true
		case "worldDirName":
			if err := validateWorldDirName(val); err != nil {
				return fileConfig{}, false, fmt.Errorf("failed to parse %s: %w", configPath, err)
			}
			cfg.WorldDirName = val
		}
	}

	endTok, err := dec.Token()
	if err != nil {
		return fileConfig{}, false, fmt.Errorf("failed to parse %s: %w", configPath, err)
	}
	if delim, ok := endTok.(json.Delim); !ok || delim != '}' {
		return fileConfig{}, false, fmt.Errorf("failed to parse %s: expected closing '}'", configPath)
	}

	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		if err == nil {
			return fileConfig{}, false, fmt.Errorf("failed to parse %s: unexpected data after the JSON object", configPath)
		}
		return fileConfig{}, false, fmt.Errorf("failed to parse %s: unexpected trailing data: %w", configPath, err)
	}

	return cfg, hasSyncTargetDir, nil
}

func loadConfig(currentDir string) (fileConfig, error, error) {
	configPath, err := searchConfigFile(currentDir)
	if err != nil {
		return fileConfig{}, nil, err
	}

	cfg := fileConfig{
		WorldDirName: "world",
	}
	hasSyncTargetDir := false

	if configPath != "" {
		data, err := os.ReadFile(configPath)
		if err != nil {
			return fileConfig{}, nil, fmt.Errorf("failed to read file %s: %w", configPath, err)
		}

		cfg, hasSyncTargetDir, err = parseConfigJSON(data, configPath, currentDir)
		if err != nil {
			return fileConfig{}, nil, err
		}
	}

	var syncDirErr error
	if !hasSyncTargetDir {
		defaultDir, err := defaultSyncTargetDir()
		if err != nil {
			syncDirErr = err
		} else {
			cfg.SyncTargetDir = defaultDir
		}
	}

	return cfg, syncDirErr, nil
}
