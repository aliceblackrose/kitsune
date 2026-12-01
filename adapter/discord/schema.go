package discord

import (
	"errors"
	"fmt"
	"strings"

	"github.com/aliceblackrose/kitsune/command"
	"github.com/bwmarrin/discordgo"
)

const (
	maxRootCommands = 100
	maxOptions      = 25
)

// Definitions compiles a kernel snapshot into Discord's slash-command schema.
func (a Adapter) Definitions() ([]*discordgo.ApplicationCommand, error) {
	var roots []*discordgo.ApplicationCommand
	byName := make(map[string]*discordgo.ApplicationCommand)

	for _, d := range a.Kernel.Definitions() {
		parts := strings.Split(d.Path, " ")
		root := byName[parts[0]]
		if root == nil {
			root = &discordgo.ApplicationCommand{
				Name:        parts[0],
				Description: "Commands for " + parts[0],
				Type:        discordgo.ChatApplicationCommand,
			}
			byName[root.Name] = root
			roots = append(roots, root)
		}

		if err := addDefinition(root, parts, d); err != nil {
			return nil, err
		}
	}

	if len(roots) > maxRootCommands {
		return nil, errors.New("too many root commands")
	}
	for _, root := range roots {
		if len(root.Options) > maxOptions {
			return nil, fmt.Errorf("too many options in %s", root.Name)
		}
	}

	return roots, nil
}

func addDefinition(root *discordgo.ApplicationCommand, parts []string, d command.Definition) error {
	args := argumentOptions(d.Arguments)
	if len(parts) == 1 {
		root.Description = d.Description
		root.Options = args
		return nil
	}

	sub := &discordgo.ApplicationCommandOption{
		Name:        parts[len(parts)-1],
		Description: d.Description,
		Type:        discordgo.ApplicationCommandOptionSubCommand,
		Options:     args,
	}

	if len(parts) == 2 {
		root.Options = append(root.Options, sub)
		return nil
	}

	group := findGroup(root, parts[1])
	group.Options = append(group.Options, sub)
	if len(group.Options) > maxOptions {
		return fmt.Errorf("too many subcommands in %s %s", parts[0], parts[1])
	}

	return nil
}

func findGroup(root *discordgo.ApplicationCommand, name string) *discordgo.ApplicationCommandOption {
	for _, option := range root.Options {
		if option.Name == name {
			return option
		}
	}

	group := &discordgo.ApplicationCommandOption{
		Name:        name,
		Description: "Commands for " + name,
		Type:        discordgo.ApplicationCommandOptionSubCommandGroup,
	}
	root.Options = append(root.Options, group)
	return group
}

func argumentOptions(args []command.Argument) []*discordgo.ApplicationCommandOption {
	options := make([]*discordgo.ApplicationCommandOption, 0, len(args))

	for _, arg := range args {
		kind := discordgo.ApplicationCommandOptionString
		switch arg.InputKind() {
		case command.Integer:
			kind = discordgo.ApplicationCommandOptionInteger
		case command.Boolean:
			kind = discordgo.ApplicationCommandOptionBoolean
		case command.Number:
			kind = discordgo.ApplicationCommandOptionNumber
		case command.User:
			kind = discordgo.ApplicationCommandOptionUser
		case command.Channel:
			kind = discordgo.ApplicationCommandOptionChannel
		case command.Role:
			kind = discordgo.ApplicationCommandOptionRole
		case command.Mentionable:
			kind = discordgo.ApplicationCommandOptionMentionable
		case command.Attachment:
			kind = discordgo.ApplicationCommandOptionAttachment
		}

		options = append(options, &discordgo.ApplicationCommandOption{
			Name:         arg.Name,
			Description:  arg.Description,
			Type:         kind,
			Required:     !arg.Optional,
			Autocomplete: arg.HasSuggestions(),
		})
	}

	return options
}
