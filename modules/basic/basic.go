// Package basic contains Kitsune's example commands.
package basic

import (
	"context"
	"fmt"

	"github.com/aliceblackrose/kitsune/command"
)

// Module returns the built-in demonstration commands.
func Module() command.Module {
	return command.Module{
		ID: "basic",
		Commands: []command.Definition{
			{
				Path:        "ping",
				Description: "Check whether Kitsune is responding",
				Run:         ping,
			},
			{
				Path:        "kitsune echo",
				Description: "Repeat a message",
				Arguments: []command.Argument{
					{Name: "message", Description: "Message to repeat", Kind: command.String},
				},
				Run: echo,
			},
			{
				Path:        "kitsune color",
				Description: "Choose a color",
				Arguments: []command.Argument{
					{
						Name:        "name",
						Description: "Color name",
						Kind:        command.String,
						Suggest:     colors,
					},
				},
				Run: color,
			},
		},
	}
}

func ping(context.Context, command.Invocation) (string, error) {
	return "Pong!", nil
}

func echo(_ context.Context, inv command.Invocation) (string, error) {
	message, ok := command.Value[string](inv, "message")
	if !ok {
		return "", command.ErrInvalid
	}
	return message, nil
}

func color(_ context.Context, inv command.Invocation) (string, error) {
	name, ok := command.Value[string](inv, "name")
	if !ok {
		return "", command.ErrInvalid
	}
	return fmt.Sprintf("Color: %s", name), nil
}

func colors(context.Context, command.Invocation, string) []string {
	return []string{"red", "green", "blue", "purple"}
}
