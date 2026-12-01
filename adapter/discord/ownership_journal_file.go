package discord

import (
	"errors"
	"fmt"
	"os"
)

type journalDocument struct {
	Version int             `json:"version"`
	Scope   CommandScope    `json:"scope"`
	Pending *CreationIntent `json:"pending"`
}

var _ JournalOwnershipStore = FileOwnershipStore{}

// LoadIntent reads the scope's separate write-ahead creation journal.
// The original version-one ownership file remains compatible.
func (f FileOwnershipStore) LoadIntent(scope CommandScope) (*CreationIntent, error) {
	path, err := f.path(scope)
	if err != nil {
		return nil, err
	}
	path += ".journal"
	var doc journalDocument
	if err := readOwnershipJSON(path, &doc); errors.Is(err, os.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	if doc.Version != ownershipVersion || doc.Scope != scope {
		return nil, fmt.Errorf("invalid creation journal version or scope: %s", path)
	}
	if err := validateIntent(doc.Pending); err != nil {
		return nil, err
	}
	return doc.Pending, nil
}

// SaveIntent durably replaces the journal, including an explicit empty record.
func (f FileOwnershipStore) SaveIntent(scope CommandScope, intent *CreationIntent) error {
	path, err := f.path(scope)
	if err != nil {
		return err
	}
	if err := validateIntent(intent); err != nil {
		return err
	}
	doc := journalDocument{Version: ownershipVersion, Scope: scope, Pending: intent}
	return f.writeOwnershipJSON(path+".journal", doc)
}
