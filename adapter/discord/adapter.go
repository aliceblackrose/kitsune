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

// Sync upserts the kernel's commands while preserving unrelated commands.
// Removed commands must be deleted separately in Discord.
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
