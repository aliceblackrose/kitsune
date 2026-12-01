package discord

import (
	"reflect"
	"slices"

	"github.com/bwmarrin/discordgo"
)

// sameSchema compares the fields produced by Kitsune's compiler, ignoring
// Discord's server-generated IDs, versions and default application metadata.
func sameSchema(a, b *discordgo.ApplicationCommand) bool {
	return a.Name == b.Name && a.Type == b.Type &&
		a.Description == b.Description && sameOptions(a.Options, b.Options)
}

func sameOptions(a, b []*discordgo.ApplicationCommandOption) bool {
	if len(a) != len(b) {
		return false
	}
	for i, left := range a {
		right := b[i]
		if left == nil || right == nil {
			if left != right {
				return false
			}
			continue
		}
		if left.Type != right.Type || left.Name != right.Name ||
			left.Description != right.Description || left.Required != right.Required ||
			left.Autocomplete != right.Autocomplete ||
			left.MaxValue != right.MaxValue || left.MaxLength != right.MaxLength ||
			!reflect.DeepEqual(left.MinValue, right.MinValue) ||
			!reflect.DeepEqual(left.MinLength, right.MinLength) ||
			!slices.Equal(left.ChannelTypes, right.ChannelTypes) ||
			!sameOptions(left.Options, right.Options) ||
			len(left.Choices) != len(right.Choices) {
			return false
		}
		for j, choice := range left.Choices {
			if !reflect.DeepEqual(choice, right.Choices[j]) {
				return false
			}
		}
	}
	return true
}
