package discord

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bwmarrin/discordgo"
)

// CommandClient is the DiscordGo command REST API used by the synchronizer.
// A real *discordgo.Session or an independent test implementation can supply it.
type CommandClient interface {
	ApplicationCommands(string, string, ...discordgo.RequestOption) ([]*discordgo.ApplicationCommand, error)
	ApplicationCommandCreate(string, string, *discordgo.ApplicationCommand, ...discordgo.RequestOption) (*discordgo.ApplicationCommand, error)
	ApplicationCommandEdit(string, string, string, *discordgo.ApplicationCommand, ...discordgo.RequestOption) (*discordgo.ApplicationCommand, error)
	ApplicationCommandDelete(string, string, string, ...discordgo.RequestOption) error
}

var _ CommandClient = (*discordgo.Session)(nil)

const (
	initialRetry = time.Second
	maxRetry     = time.Minute
	syncTimeout  = 45 * time.Second
)

// Synchronizer reconciles one application and guild/global registration scope.
// It owns roots declared by the kernel (including same-name existing slash
// commands) and only deletes stale IDs that it has previously managed.
// Use one synchronizer per scope. NewPersistentSynchronizer retains ownership
// across process restarts.
type Synchronizer struct {
	adapter Adapter
	client  CommandClient
	appID   string
	guildID string
	logger  *slog.Logger

	mu      sync.Mutex
	managed map[string]string
	running atomic.Bool
	store   OwnershipStore
	scope   CommandScope
	dirty   bool
	journal JournalOwnershipStore
	pending *CreationIntent
}

// NewSynchronizer creates an in-memory worker without starting network requests.
// Prefer NewPersistentSynchronizer for restart-safe ownership.
func NewSynchronizer(adapter Adapter, client CommandClient, appID, guildID string) *Synchronizer {
	return &Synchronizer{
		adapter: adapter,
		client:  client,
		appID:   appID,
		guildID: guildID,
		logger:  adapter.logger(),
		managed: make(map[string]string),
	}
}

// Managed returns a copy of the root name to Discord command ID ownership map.
func (s *Synchronizer) Managed() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return maps.Clone(s.managed)
}

// Run subscribes to registry changes and reconciles until ctx is canceled.
// Errors are logged and retried with bounded exponential backoff. Local
// registry updates are not rolled back when the remote API is unavailable.
func (s *Synchronizer) Run(ctx context.Context) error {
	if !s.running.CompareAndSwap(false, true) {
		return errors.New("Discord command synchronizer already running")
	}
	defer s.running.Store(false)

	changes, unsubscribe := s.adapter.Kernel.WatchChanges()
	defer unsubscribe()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-changes:
		}

		delay := initialRetry
		for {
			if err := ctx.Err(); err != nil {
				return err
			}

			requestCtx, cancel := context.WithTimeout(ctx, syncTimeout)
			err := s.Reconcile(requestCtx)
			cancel()
			if err == nil {
				s.logger.Info("Discord commands synchronized", "guild_id", s.guildID)
				break
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}

			s.logger.Warn("Discord command synchronization failed",
				"guild_id", s.guildID, "error", err, "retry_in", delay)

			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
			delay = min(delay*2, maxRetry)
		}
	}
}

// Reconcile applies the latest complete kernel schema. Calls are serialized.
// Existing commands are edited in place, unchanged schemas are not rewritten,
// and obsolete managed roots are deleted only if their recorded ID still matches.
// Successful partial changes are recorded immediately for safe retries.
func (s *Synchronizer) Reconcile(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return err
	}
	if err := s.flushOwnership(); err != nil {
		return err
	}
	desired, err := s.adapter.Definitions()
	if err != nil {
		return fmt.Errorf("compile Discord commands: %w", err)
	}

	request := discordgo.WithContext(ctx)
	existing, err := s.client.ApplicationCommands(s.appID, s.guildID, request)
	if err != nil {
		return fmt.Errorf("list Discord commands: %w", err)
	}

	remote := make(map[string]*discordgo.ApplicationCommand)
	for _, d := range existing {
		if d != nil && d.Type == discordgo.ChatApplicationCommand {
			remote[d.Name] = d
		}
	}

	if err := s.recoverIntent(remote); err != nil {
		return err
	}

	wanted := make(map[string]bool, len(desired))
	for _, d := range desired {
		wanted[d.Name] = true
	}

	// Delete only previously managed IDs, never an unrelated command or a
	// replacement created by another client with the same name.
	for name, id := range s.managed {
		if wanted[name] {
			continue
		}
		if current := remote[name]; current != nil && current.ID == id {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := s.client.ApplicationCommandDelete(s.appID, s.guildID, id, request); err != nil {
				return fmt.Errorf("delete /%s: %w", name, err)
			}
		}
		if err := s.forget(name); err != nil {
			return err
		}
	}

	for _, d := range desired {
		if err := ctx.Err(); err != nil {
			return err
		}
		current := remote[d.Name]
		if current != nil && sameSchema(current, d) {
			if err := s.remember(d.Name, current.ID); err != nil {
				return err
			}
			continue
		}

		var registered *discordgo.ApplicationCommand
		if current == nil {
			if err := s.setIntent(&CreationIntent{Expected: d}); err != nil {
				return err
			}
			registered, err = s.client.ApplicationCommandCreate(s.appID, s.guildID, d, request)
		} else {
			// Adoption must be durable before an edit can succeed remotely.
			if err := s.remember(d.Name, current.ID); err != nil {
				return err
			}
			registered, err = s.client.ApplicationCommandEdit(s.appID, s.guildID, current.ID, d, request)
		}
		if err != nil {
			return fmt.Errorf("register /%s: %w", d.Name, err)
		}
		if registered == nil || registered.ID == "" {
			return fmt.Errorf("register /%s: Discord returned no command ID", d.Name)
		}
		if current == nil && s.journal != nil {
			if err := s.setIntent(&CreationIntent{Expected: d, ReturnedID: registered.ID}); err != nil {
				return err
			}
		}
		if err := s.remember(d.Name, registered.ID); err != nil {
			return err
		}
		if current == nil {
			if err := s.setIntent(nil); err != nil {
				return err
			}
		}
	}

	return nil
}
