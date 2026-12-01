package discord

import (
	"context"

	"github.com/bwmarrin/discordgo"
)

type resolvedKey struct{}

func withResolved(ctx context.Context, data *discordgo.ApplicationCommandInteractionDataResolved) context.Context {
	if data == nil {
		return ctx
	}
	return context.WithValue(ctx, resolvedKey{}, data)
}

// Resolved returns the interaction's resolved Discord objects, when available.
// Treat the returned data as read-only. It contains only entities supplied by
// Discord for this interaction, not arbitrary IDs or configured defaults.
func Resolved(ctx context.Context) (*discordgo.ApplicationCommandInteractionDataResolved, bool) {
	data, ok := ctx.Value(resolvedKey{}).(*discordgo.ApplicationCommandInteractionDataResolved)
	return data, ok && data != nil
}
