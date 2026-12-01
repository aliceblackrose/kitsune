// Package discord translates DiscordGo interactions into command kernel invocations.
package discord

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/aliceblackrose/kitsune/command"
	"github.com/bwmarrin/discordgo"
)

// Adapter connects a kernel to Discord slash commands.
type Adapter struct {
	Kernel  *command.Kernel
	Context context.Context
	Logger  *slog.Logger
}

func (a Adapter) context() context.Context {
	if a.Context != nil {
		return a.Context
	}
	return context.Background()
}

func (a Adapter) logger() *slog.Logger {
	if a.Logger != nil {
		return a.Logger
	}
	return slog.Default()
}

// Sync performs a legacy one-shot upsert, without tracking ownership or deletions.
// Prefer NewSynchronizer for automatic module lifecycle reconciliation. Do not
// run this method concurrently with a synchronizer for the same scope.
func (a Adapter) Sync(s *discordgo.Session, appID, guildID string) error {
	defs, err := a.Definitions()
	if err != nil {
		return err
	}

	for _, d := range defs {
		if _, err := s.ApplicationCommandCreate(appID, guildID, d); err != nil {
			return fmt.Errorf("register /%s: %w", d.Name, err)
		}
	}

	return nil
}
