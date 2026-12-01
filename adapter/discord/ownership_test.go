package discord

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/aliceblackrose/kitsune/command"
	"github.com/bwmarrin/discordgo"
)

func persistentSyncer(t *testing.T, k *command.Kernel, f *fakeCommandClient, store OwnershipStore, guild string) *Synchronizer {
	t.Helper()
	s, err := NewPersistentSynchronizer(Adapter{Kernel: k}, f, "123", guild, store)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestPersistentOwnershipRestartCleanup(t *testing.T) {
	ctx := context.Background()
	store := FileOwnershipStore{Directory: t.TempDir()}
	f := newFakeCommandClient()
	first := command.New()
	if err := first.Install(testModule(t, "old", testLeaf("obsolete", "Obsolete"), testLeaf("keep", "Keep"), testLeaf("ping", "Ping").Alias("pong"))); err != nil {
		t.Fatal(err)
	}
	s := persistentSyncer(t, first, f, store, "456")
	if err := s.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	old := s.Managed()
	if len(old) != 4 {
		t.Fatalf("unexpected ownership: %v", old)
	}

	// Simulate a different integration and a managed name replaced externally.
	f.remote["999"] = &discordgo.ApplicationCommand{
		ID: "999", Name: "external", Type: discordgo.ChatApplicationCommand,
	}
	delete(f.remote, old["obsolete"])
	f.remote["998"] = &discordgo.ApplicationCommand{
		ID: "998", Name: "obsolete", Type: discordgo.ChatApplicationCommand,
	}
	f.remote["997"] = &discordgo.ApplicationCommand{
		ID: "997", Name: "pong", Type: discordgo.UserApplicationCommand,
	}

	second := command.New()
	if err := second.Install(testModule(t, "new", testLeaf("keep", "Keep updated"))); err != nil {
		t.Fatal(err)
	}
	restarted := persistentSyncer(t, second, f, store, "456")
	if !maps.Equal(restarted.Managed(), old) {
		t.Fatal("ownership was not restored")
	}
	if err := restarted.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if f.remote[old["ping"]] != nil || f.remote[old["pong"]] != nil {
		t.Fatal("obsolete managed commands survived restart")
	}
	if f.remote["999"] == nil || f.remote["998"] == nil || f.remote["997"] == nil {
		t.Fatal("unrelated or replacement commands were deleted")
	}
	if f.remote[old["keep"]].Description != "Keep updated" || f.edits != 1 {
		t.Fatal("remaining command was not edited in place")
	}
	want := map[string]string{"keep": old["keep"]}
	if got := restarted.Managed(); !maps.Equal(got, want) {
		t.Fatalf("unexpected ownership after cleanup: %v", got)
	}
	reloaded := persistentSyncer(t, second, f, store, "456")
	if !maps.Equal(reloaded.Managed(), want) {
		t.Fatal("cleanup state was not persisted")
	}
}

func TestFileOwnershipStoreScopesAndValidation(t *testing.T) {
	store := FileOwnershipStore{Directory: t.TempDir()}
	global := CommandScope{ApplicationID: "123"}
	guild := CommandScope{ApplicationID: "123", GuildID: "456"}
	other := CommandScope{ApplicationID: "789", GuildID: "456"}

	if got, err := store.Load(global); err != nil || got != nil {
		t.Fatalf("missing state = %v, %v", got, err)
	}
	for i, scope := range []CommandScope{global, guild, other} {
		if err := store.Save(scope, map[string]string{"ping": []string{"1", "2", "3"}[i]}); err != nil {
			t.Fatal(err)
		}
	}
	for i, scope := range []CommandScope{global, guild, other} {
		got, err := store.Load(scope)
		if err != nil || got["ping"] != []string{"1", "2", "3"}[i] {
			t.Fatalf("scope %v: %v, %v", scope, got, err)
		}
	}
	if err := store.Save(guild, map[string]string{"ping": "4"}); err != nil {
		t.Fatal(err)
	}
	if got, err := store.Load(guild); err != nil || got["ping"] != "4" {
		t.Fatalf("replacement not persisted: %v, %v", got, err)
	}

	for _, bad := range []map[string]string{
		{"../ping": "1"},
		{"ping": "not-an-id"},
		{"ping": "1", "pong": "1"},
	} {
		if err := store.Save(guild, bad); err == nil {
			t.Fatalf("accepted invalid ownership: %v", bad)
		}
	}
	if got, err := store.Load(guild); err != nil || got["ping"] != "4" {
		t.Fatalf("invalid save damaged existing state: %v, %v", got, err)
	}
	if _, err := store.Load(CommandScope{ApplicationID: "../escape"}); err == nil {
		t.Fatal("unsafe scope accepted")
	}

	path, err := store.path(guild)
	if err != nil {
		t.Fatal(err)
	}
	for _, content := range []string{
		"{",
		`{"version":2,"scope":{"application_id":"123","guild_id":"456"},"commands":{}}`,
		`{"version":1,"scope":{"application_id":"123","guild_id":"789"},"commands":{}}`,
		`{"version":1,"scope":{"application_id":"123","guild_id":"456"},"commands":null}`,
		`{"version":1,"scope":{"application_id":"123","guild_id":"456"},"commands":{}} {}`,
	} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Load(guild); err == nil {
			t.Fatalf("accepted invalid document %q", content)
		}
	}
	f := newFakeCommandClient()
	if _, err := NewPersistentSynchronizer(Adapter{Kernel: command.New()}, f, "123", "456", store); err == nil {
		t.Fatal("corrupt state did not prevent startup")
	}
	if f.creates != 0 || f.edits != 0 || f.deletes != 0 {
		t.Fatal("corrupt ownership triggered Discord mutations")
	}
}

func TestFileOwnershipStoreRejectsUnwritableLocation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	store := FileOwnershipStore{Directory: filepath.Join(path, "ownership")}
	if err := store.Save(CommandScope{ApplicationID: "123"}, nil); err == nil {
		t.Fatal("expected save failure")
	}
}

type failingOwnershipStore struct {
	managed map[string]string
	fail    bool
}

func (f *failingOwnershipStore) Load(CommandScope) (map[string]string, error) {
	return maps.Clone(f.managed), nil
}

func (f *failingOwnershipStore) Save(_ CommandScope, managed map[string]string) error {
	if f.fail {
		return errors.New("disk unavailable")
	}
	f.managed = maps.Clone(managed)
	return nil
}

func TestPersistentOwnershipRetriesFailedSaveBeforeRemoteMutation(t *testing.T) {
	ctx := context.Background()
	k := command.New()
	f := newFakeCommandClient()
	store := &failingOwnershipStore{}
	s := persistentSyncer(t, k, f, store, "456")
	m := testModule(t, "test", testLeaf("alpha", "Alpha"), testLeaf("beta", "Beta"))
	if err := k.Install(m); err != nil {
		t.Fatal(err)
	}

	store.fail = true
	if err := s.Reconcile(ctx); err == nil || f.creates != 1 {
		t.Fatalf("expected one successful create and failed save: %v, creates=%d", err, f.creates)
	}
	if err := k.Uninstall("test"); err != nil {
		t.Fatal(err)
	}
	if err := s.Reconcile(ctx); err == nil || f.deletes != 0 {
		t.Fatalf("dirty ownership did not block deletion: %v, deletes=%d", err, f.deletes)
	}

	store.fail = false
	if err := s.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if f.creates != 1 || f.deletes != 1 || len(store.managed) != 0 || len(s.Managed()) != 0 {
		t.Fatal("dirty ownership did not reconcile after recovery")
	}
}
