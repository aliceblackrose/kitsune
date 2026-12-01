package discord

import (
	"fmt"
	"maps"
	"regexp"
	"strconv"
)

// CommandScope uniquely identifies Discord command registration ownership.
// An empty GuildID represents global application commands.
type CommandScope struct {
	ApplicationID string `json:"application_id"`
	GuildID       string `json:"guild_id"`
}

// OwnershipStore persists root names and command IDs for a registration scope.
// Load returns nil, nil for a scope that has never been saved. Save must replace
// the entire scope atomically where supported and must not retain the input map.
// Use one synchronizer per scope and do not share a scope between processes.
type OwnershipStore interface {
	Load(CommandScope) (map[string]string, error)
	Save(CommandScope, map[string]string) error
}

var rootNamePattern = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)

func validID(id string) bool {
	n, err := strconv.ParseUint(id, 10, 64)
	return err == nil && n != 0 && strconv.FormatUint(n, 10) == id
}

func (scope CommandScope) validate() error {
	if !validID(scope.ApplicationID) || (scope.GuildID != "" && !validID(scope.GuildID)) {
		return fmt.Errorf("invalid Discord application or guild ID")
	}
	return nil
}

func validateOwnership(managed map[string]string) error {
	ids := make(map[string]bool, len(managed))
	for name, id := range managed {
		if !rootNamePattern.MatchString(name) || !validID(id) || ids[id] {
			return fmt.Errorf("invalid or duplicate command ownership for %q", name)
		}
		ids[id] = true
	}
	return nil
}

// NewPersistentSynchronizer loads durable ownership before any Discord
// requests. Corrupt, inaccessible or mismatched state is a startup error;
// it is never silently replaced with an empty ownership map.
func NewPersistentSynchronizer(adapter Adapter, client CommandClient, appID, guildID string, store OwnershipStore) (*Synchronizer, error) {
	if store == nil {
		return nil, fmt.Errorf("Discord ownership store is required")
	}
	scope := CommandScope{ApplicationID: appID, GuildID: guildID}
	if err := scope.validate(); err != nil {
		return nil, err
	}
	managed, err := store.Load(scope)
	if err != nil {
		return nil, fmt.Errorf("load Discord command ownership: %w", err)
	}
	if err := validateOwnership(managed); err != nil {
		return nil, err
	}

	s := NewSynchronizer(adapter, client, appID, guildID)
	s.store = store
	s.scope = scope
	if journal, ok := store.(JournalOwnershipStore); ok {
		intent, err := journal.LoadIntent(scope)
		if err != nil {
			return nil, fmt.Errorf("load Discord creation journal: %w", err)
		}
		if err := validateIntent(intent); err != nil {
			return nil, err
		}
		s.journal = journal
		s.pending = intent
	}
	if managed != nil {
		s.managed = maps.Clone(managed)
	} else {
		// Verify that a new store can be written before creating remote commands.
		s.dirty = true
		if err := s.flushOwnership(); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// flushOwnership runs under the synchronizer lock (or during construction).
// Dirty state survives a failed write and must be flushed before any later
// remote mutation, including stale-command deletion.
func (s *Synchronizer) flushOwnership() error {
	if s.store == nil || !s.dirty {
		return nil
	}
	if err := validateOwnership(s.managed); err != nil {
		return err
	}
	if err := s.store.Save(s.scope, maps.Clone(s.managed)); err != nil {
		return fmt.Errorf("save Discord command ownership: %w", err)
	}
	s.dirty = false
	return nil
}

func (s *Synchronizer) remember(name, id string) error {
	if s.managed[name] == id {
		return nil
	}
	s.managed[name] = id
	s.dirty = true
	return s.flushOwnership()
}

func (s *Synchronizer) forget(name string) error {
	delete(s.managed, name)
	s.dirty = true
	return s.flushOwnership()
}
