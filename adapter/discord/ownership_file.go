package discord

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const (
	ownershipVersion = 1
	maxOwnershipSize = 1 << 20
)

// FileOwnershipStore stores one versioned JSON file per registration scope.
// Files are replaced using a flushed temporary file in the same directory.
type FileOwnershipStore struct {
	Directory string
}

type ownershipDocument struct {
	Version  int               `json:"version"`
	Scope    CommandScope      `json:"scope"`
	Commands map[string]string `json:"commands"`
}

func (f FileOwnershipStore) path(scope CommandScope) (string, error) {
	if err := scope.validate(); err != nil {
		return "", err
	}
	if f.Directory == "" {
		return "", errors.New("ownership directory is required")
	}
	guild := scope.GuildID
	if guild == "" {
		guild = "global"
	}
	return filepath.Join(f.Directory, scope.ApplicationID+"-"+guild+".json"), nil
}

// Load reads and validates a scope. Missing files mean no recorded ownership.
func (f FileOwnershipStore) Load(scope CommandScope) (map[string]string, error) {
	path, err := f.path(scope)
	if err != nil {
		return nil, err
	}
	var doc ownershipDocument
	if err := readOwnershipJSON(path, &doc); errors.Is(err, os.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	if doc.Version != ownershipVersion || doc.Scope != scope || doc.Commands == nil {
		return nil, fmt.Errorf("invalid ownership version, scope or commands in %s", path)
	}
	if err := validateOwnership(doc.Commands); err != nil {
		return nil, err
	}
	return doc.Commands, nil
}

func readOwnershipJSON(path string, target any) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() > maxOwnershipSize {
		return fmt.Errorf("invalid ownership file size or type: %s", path)
	}

	decoder := json.NewDecoder(io.LimitReader(file, maxOwnershipSize+1))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("decode %s: %w", path, err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return fmt.Errorf("unexpected trailing content in %s", path)
	}
	return nil
}

// Save durably writes the new ownership document before replacing the old file.
// A failed write leaves the previous record intact when replacement is supported.
func (f FileOwnershipStore) Save(scope CommandScope, managed map[string]string) error {
	path, err := f.path(scope)
	if err != nil {
		return err
	}
	if err := validateOwnership(managed); err != nil {
		return err
	}
	if managed == nil {
		managed = make(map[string]string)
	}
	doc := ownershipDocument{Version: ownershipVersion, Scope: scope, Commands: managed}
	return f.writeOwnershipJSON(path, doc)
}

func (f FileOwnershipStore) writeOwnershipJSON(path string, doc any) error {
	if err := os.MkdirAll(f.Directory, 0o700); err != nil {
		return err
	}
	file, err := os.CreateTemp(f.Directory, ".ownership-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()

	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(doc); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Rename(file.Name(), path); err != nil {
		return err
	}
	return syncOwnershipDirectory(f.Directory)
}
