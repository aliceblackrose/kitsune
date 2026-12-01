package discord

import (
	"context"

	"github.com/aliceblackrose/kitsune/command"
)

// PermissionBackend is implemented by Kagi's discord.Authorizer. Kitsune does
// not require Kagi as a dependency; applications inject their chosen backend.
type PermissionBackend interface {
	AuthorizeDiscord(ctx context.Context, userID, guildID, channelID string, roles []string, permissions *uint64, required []string) (bool, error)
}

// NodeAuthorizer adapts a Discord permission backend to the command kernel.
// Only use with trusted Discord invocations; other platform adapters should
// provide their own command.Authorizer.
func NodeAuthorizer(backend PermissionBackend) command.Authorizer {
	return command.AuthorizerFunc(func(ctx context.Context, inv command.Invocation, required []string) (bool, error) {
		if backend == nil {
			return false, command.ErrDenied
		}
		var mask *uint64
		if inv.PermissionsKnown && inv.GuildID != "" {
			value := inv.Permissions
			mask = &value
		}
		return backend.AuthorizeDiscord(ctx, inv.UserID, inv.GuildID, inv.ChannelID, inv.RoleIDs, mask, required)
	})
}
