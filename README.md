# Kitsune

A microkernel-based, composable command engine written in Go, with DiscordGo as its first adapter. Inspired by Mojang Brigadier's command tree and typed arguments; this is a native Go implementation, not a binding to the Java Brigadier library.

## Architecture

- `command/`: platform-independent command tree, module registry, dependency ordering, immutable runtime snapshots, typed arguments, middleware, permission masks and autocomplete.
- `adapter/discord/`: compiles command definitions into Discord slash commands; translates interactions and autocomplete requests.
- `modules/basic/`: example commands, independently installed.
- `cmd/kitsune/`: executable and Discord session lifecycle.

Modules can independently contribute paths under a shared root (for example, `server admin ping` and `server echo`). Duplicate paths, leaf/branch collisions, missing dependencies and dependency cycles are rejected. Install, replace and uninstall operations publish a new snapshot only after a successful compile. In-flight commands retain the old snapshot. Callback state is the module author's responsibility; callbacks must be safe for concurrent use.

## Run

Go 1.23+ and a Discord bot application are required. Install the bot with the bot and applications.commands scopes.

```sh
go mod tidy
go test -race ./...
export DISCORD_TOKEN='your-bot-token'
export DISCORD_GUILD_ID='your-test-server-id'
go run ./cmd/kitsune
```

Use `/ping`, `/kitsune echo` and `/kitsune color`. If DISCORD_GUILD_ID is omitted, commands are registered globally. Do not commit bot credentials.

## Add a module

```go
err := kernel.Install(command.Module{
    ID: "utility",
    Commands: []command.Definition{{
        Path: "utility greet",
        Description: "Send a greeting",
        Arguments: []command.Argument{{
            Name: "name", Description: "Name to greet", Kind: command.String,
        }},
        Run: func(ctx context.Context, i command.Invocation) (string, error) {
            return "Hello, " + i.Values["name"].(string), nil
        },
    }},
})
```

The same command can be invoked with `ExecuteText(ctx, invocation, "utility greet Alice")` without Discord. The parser accepts quoted and escaped tokens. Discord slash options are named; text arguments are positional. Required permission masks are checked before handlers and autocomplete. Middleware can wrap handlers for validation, logging, rate limits and service injection.

## Initial scope and limitations

- Modules are statically linked Go values, with runtime install/replace/uninstall of those values; there is no dynamic binary plugin loader or sandbox.
- Supports one to three literal path segments, required string/integer/boolean arguments and string autocomplete. No optional arguments, redirects, arbitrary Brigadier grammar, or prefix-message Discord adapter yet.
- Slash command registration is explicit via Adapter.Sync. It upserts current names without deleting unrelated commands; removed commands must be removed separately in Discord. Re-run Sync after a runtime module change. Discord registration is not transactional with local snapshot publication.
- All slash replies are ephemeral. Authorization is enforced at invocation, not command discovery.
- Keep suggestion providers fast (Discord's interaction acknowledgement deadline applies); handlers should honor cancellation and avoid unbounded work. The initial adapter does not impose handler deadlines.
- The repository's existing license is retained.
