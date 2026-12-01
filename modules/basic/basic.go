// Package basic contains Kitsune's example commands.
package basic

import (
	"context"
	"fmt"

	"github.com/aliceblackrose/kitsune/command"
)

// Module returns the built-in demonstration commands.
func Module() (command.Module, error) {
	return command.BuildModule(
		command.Module{ID: "basic"},
		command.Literal("ping").
			DescribedAs("Check whether Kitsune is responding").
			Executes(ping),
		command.Literal("kitsune").
			Then(
				command.Literal("echo").
					DescribedAs("Repeat a message").
					Then(
						command.RequiredArgument("message", command.String).
							DescribedAs("Message to repeat").
							Executes(echo),
					),
				command.Literal("color").
					DescribedAs("Choose a color").
					Then(
						command.RequiredArgument("name", command.String).
							DescribedAs("Color name").
							Suggests(colors).
							Executes(color),
					),
			),
	)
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
