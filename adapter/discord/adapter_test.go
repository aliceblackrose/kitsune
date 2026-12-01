package discord

import (
	"context"
	"strings"
	"testing"

	"github.com/aliceblackrose/kitsune/command"
	"github.com/bwmarrin/discordgo"
)

func TestCompileAndDecode(t *testing.T) {
	k := command.New()
	run := func(context.Context, command.Invocation) (string, error) {
		return "", nil
	}

	modules := []command.Module{
		{
			ID: "admin",
			Commands: []command.Definition{
				{Path: "server admin ping", Description: "ping", Run: run},
			},
		},
		{
			ID: "echo",
			Commands: []command.Definition{
				{
					Path:        "server echo",
					Description: "echo",
					Run:         run,
					Arguments: []command.Argument{
						{Name: "number", Description: "number", Kind: command.Integer},
					},
				},
			},
		},
	}

	for _, module := range modules {
		if err := k.Install(module); err != nil {
			t.Fatal(err)
		}
	}

	a := Adapter{Kernel: k}
	roots, err := a.Definitions()
	if err != nil || len(roots) != 1 || len(roots[0].Options) != 2 {
		t.Fatalf("unexpected schema: %v, %v", roots, err)
	}

	data := discordgo.ApplicationCommandInteractionData{
		Name: "server",
		Options: []*discordgo.ApplicationCommandInteractionDataOption{
			{
				Name: "echo",
				Type: discordgo.ApplicationCommandOptionSubCommand,
				Options: []*discordgo.ApplicationCommandInteractionDataOption{
					{
						Name:  "number",
						Type:  discordgo.ApplicationCommandOptionInteger,
						Value: float64(123456789),
					},
				},
			},
		},
	}

	path, raw, _ := decode(data)
	if path != "server echo" || raw["number"] != "123456789" {
		t.Fatalf("unexpected invocation: %s %v", path, raw)
	}
}

func TestTruncate(t *testing.T) {
	tests := []struct {
		name  string
		input string
		limit int
		want  string
	}{
		{name: "fits", input: "fox", limit: 3, want: "fox"},
		{name: "ascii", input: "foxes", limit: 4, want: "fox…"},
		{name: "unicode", input: "🦊abc", limit: 4, want: "🦊a…"},
		{name: "no capacity", input: "fox", limit: 0, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := truncate(tt.input, tt.limit); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestResponseEdit(t *testing.T) {
	edit := responseEdit("")
	if edit.Content == nil || *edit.Content != "Done." {
		t.Fatal("empty response was not replaced")
	}
	if edit.AllowedMentions == nil || edit.AllowedMentions.Parse == nil || len(edit.AllowedMentions.Parse) != 0 {
		t.Fatal("mentions must be suppressed")
	}
	if got := *responseEdit(strings.Repeat("x", 2001)).Content; len([]rune(got)) != 2000 {
		t.Fatal("message exceeds limit")
	}
}
