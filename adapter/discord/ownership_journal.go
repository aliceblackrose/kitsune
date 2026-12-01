package discord

import (
	"fmt"

	"github.com/bwmarrin/discordgo"
)

// CreationIntent records a command creation before its REST request is sent.
// Expected is the compiler-produced slash-command schema. ReturnedID, when
// available, is the ID returned by Discord after a successful creation.
type CreationIntent struct {
	Expected   *discordgo.ApplicationCommand `json:"expected"`
	ReturnedID string                        `json:"returned_id,omitempty"`
}

// JournalOwnershipStore extends ownership persistence with a durable creation
// intent. Saving nil clears the journal. Implementations must replace records
// durably and must not retain or mutate the supplied intent.
type JournalOwnershipStore interface {
	OwnershipStore
	LoadIntent(CommandScope) (*CreationIntent, error)
	SaveIntent(CommandScope, *CreationIntent) error
}

func validateIntent(intent *CreationIntent) error {
	if intent == nil {
		return nil
	}
	d := intent.Expected
	if d == nil || d.Type != discordgo.ChatApplicationCommand ||
		!rootNamePattern.MatchString(d.Name) || d.ID != "" ||
		(intent.ReturnedID != "" && !validID(intent.ReturnedID)) {
		return fmt.Errorf("invalid Discord creation intent")
	}
	return nil
}

// setIntent writes the journal before publishing it in memory. A failed write
// cannot authorize a new remote request. Any previous intent remains active.
func (s *Synchronizer) setIntent(intent *CreationIntent) error {
	if s.journal == nil {
		return nil
	}
	if err := validateIntent(intent); err != nil {
		return err
	}
	if err := s.journal.SaveIntent(s.scope, intent); err != nil {
		return fmt.Errorf("save Discord creation intent: %w", err)
	}
	s.pending = intent
	return nil
}

// recoverIntent reconciles an interrupted create against a fresh remote list.
// The reserved-name policy requires a single writer for this application scope.
// A different schema is ambiguous and is never adopted or deleted.
func (s *Synchronizer) recoverIntent(remote map[string]*discordgo.ApplicationCommand) error {
	intent := s.pending
	if intent == nil {
		return nil
	}
	name := intent.Expected.Name
	current := remote[name]
	if current == nil {
		// No visible remote command to recover. A still-desired command will
		// be created again by normal reconciliation.
		return s.setIntent(nil)
	}
	if intent.ReturnedID != "" && current.ID != intent.ReturnedID {
		return fmt.Errorf("creation recovery conflict for /%s: command ID changed", name)
	}
	if !sameSchema(current, intent.Expected) {
		return fmt.Errorf("creation recovery conflict for /%s: remote schema differs", name)
	}
	if err := s.remember(name, current.ID); err != nil {
		return err
	}
	return s.setIntent(nil)
}
