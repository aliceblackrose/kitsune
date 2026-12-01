// Package app assembles the command kernel and Discord runtime.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/aliceblackrose/kitsune/adapter/discord"
	"github.com/aliceblackrose/kitsune/command"
	"github.com/aliceblackrose/kitsune/modules/basic"
	"github.com/bwmarrin/discordgo"
)

type config struct {
	token   string
	guildID string
}

func loadConfig() (config, error) {
	cfg := config{
		token:   strings.TrimSpace(os.Getenv("DISCORD_TOKEN")),
		guildID: strings.TrimSpace(os.Getenv("DISCORD_GUILD_ID")),
	}
	if cfg.token == "" {
		return config{}, errors.New("DISCORD_TOKEN is required")
	}
	return cfg, nil
}

// Main owns process startup, structured logging and signal-aware shutdown.
func Main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, logger); err != nil {
		logger.Error("Kitsune stopped", "error", err)
		stop()
		os.Exit(1)
	}
}

func run(ctx context.Context, logger *slog.Logger) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}

	kernel := command.New()
	module, err := basic.Module()
	if err != nil {
		return fmt.Errorf("build basic module: %w", err)
	}
	if err := kernel.Install(module); err != nil {
		return fmt.Errorf("install basic module: %w", err)
	}

	adapter := discord.Adapter{
		Kernel:  kernel,
		Context: ctx,
		Logger:  logger,
	}

	session, err := discordgo.New("Bot " + cfg.token)
	if err != nil {
		return fmt.Errorf("create Discord session: %w", err)
	}

	session.Identify.Intents = discordgo.IntentsGuilds
	removeHandler := session.AddHandler(adapter.Handle)
	defer removeHandler()

	if err := session.Open(); err != nil {
		return fmt.Errorf("open Discord gateway: %w", err)
	}
	defer func() {
		if err := session.Close(); err != nil {
			logger.Warn("close Discord gateway failed", "error", err)
		}
	}()

	application, err := session.Application("@me")
	if err != nil {
		return fmt.Errorf("get Discord application: %w", err)
	}
	synchronizer := discord.NewSynchronizer(adapter, session, application.ID, cfg.guildID)
	logger.Info("Kitsune gateway ready; synchronizing commands", "guild_id", cfg.guildID)
	if err := synchronizer.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		return fmt.Errorf("command synchronizer: %w", err)
	}
	logger.Info("Kitsune shutting down")
	return nil
}
