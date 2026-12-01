package discord

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/aliceblackrose/kitsune/command"
	"github.com/bwmarrin/discordgo"
)

// lostResponseClient simulates a successful remote create whose response never
// reaches the synchronizer.
type lostResponseClient struct {
	*fakeCommandClient
}

func (f lostResponseClient) ApplicationCommandCreate(appID, guildID string, d *discordgo.ApplicationCommand, options ...discordgo.RequestOption) (*discordgo.ApplicationCommand, error) {
	if _, err := f.fakeCommandClient.ApplicationCommandCreate(appID, guildID, d, options...); err != nil {
		return nil, err
	}
	return nil, errors.New("response lost after creation")
}

func TestCreationJournalRecoversStaleCommandAfterRestart(t *testing.T) {
	ctx := context.Background()
	scope := CommandScope{ApplicationID: "123", GuildID: "456"}
	store := FileOwnershipStore{Directory: t.TempDir()}
	f := newFakeCommandClient()
	k := command.New()
	if err := k.Install(testModule(t, "old", testLeaf("obsolete", "Obsolete"))); err != nil {
		t.Fatal(err)
	}
	s, err := NewPersistentSynchronizer(Adapter{Kernel: k}, lostResponseClient{f}, scope.ApplicationID, scope.GuildID, store)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Reconcile(ctx); err == nil {
		t.Fatal("expected lost response")
	}
	if len(s.Managed()) != 0 || f.creates != 1 {
		t.Fatal("expected unrecorded remote creation")
	}
	intent, err := store.LoadIntent(scope)
	if err != nil || intent == nil || intent.Expected.Name != "obsolete" {
		t.Fatalf("intent not persisted: %v, %v", intent, err)
	}

	// The module no longer exists in the restarted process.
	restarted := persistentSyncer(t, command.New(), f, store, scope.GuildID)
	if err := restarted.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if f.deletes != 1 || len(f.remote) != 0 || len(restarted.Managed()) != 0 {
		t.Fatal("interrupted creation was not recovered and cleaned up")
	}
	if intent, err := store.LoadIntent(scope); err != nil || intent != nil {
		t.Fatalf("journal was not cleared: %v, %v", intent, err)
	}
}

func TestCreationJournalRecoversWithoutRecreating(t *testing.T) {
	ctx := context.Background()
	store := FileOwnershipStore{Directory: t.TempDir()}
	f := newFakeCommandClient()
	k := command.New()
	if err := k.Install(testModule(t, "test", testLeaf("ping", "Ping"))); err != nil {
		t.Fatal(err)
	}
	s, err := NewPersistentSynchronizer(Adapter{Kernel: k}, lostResponseClient{f}, "123", "", store)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Reconcile(ctx); err == nil {
		t.Fatal("expected lost response")
	}

	restarted := persistentSyncer(t, k, f, store, "")
	if err := restarted.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if f.creates != 1 || f.edits != 0 || f.deletes != 0 || restarted.Managed()["ping"] == "" {
		t.Fatal("recovery issued unnecessary writes")
	}
}

func TestCreationJournalConflictsFailClosed(t *testing.T) {
	for _, tt := range []struct {
		name        string
		returnedID  string
		description string
	}{
		{name: "schema conflict", description: "Foreign command"},
		{name: "ID conflict", returnedID: "999", description: "Ping"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			scope := CommandScope{ApplicationID: "123", GuildID: "456"}
			store := FileOwnershipStore{Directory: t.TempDir()}
			expected := &discordgo.ApplicationCommand{
				Name: "ping", Description: "Ping", Type: discordgo.ChatApplicationCommand,
			}
			if err := store.SaveIntent(scope, &CreationIntent{Expected: expected, ReturnedID: tt.returnedID}); err != nil {
				t.Fatal(err)
			}
			f := newFakeCommandClient()
			f.remote["1234"] = &discordgo.ApplicationCommand{
				ID: "1234", Name: "ping", Description: tt.description, Type: discordgo.ChatApplicationCommand,
			}
			s := persistentSyncer(t, command.New(), f, store, scope.GuildID)
			if err := s.Reconcile(context.Background()); err == nil {
				t.Fatal("ambiguous creation was silently adopted")
			}
			if f.deletes != 0 || len(s.Managed()) != 0 || len(f.remote) != 1 {
				t.Fatal("conflicting command was mutated")
			}
			if intent, err := store.LoadIntent(scope); err != nil || intent == nil {
				t.Fatalf("conflict lost its journal: %v, %v", intent, err)
			}
		})
	}
}

func TestCreationJournalBeforeRequestAndCorruption(t *testing.T) {
	scope := CommandScope{ApplicationID: "123", GuildID: "456"}
	store := FileOwnershipStore{Directory: t.TempDir()}
	expected := &discordgo.ApplicationCommand{
		Name: "ping", Description: "Ping", Type: discordgo.ChatApplicationCommand,
	}
	// A crash before sending the REST request leaves an intent but no remote.
	if err := store.SaveIntent(scope, &CreationIntent{Expected: expected}); err != nil {
		t.Fatal(err)
	}
	f := newFakeCommandClient()
	s := persistentSyncer(t, command.New(), f, store, scope.GuildID)
	if err := s.Reconcile(context.Background()); err != nil {
		t.Fatal(err)
	}
	if intent, err := store.LoadIntent(scope); err != nil || intent != nil || f.deletes != 0 {
		t.Fatalf("empty recovery: %v, %v", intent, err)
	}

	path, err := store.path(scope)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".journal", []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewPersistentSynchronizer(Adapter{Kernel: command.New()}, f, scope.ApplicationID, scope.GuildID, store); err == nil {
		t.Fatal("corrupt journal accepted")
	}
}

type blockedJournalStore struct {
	FileOwnershipStore
}

func (f blockedJournalStore) SaveIntent(CommandScope, *CreationIntent) error {
	return errors.New("journal unavailable")
}

func TestCreationRequiresDurableJournal(t *testing.T) {
	k := command.New()
	if err := k.Install(testModule(t, "test", testLeaf("ping", "Ping"))); err != nil {
		t.Fatal(err)
	}
	f := newFakeCommandClient()
	store := blockedJournalStore{FileOwnershipStore{Directory: t.TempDir()}}
	s := persistentSyncer(t, k, f, store, "456")
	if err := s.Reconcile(context.Background()); err == nil || f.creates != 0 {
		t.Fatalf("journal failure allowed remote create: %v", err)
	}
}

func TestJournalRetainedUntilOwnershipSaved(t *testing.T) {
	ctx := context.Background()
	scope := CommandScope{ApplicationID: "123", GuildID: "456"}
	store := FileOwnershipStore{Directory: t.TempDir()}
	f := newFakeCommandClient()
	expected := &discordgo.ApplicationCommand{
		Name: "ping", Description: "Ping", Type: discordgo.ChatApplicationCommand,
	}
	if err := store.SaveIntent(scope, &CreationIntent{Expected: expected, ReturnedID: "1234"}); err != nil {
		t.Fatal(err)
	}
	f.remote["1234"] = &discordgo.ApplicationCommand{
		ID: "1234", Name: "ping", Description: "Ping", Type: discordgo.ChatApplicationCommand,
	}
	// Ownership was already committed, but the journal was not cleared.
	if err := store.Save(scope, map[string]string{"ping": "1234"}); err != nil {
		t.Fatal(err)
	}
	s := persistentSyncer(t, command.New(), f, store, scope.GuildID)
	if err := s.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if f.deletes != 1 || len(s.Managed()) != 0 {
		t.Fatal("committed but uncleared intent was not recovered")
	}
}
