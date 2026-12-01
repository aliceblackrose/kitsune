package discord

import (
	"context"
	"testing"

	"github.com/aliceblackrose/kitsune/command"
)

type testPermissionBackend struct {
	t *testing.T
}

func (b testPermissionBackend) AuthorizeDiscord(_ context.Context, user, guild, channel string, roles []string, mask *uint64, required []string) (bool, error) {
	b.t.Helper()
	if user != "u" || guild != "g" || channel != "c" || len(roles) != 1 || roles[0] != "r" || len(required) != 1 || required[0] != "app.read" {
		b.t.Fatal("incorrect bridge arguments")
	}
	return mask != nil && *mask == 0, nil
}

func TestNodeAuthorizer(t *testing.T) {
	a := NodeAuthorizer(testPermissionBackend{t})
	inv := command.Invocation{UserID: "u", GuildID: "g", ChannelID: "c", RoleIDs: []string{"r"}, PermissionsKnown: true}
	if ok, err := a.Authorize(context.Background(), inv, []string{"app.read"}); !ok || err != nil {
		t.Fatalf("known zero mask = %t, %v", ok, err)
	}
	inv.PermissionsKnown = false
	if ok, err := a.Authorize(context.Background(), inv, []string{"app.read"}); ok || err != nil {
		t.Fatalf("missing mask = %t, %v", ok, err)
	}
}
