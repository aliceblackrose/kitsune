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

func TestBuilderSchema(t *testing.T) {
	module, err := command.BuildModule(
		command.Module{ID: "builder"},
		command.Literal("server").Then(
			command.Literal("admin").Then(
				command.Literal("announce").
					DescribedAs("Announce a message").
					Then(
						command.RequiredArgument("message", command.String).
							DescribedAs("Message").
							Suggests(func(context.Context, command.Invocation, string) []string {
								return []string{"hello"}
							}).
							Executes(func(context.Context, command.Invocation) (string, error) {
								return "ok", nil
							}),
					),
			),
		),
	)
	if err != nil {
		t.Fatal(err)
	}
	kernel := command.New()
	if err := kernel.Install(module); err != nil {
		t.Fatal(err)
	}
	roots, err := (Adapter{Kernel: kernel}).Definitions()
	if err != nil || len(roots) != 1 || len(roots[0].Options) != 1 {
		t.Fatalf("unexpected root schema: %v, %v", roots, err)
	}
	group := roots[0].Options[0]
	if group.Name != "admin" || group.Type != discordgo.ApplicationCommandOptionSubCommandGroup || len(group.Options) != 1 {
		t.Fatalf("unexpected group: %+v", group)
	}
	sub := group.Options[0]
	if sub.Name != "announce" || sub.Type != discordgo.ApplicationCommandOptionSubCommand || len(sub.Options) != 1 {
		t.Fatalf("unexpected subcommand: %+v", sub)
	}
	arg := sub.Options[0]
	if arg.Name != "message" || arg.Type != discordgo.ApplicationCommandOptionString || !arg.Required || !arg.Autocomplete {
		t.Fatalf("unexpected argument: %+v", arg)
	}
}
