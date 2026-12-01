package discord

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/aliceblackrose/kitsune/command"
	"github.com/bwmarrin/discordgo"
)

const (
	commandTimeout      = 30 * time.Second
	autocompleteTimeout = 2 * time.Second
)

// Handle routes supported interactions and ignores unrelated events.
func (a Adapter) Handle(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if i.Type != discordgo.InteractionApplicationCommand &&
		i.Type != discordgo.InteractionApplicationCommandAutocomplete {
		return
	}

	data := i.ApplicationCommandData()
	if data.CommandType != discordgo.ChatApplicationCommand {
		return
	}

	path, raw, focused := decode(data)
	inv := invocation(i, path)
	ctx := withResolved(a.context(), data.Resolved)

	if i.Type == discordgo.InteractionApplicationCommandAutocomplete {
		a.autocomplete(ctx, s, i, inv, focused, raw[focused])
		return
	}

	a.execute(ctx, s, i, inv, raw)
}

func invocation(i *discordgo.InteractionCreate, path string) command.Invocation {
	inv := command.Invocation{
		Path:      path,
		GuildID:   i.GuildID,
		ChannelID: i.ChannelID,
	}

	if i.Member != nil {
		inv.Permissions = uint64(i.Member.Permissions)
		inv.PermissionsKnown = i.GuildID != "" && i.Member.User != nil
		inv.RoleIDs = slices.Clone(i.Member.Roles)
		if i.Member.User != nil {
			inv.UserID = i.Member.User.ID
		}
	} else if i.User != nil {
		inv.UserID = i.User.ID
	}

	return inv
}

func decode(data discordgo.ApplicationCommandInteractionData) (string, map[string]string, string) {
	path := data.Name
	options := data.Options

	for len(options) == 1 && (options[0].Type == discordgo.ApplicationCommandOptionSubCommand ||
		options[0].Type == discordgo.ApplicationCommandOptionSubCommandGroup) {
		path += " " + options[0].Name
		options = options[0].Options
	}

	raw := make(map[string]string, len(options))
	var focused string

	for _, option := range options {
		raw[option.Name] = fmt.Sprint(option.Value)

		// Discord decodes integer options as JSON numbers.
		if option.Type == discordgo.ApplicationCommandOptionInteger {
			if n, ok := option.Value.(float64); ok {
				raw[option.Name] = fmt.Sprintf("%.0f", n)
			}
		}

		if option.Focused {
			focused = option.Name
		}
	}

	return path, raw, focused
}

func (a Adapter) autocomplete(parent context.Context, s *discordgo.Session, i *discordgo.InteractionCreate, inv command.Invocation, name, prefix string) {
	ctx, cancel := context.WithTimeout(parent, autocompleteTimeout)
	defer cancel()

	choices := make([]*discordgo.ApplicationCommandOptionChoice, 0)
	for _, value := range a.Kernel.Suggestions(ctx, inv, name, prefix) {
		choices = append(choices, &discordgo.ApplicationCommandOptionChoice{
			Name:  value,
			Value: value,
		})
	}

	response := &discordgo.InteractionResponse{
		Type: discordgo.InteractionApplicationCommandAutocompleteResult,
		Data: &discordgo.InteractionResponseData{Choices: choices},
	}
	if err := s.InteractionRespond(i.Interaction, response); err != nil {
		a.logger().Error("autocomplete response failed", "command", inv.Path, "error", err)
	}
}

func (a Adapter) execute(parent context.Context, s *discordgo.Session, i *discordgo.InteractionCreate, inv command.Invocation, raw map[string]string) {
	// Acknowledge promptly before invoking application code.
	response := &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseDeferredChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{Flags: discordgo.MessageFlagsEphemeral},
	}
	if err := s.InteractionRespond(i.Interaction, response); err != nil {
		a.logger().Error("command acknowledgement failed", "command", inv.Path, "error", err)
		return
	}

	ctx, cancel := context.WithTimeout(a.context(), commandTimeout)
	defer cancel()

	reply, err := a.Kernel.Execute(ctx, inv, raw)
	if err != nil {
		a.logger().Warn("command failed", "command", inv.Path, "error", err)
		reply = errorMessage(err)
	}

	if _, err := s.InteractionResponseEdit(i.Interaction, responseEdit(reply)); err != nil {
		a.logger().Error("command response failed", "command", inv.Path, "error", err)
	}
}
