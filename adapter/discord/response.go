package discord

import (
	"context"
	"errors"
	"unicode/utf16"

	"github.com/aliceblackrose/kitsune/command"
	"github.com/bwmarrin/discordgo"
)

const maxMessageUnits = 2000

func errorMessage(err error) string {
	switch {
	case errors.Is(err, command.ErrDenied):
		return "You do not have permission to use this command."
	case errors.Is(err, command.ErrInvalid):
		return "Invalid command arguments."
	case errors.Is(err, command.ErrNotFound):
		return "Unknown or disabled command."
	case errors.Is(err, context.DeadlineExceeded):
		return "The command timed out."
	case errors.Is(err, context.Canceled):
		return "The command was canceled."
	default:
		return "Command failed."
	}
}

func responseEdit(reply string) *discordgo.WebhookEdit {
	if reply == "" {
		reply = "Done."
	}
	reply = truncate(reply, maxMessageUnits)

	return &discordgo.WebhookEdit{
		Content: &reply,
		AllowedMentions: &discordgo.MessageAllowedMentions{
			Parse: []discordgo.AllowedMentionType{},
		},
	}
}

// truncate preserves rune boundaries and respects the UTF-16 message budget.
func truncate(s string, limit int) string {
	if limit <= 0 {
		return ""
	}

	units := 0
	for _, r := range s {
		units += utf16.RuneLen(r)
	}
	if units <= limit {
		return s
	}

	units = 0
	for index, r := range s {
		units += utf16.RuneLen(r)
		if units > limit-1 {
			return s[:index] + "…"
		}
	}
	return s
}
