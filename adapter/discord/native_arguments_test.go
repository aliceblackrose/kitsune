package discord

import (
	"context"
	"testing"

	"github.com/aliceblackrose/kitsune/command"
	"github.com/bwmarrin/discordgo"
)

func TestNativeOptionSchema(t *testing.T) {
	kernel := command.New()
	d := command.Definition{
		Path:        "native",
		Description: "Native options",
		Run: func(context.Context, command.Invocation) (string, error) {
			return "ok", nil
		},
		Arguments: []command.Argument{
			{Name: "user", Description: "User", Kind: command.User},
			{Name: "channel", Description: "Channel", Kind: command.Channel},
			{Name: "role", Description: "Role", Kind: command.Role},
			{Name: "mentionable", Description: "Mentionable", Kind: command.Mentionable, Optional: true},
			{Name: "attachment", Description: "Attachment", Kind: command.Attachment, Optional: true},
			{Name: "number", Description: "Number", Kind: command.Number, Optional: true, HasDefault: true, DefaultValue: "1.5"},
		},
	}
	if err := kernel.Install(command.Module{ID: "native", Commands: []command.Definition{d}}); err != nil {
		t.Fatal(err)
	}
	roots, err := (Adapter{Kernel: kernel}).Definitions()
	if err != nil || len(roots) != 1 || len(roots[0].Options) != 6 {
		t.Fatalf("unexpected schema: %v, %v", roots, err)
	}

	want := []discordgo.ApplicationCommandOptionType{
		discordgo.ApplicationCommandOptionUser,
		discordgo.ApplicationCommandOptionChannel,
		discordgo.ApplicationCommandOptionRole,
		discordgo.ApplicationCommandOptionMentionable,
		discordgo.ApplicationCommandOptionAttachment,
		discordgo.ApplicationCommandOptionNumber,
	}
	for i, option := range roots[0].Options {
		if option.Type != want[i] || option.Required != (i < 3) || option.Autocomplete {
			t.Errorf("unexpected option %d: %+v", i, option)
		}
	}
}

func TestNativeInteractionValuesAndResolvedObjects(t *testing.T) {
	const userID = "123456789012345678"
	const fileID = "234567890123456789"

	user := &discordgo.User{ID: userID}
	attachment := &discordgo.MessageAttachment{ID: fileID, Filename: "example.txt"}
	resolved := &discordgo.ApplicationCommandInteractionDataResolved{
		Users:       map[string]*discordgo.User{userID: user},
		Attachments: map[string]*discordgo.MessageAttachment{fileID: attachment},
	}
	data := discordgo.ApplicationCommandInteractionData{
		Name:     "inspect",
		Resolved: resolved,
		Options: []*discordgo.ApplicationCommandInteractionDataOption{
			{Name: "user", Type: discordgo.ApplicationCommandOptionUser, Value: userID},
			{Name: "file", Type: discordgo.ApplicationCommandOptionAttachment, Value: fileID},
			{Name: "ratio", Type: discordgo.ApplicationCommandOptionNumber, Value: float64(2.5)},
		},
	}
	path, raw, focused := decode(data)
	if path != "inspect" || raw["user"] != userID || raw["file"] != fileID || raw["ratio"] != "2.5" || focused != "" {
		t.Fatalf("unexpected decode: %s %v %s", path, raw, focused)
	}

	kernel := command.New()
	d := command.Definition{
		Path:        "inspect",
		Description: "Inspect native inputs",
		Arguments: []command.Argument{
			{Name: "user", Description: "User", Kind: command.User},
			{Name: "file", Description: "File", Kind: command.Attachment},
			{Name: "ratio", Description: "Ratio", Kind: command.Number},
			{Name: "flag", Description: "Flag", Kind: command.Boolean, Optional: true, HasDefault: true, DefaultValue: "false"},
		},
		Run: func(ctx context.Context, inv command.Invocation) (string, error) {
			uid, userOK := command.Value[command.UserID](inv, "user")
			fid, fileOK := command.Value[command.AttachmentID](inv, "file")
			ratio, ratioOK := command.Value[float64](inv, "ratio")
			flag, flagOK := command.Value[bool](inv, "flag")
			objects, resolvedOK := Resolved(ctx)
			if !userOK || !fileOK || !ratioOK || !flagOK || !resolvedOK ||
				objects.Users[string(uid)] != user || objects.Attachments[string(fid)] != attachment ||
				ratio != 2.5 || flag {
				return "", command.ErrInvalid
			}
			return "ok", nil
		},
	}
	if err := kernel.Install(command.Module{ID: "inspect", Commands: []command.Definition{d}}); err != nil {
		t.Fatal(err)
	}

	ctx := withResolved(context.Background(), data.Resolved)
	if got, err := kernel.Execute(ctx, command.Invocation{Path: path}, raw); err != nil || got != "ok" {
		t.Fatalf("native interaction: %q, %v", got, err)
	}
	if _, ok := Resolved(context.Background()); ok {
		t.Fatal("unexpected resolved data outside Discord interaction")
	}
	if _, ok := Resolved(withResolved(context.Background(), nil)); ok {
		t.Fatal("nil resolved data should be absent")
	}
}
