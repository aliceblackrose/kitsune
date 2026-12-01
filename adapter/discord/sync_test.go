package discord

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/aliceblackrose/kitsune/command"
	"github.com/bwmarrin/discordgo"
)

type fakeCommandClient struct {
	mu      sync.Mutex
	remote  map[string]*discordgo.ApplicationCommand
	nextID  int
	creates int
	edits   int
	deletes int
	fail    string
	events  chan string
}

func newFakeCommandClient() *fakeCommandClient {
	return &fakeCommandClient{
		remote: make(map[string]*discordgo.ApplicationCommand),
		events: make(chan string, 32),
	}
}

func (f *fakeCommandClient) ApplicationCommands(string, string, ...discordgo.RequestOption) ([]*discordgo.ApplicationCommand, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail == "list" {
		return nil, errors.New("list failed")
	}
	var result []*discordgo.ApplicationCommand
	for _, d := range f.remote {
		result = append(result, d)
	}
	return result, nil
}

func (f *fakeCommandClient) ApplicationCommandCreate(_ string, _ string, d *discordgo.ApplicationCommand, _ ...discordgo.RequestOption) (*discordgo.ApplicationCommand, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail == d.Name {
		f.signal("fail:" + d.Name)
		return nil, errors.New("create failed")
	}
	f.nextID++
	registered := *d
	registered.ID = fmt.Sprint(f.nextID)
	f.remote[registered.ID] = &registered
	f.creates++
	f.signal("create:" + d.Name)
	return &registered, nil
}

func (f *fakeCommandClient) ApplicationCommandEdit(_ string, _ string, id string, d *discordgo.ApplicationCommand, _ ...discordgo.RequestOption) (*discordgo.ApplicationCommand, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail == d.Name {
		return nil, errors.New("edit failed")
	}
	registered := *d
	registered.ID = id
	f.remote[id] = &registered
	f.edits++
	f.signal("edit:" + d.Name)
	return &registered, nil
}

func (f *fakeCommandClient) ApplicationCommandDelete(_ string, _ string, id string, _ ...discordgo.RequestOption) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail == "delete" {
		return errors.New("delete failed")
	}
	name := f.remote[id].Name
	delete(f.remote, id)
	f.deletes++
	f.signal("delete:" + name)
	return nil
}

func (f *fakeCommandClient) signal(event string) {
	select {
	case f.events <- event:
	default:
	}
}

