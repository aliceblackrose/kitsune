package app

import "testing"

func TestLoadConfig(t *testing.T) {
	t.Setenv("DISCORD_TOKEN", "")
	t.Setenv("DISCORD_GUILD_ID", "")
	if _, err := loadConfig(); err == nil {
		t.Fatal("missing token accepted")
	}

	t.Setenv("DISCORD_TOKEN", " example-token ")
	t.Setenv("DISCORD_GUILD_ID", " 123 ")
	cfg, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.token != "example-token" || cfg.guildID != "123" {
		t.Fatal("configuration was not normalized")
	}
}