func (f *fakeCommandClient) expect(t *testing.T, event string) {
	t.Helper()
	select {
	case got := <-f.events:
		if got != event {
			t.Fatalf("expected %q, got %q", event, got)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for %q", event)
	}
}

func testModule(t *testing.T, id string, roots ...*command.Builder) command.Module {
	t.Helper()
	m, err := command.BuildModule(command.Module{ID: id}, roots...)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func testLeaf(name, description string) *command.Builder {
	return command.Literal(name).DescribedAs(description).Executes(
		func(context.Context, command.Invocation) (string, error) {
			return "ok", nil
		},
	)
}

func testSyncer(k *command.Kernel, client CommandClient) *Synchronizer {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewSynchronizer(Adapter{Kernel: k, Logger: logger}, client, "app", "guild")
}

func TestSynchronizerLifecycle(t *testing.T) {
	k := command.New()
	f := newFakeCommandClient()
	f.remote["external"] = &discordgo.ApplicationCommand{
		ID: "external", Name: "external", Type: discordgo.ChatApplicationCommand,
	}
	f.remote["menu"] = &discordgo.ApplicationCommand{
		ID: "menu", Name: "ping", Type: discordgo.UserApplicationCommand,
	}
	s := testSyncer(k, f)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()

	first := testModule(t, "first", testLeaf("ping", "Ping").Alias("pong"))
	if err := k.Install(first); err != nil {
		t.Fatal(err)
	}
	f.expect(t, "create:ping")
	f.expect(t, "create:pong")

	updated := testModule(t, "first", testLeaf("ping", "Updated"))
	if err := k.Replace(updated); err != nil {
		t.Fatal(err)
	}
	f.expect(t, "delete:pong")
	f.expect(t, "edit:ping")
	if err := k.Uninstall("first"); err != nil {
		t.Fatal(err)
	}
	f.expect(t, "delete:ping")

	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("worker did not stop")
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.remote) != 2 || f.remote["external"] == nil || f.remote["menu"] == nil {
		t.Fatal("unrelated commands were modified")
	}
}

func TestSynchronizerSharedRootsAndNoop(t *testing.T) {
	k := command.New()
	f := newFakeCommandClient()
	s := testSyncer(k, f)
	ctx := context.Background()

	first := testModule(t, "first", command.Literal("server").Then(testLeaf("ping", "Ping")))
	second := testModule(t, "second", command.Literal("server").Then(testLeaf("status", "Status")))
	for _, m := range []command.Module{first, second} {
		if err := k.Install(m); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	id := s.Managed()["server"]
	if id == "" || len(f.remote[id].Options) != 2 {
		t.Fatal("shared root was not registered")
	}

	if err := s.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if f.creates != 1 || f.edits != 0 || f.deletes != 0 {
		t.Fatal("unchanged schema generated writes")
	}

	if err := k.Uninstall("first"); err != nil {
		t.Fatal(err)
	}
	if err := s.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if f.edits != 1 || f.deletes != 0 || len(f.remote[id].Options) != 1 ||
		f.remote[id].Options[0].Name != "status" {
		t.Fatal("shared root was not edited in place")
	}
}

func TestSynchronizerPartialFailureAndOwnership(t *testing.T) {
	k := command.New()
	f := newFakeCommandClient()
	s := testSyncer(k, f)
	ctx := context.Background()

	m := testModule(t, "test", testLeaf("alpha", "Alpha"), testLeaf("beta", "Beta"))
	if err := k.Install(m); err != nil {
		t.Fatal(err)
	}
	f.fail = "beta"
	if err := s.Reconcile(ctx); err == nil {
		t.Fatal("expected partial failure")
	}
	alphaID := s.Managed()["alpha"]
	if alphaID == "" || f.creates != 1 {
		t.Fatal("successful partial registration was not recorded")
	}
	f.fail = ""
	if err := s.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if f.creates != 2 || f.edits != 0 {
		t.Fatal("retry rewrote a successful registration")
	}

	if err := k.Uninstall("test"); err != nil {
		t.Fatal(err)
	}
	f.fail = "delete"
	if err := s.Reconcile(ctx); err == nil || len(s.Managed()) != 2 {
		t.Fatal("failed deletion lost ownership")
	}
	f.fail = ""

	delete(f.remote, alphaID)
	f.remote["replacement"] = &discordgo.ApplicationCommand{
		ID: "replacement", Name: "alpha", Type: discordgo.ChatApplicationCommand,
	}
	if err := s.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if len(s.Managed()) != 0 || len(f.remote) != 1 || f.remote["replacement"] == nil {
		t.Fatal("stale ID deletion affected a replacement")
	}
}

func TestSynchronizerRetriesAndStops(t *testing.T) {
	k := command.New()
	f := newFakeCommandClient()
	f.fail = "ping"
	s := testSyncer(k, f)
	if err := k.Install(testModule(t, "test", testLeaf("ping", "Ping"))); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	f.expect(t, "fail:ping")
	f.mu.Lock()
	f.fail = ""
	f.mu.Unlock()
	f.expect(t, "create:ping")
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("worker did not stop")
	}
}

func TestSameSchemaNormalizesEmptyOptions(t *testing.T) {
	a := &discordgo.ApplicationCommand{
		ID: "1", Name: "ping", Description: "Ping", Type: discordgo.ChatApplicationCommand,
		Options: []*discordgo.ApplicationCommandOption{},
	}
	b := &discordgo.ApplicationCommand{
		Name: "ping", Description: "Ping", Type: discordgo.ChatApplicationCommand,
	}
	if !sameSchema(a, b) {
		t.Fatal("empty options or ID caused a spurious update")
	}
	b.Description = "Changed"
	if sameSchema(a, b) {
		t.Fatal("changed description was ignored")
	}
}
