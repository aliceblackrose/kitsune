# Kitsune

A microkernel-based, composable command engine written in Go, with DiscordGo as its first adapter. Inspired by Mojang Brigadier's command tree and typed arguments; this is a native Go implementation, not a binding to the Java Brigadier library.

## Architecture

- `command/`: kernel registry, compiler, typed arguments, parser, execution and suggestions in focused files.
- `adapter/discord/`: compiles command definitions into Discord slash commands; translates interactions and autocomplete requests.
- `modules/basic/`: example commands, independently installed.
- `internal/app/`: configuration, structured logging, startup and signal-aware shutdown.
- `main.go` and `cmd/kitsune/`: equivalent executable entry points.

Modules can independently contribute paths under a shared root (for example, `server admin ping` and `server echo`). Duplicate paths, leaf/branch collisions, missing dependencies and dependency cycles are rejected. Install, replace and uninstall operations publish a new snapshot only after a successful compile. In-flight commands retain the old snapshot. Callback state is the module author's responsibility; callbacks must be safe for concurrent use.

## Run

Go 1.23+ and a Discord bot application are required. Install the bot with the bot and applications.commands scopes.

```sh
go mod tidy
go test -race ./...
export DISCORD_TOKEN='your-bot-token'
export DISCORD_GUILD_ID='your-test-server-id'
go run .
```

Use `/ping`, `/kitsune echo`, `/kitsune color`  `/kitsune duration` and `/kitsune greet`. If DISCORD_GUILD_ID is omitted, commands are registered globally. Do not commit bot credentials.

### Windows Command Prompt

```cmd
set DISCORD_TOKEN=your-bot-token
set DISCORD_GUILD_ID=your-test-server-id
go run .
```

The original `go run ./cmd/kitsune` entry point also works.

## Development

Git attributes enforce LF line endings for Go source on all platforms, including Windows. CI checks formatting without rewriting files.

```sh
go fmt ./...
go vet ./...
go test -race ./...
go build ./...
```

The CI matrix runs on Linux and Windows. `command.Value[T](inv, name)` provides typed argument access without unchecked assertions.

## Fluent command builder

Compose immutable literal and argument nodes with `Literal`, `RequiredArgument`, `Then`, `DescribedAs`, and `Executes`:

```go
module, err := command.BuildModule(
    command.Module{ID: "utility"},
    command.Literal("utility").Then(
        command.Literal("greet").
            DescribedAs("Send a greeting").
            Then(
                command.RequiredArgument("name", command.String).
                    DescribedAs("Name to greet").
                    Executes(greet),
            ),
    ),
)
if err != nil {
    return err
}
return kernel.Install(module)
```

A handler is still an ordinary `command.Handler`:

```go
func greet(_ context.Context, inv command.Invocation) (string, error) {
    name, ok := command.Value[string](inv, "name")
    if !ok {
        return "", command.ErrInvalid
    }
    return "Hello, " + name, nil
}
```

- `Requires(mask)` adds inherited permission bits (all bits are required); `Use(middleware...)` appends inherited middleware, outermost parent first.
- `Suggests(provider)` attaches string argument autocomplete. `Build()` or `BuildCommands(roots...)` returns validated definitions; `BuildModule` adds them to an existing module value. Kernel installation still validates cross-module conflicts and dependencies.
- Fluent methods return new builders. Keep the returned value when composing incrementally; reusable subtrees are safe from metadata mutation.
- The Discord-compatible grammar allows up to three literal segments, then a single linear chain of required and optional arguments (up to 25). Only leaves execute; literal children cannot follow arguments. This is not the full Java Brigadier grammar. Parent descriptions are not propagated to Discord group labels; the final literal supplies the command description.
- The built-in demonstration module now returns `(command.Module, error)` so startup handles builder validation failures explicitly.

## Custom argument types

Use `CustomArgument(name, type)` for reusable domain-specific parsing, alongside
the existing `RequiredArgument(name, kind)` API. Custom types are values, not
global registry entries; share them between modules or construct them as needed.

```go
type Port uint16

portType := command.NewArgumentType(
    command.Integer,
    func(ctx context.Context, inv command.Invocation, raw string) (Port, error) {
        n, err := strconv.ParseUint(raw, 10, 16)
        if err != nil || n == 0 {
            return 0, fmt.Errorf("expected a port from 1 to 65535")
        }
        return Port(n), nil
    },
)

tree := command.Literal("connect").
    DescribedAs("Connect to a port").
    Then(
        command.CustomArgument("port", portType).
            DescribedAs("Port number").
            Executes(connect),
    )
```

Handlers retrieve custom values with `command.Value[Port](inv, "port")`.
The parser receives the context, caller identity, raw string and a shallow copy
of previously parsed values. Primitive validation occurs first; parse errors
are wrapped in `ErrInvalid` (context cancellation and deadlines are preserved).
Parsers execute only after authorization and before handler middleware. Parsers
and suggestion callbacks must be concurrency-safe and honor cancellation.

The `command/argtypes` package includes `Duration()`, `Enum[T ~string](choices...)`
and `IntegerRange(min, max)`. For example, `/kitsune duration value:1h30m`
returns a parsed `time.Duration`. A custom type can define autocomplete using
`WithSuggestions(provider)`; node-level `Suggests(provider)` overrides that
default. Suggestions are offered as strings, not parsed domain values, and do not
run the parser.

Discord uses the type's primitive input kind (string, integer, boolean, number or entity reference).
Autocomplete is string-only; custom types do not add new native Discord option
categories. Integer ranges are checked server-side, not advertised to Discord.
Raw definitions can also specify `Argument{Type: customType, ...}` without setting
`Kind`; if both are supplied, they must agree.

## Discord-native arguments

Use `command.User`, `command.Channel`, `command.Role`, `command.Mentionable`,
`command.Attachment`, or `command.Number` with the existing builder. Discord
renders native pickers and number inputs. The kernel returns distinct typed
snowflake strings (`command.UserID`, `command.ChannelID`, `command.RoleID`,
`command.MentionableID`, `command.AttachmentID`) or `float64` for Number.
Text commands accept decimal snowflake IDs, not mention syntax; ID syntax is
validated locally, but existence and entity type must be verified when needed.
Custom types may also use these input kinds.

```go
command.Literal("greet").DescribedAs("Greet a user").Then(
    command.RequiredArgument("user", command.User).
        DescribedAs("Discord user").
        Then(
            command.OptionalArgument("message", command.String).
                DescribedAs("Greeting").
                Default("Hello").
                Executes(greet),
        ),
)
```

For Discord-specific handlers, `discord.Resolved(ctx)` (from `adapter/discord`)
exposes the interaction's resolved Users, Members, Roles, Channels and Attachments
maps. Look up the typed ID with `string(id)`. A mentionable may resolve as a
user or role. Treat data as read-only; omitted/default IDs and text invocations
may not have resolved objects. No implicit API fetch occurs.

## Optional arguments and defaults

`OptionalArgument(name, kind)`, `OptionalCustomArgument(name, type)`, and
`.Optional()` mark an argument optional. `.Default(value)` also makes it
optional and accepts scalar values (including 0, false and empty strings) or a
raw string. For custom parsers, specify defaults in their input format, e.g.
`Default("5m")` for a duration. The default is parsed just like supplied input
and can depend on earlier arguments; custom validation happens at invocation,
while primitive defaults are checked during build/install. Invalid defaults
never invoke the command handler.

Required arguments must precede optional arguments. Named slash inputs may omit
any optional argument; text input is positional and can omit only trailing
arguments. An omitted argument with no default has no entry in Invocation.Values,
so use the boolean returned by `command.Value[T]`. Explicit empty, false and
zero values are not replaced by defaults. Defaults are applied by Kitsune, not
pre-filled in the Discord UI.

Raw definitions use `Optional: true`, `HasDefault: true`, and
`DefaultValue: "raw input"`.

## Aliases and redirects

```go
command.Literal("ping").DescribedAs("Ping").Alias("pong").Executes(ping)
command.Literal("status").Redirect("ping")
```

Aliases are complete executable paths (for a subcommand, use e.g. "server repeat").
Place them on the final literal or its argument chain. Redirects target executable
paths, including aliases and other redirects, across installed modules. Both
inherit the target argument schema, permissions, and middleware. Redirects may
add permissions and middleware but cannot weaken target policy. Global middleware
runs once. Handlers and callbacks receive the canonical `Invocation.Path` and
the original `Invocation.InvokedPath`. Cycles, missing targets, collisions and
unloading still-referenced targets reject the entire registry update. Whole
subtree redirects and argument remapping are not supported.

## Dynamic defaults and argument constraints

```go
command.OptionalArgument("user", command.User).
    DescribedAs("Target user").
    DefaultFrom(func(ctx context.Context, inv command.Invocation) (string, error) {
        return inv.UserID, nil
    })

command.OptionalArgument("amount", command.Integer).
    DescribedAs("Amount").
    Default(5).
    Constrain((command.Constraints{}).IntegerBetween(1, 10))
```

Dynamic defaults run only for omitted arguments, after authorization, with
caller context and a shallow copy of earlier parsed values. Errors abort
execution. Static defaults and dynamic defaults are mutually exclusive; the
last builder modifier wins. Constraints support inclusive integer and number
ranges, Unicode string length, Go regular expressions, and contextual
`ValidateWith(func(context.Context, Invocation, any) error)` on parsed values.
All supplied/default values are validated. Static primitive defaults are
checked at build time; custom validators and dynamic defaults run at invocation.
String autocomplete filters out candidates violating primitive constraints.
Discord receives representable numeric and length bounds; regex, custom
validators, and limits not representable by DiscordGo (including a zero
maximum) remain server-side.

The built-in module demonstrates `/pong` (alias), `/status` (redirect), and
`/kitsune greet` (default user is the caller, message length 1–100).

## Add a module using raw definitions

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

## Automatic Discord command synchronization

The application starts a `discord.Synchronizer` after opening its Discord
session. The worker subscribes to `kernel.WatchChanges()`, which signals on
successful Install, Replace and Uninstall operations, including the initial
snapshot. Failed registry updates never publish a change. Notifications are
coalesced and network requests never run under the kernel lock.

```go
store := discord.FileOwnershipStore{Directory: stateDir}
syncer, err := discord.NewPersistentSynchronizer(adapter, session, appID, guildID, store)
if err != nil {
    return err
}
if err := syncer.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
    return err
}
```

Run blocks until cancellation and performs an initial synchronization, then
automatically reconciles subsequent changes. It compares the current Discord
schema with the latest kernel snapshot, creates new roots, edits changed roots
in place, and deletes only previously managed root IDs. Shared roots are edited
when one contributing module is removed. Aliases and redirects are included.
Unchanged schemas do not generate write requests. Partial successes are tracked;
failures are logged and retried with exponential backoff (1 second to 1 minute).
The local registry stays committed during remote outages; remote synchronization
is eventually consistent, not atomic with the local registry.

Use one worker per application/guild scope. Empty guildID means global commands.
Kitsune reserves the slash-command root names declared by its modules and adopts
existing slash commands of those names, including commands created by earlier
versions. It does not delete unrelated names or context-menu commands. Ownership
is saved by command ID and scope. If another client replaces a managed root
with a different ID, the stale ID will not be used to delete the new command.
Keep separate systems on distinct root names.
`Adapter.Sync` is retained for manual, one-shot upserts only; don't run it alongside
a synchronizer in the same scope.

## Persistent ownership and startup cleanup

The default bot stores one versioned JSON ownership record per application and
guild (or global scope) in the operating system's user configuration directory,
under `kitsune/ownership`. On Windows this is normally
`%APPDATA%\\kitsune\\ownership`; on Linux it is normally
`$XDG_CONFIG_HOME/kitsune/ownership` or `~/.config/kitsune/ownership`.
Set `KITSUNE_OWNERSHIP_DIR` to override the directory. For containers, mount a
persistent writable volume at that path. Keep the same directory across restarts.

On startup, the synchronizer loads its ownership record and deletes previously
managed slash commands that are no longer in the active module registry, only
when their current root name and command ID match. It also updates shared roots
and adopts currently declared names as before. Ownership changes are saved
after each successful reconciliation operation; failed saves stop further
remote mutations until the dirty record can be saved. Corrupt or mismatched
records cause startup to fail without deleting anything. Files contain command
IDs and scope IDs, not tokens. A missing record starts with no known ownership;
commands removed before this feature first ran cannot be identified automatically.

Records are written to a temporary file, flushed, and replaced; directory fsync
is used on Unix. The default file store also implements
`JournalOwnershipStore`: a scope-specific `.json.journal` file records the
expected command schema before creation, then the returned ID when available.
Ownership is committed before the journal is cleared. On restart, a matching
remote command is recovered into ownership even if its module has since been
removed. A different schema or recorded ID blocks reconciliation rather than
adopting an ambiguous command. Inspect the journal and the actual Discord
command before manually resolving a conflict. Existing version-one ownership
files do not require migration.

Existing commands are recorded before editing and stale IDs remain recorded
until deletion succeeds. Recovery assumes one writer per registration scope,
reserved root names, and a fresh Discord list that reflects completed creates.
If the remote command is absent, the intent is cleared and normal reconciliation
recreates it if still desired. A concurrent writer creating an identical
same-name schema, or a delayed request not yet visible in the listing, cannot
be distinguished reliably. This is recoverable journaling, not an exactly-once
cross-system transaction. Keep both files on a durable volume and back them up.
Windows file replacement does not offer the same power-loss guarantees as Unix
directory fsync. Custom stores implementing only OwnershipStore retain the
previous persistence behavior; implement JournalOwnershipStore for journaling.

Embedders can supply another `discord.OwnershipStore` implementation (e.g. a
database). The original `NewSynchronizer` remains an explicitly in-memory API.

## Module lifecycle hooks

Modules can provide optional `LifecycleHooks` alongside commands and middleware:

```go
module := command.Module{
    ID: "utility",
    Hooks: command.LifecycleHooks{
        Before: func(ctx context.Context, event command.LifecycleEvent) error {
            // Validate external requirements or veto the transition.
            return nil
        },
        After: func(ctx context.Context, event command.LifecycleEvent) {
            // Observe the committed transition.
        },
    },
}
```

Events identify Installing, Replacing, or Uninstalling, and the receiving
module's Incoming or Outgoing role. Previous and Next carry independent
metadata copies. Installation calls incoming hooks; removal calls outgoing
hooks; replacement calls outgoing then incoming in both phases. The candidate
is compiled before Before hooks run. A veto, panic in Before, or canceled
context before publication aborts the update without notifying subscribers.
After runs after publication and notification and cannot veto; panics are
logged. Discord synchronization can begin before After completes.

Use InstallContext, ReplaceContext, and UninstallContext to supply a context;
the original methods use context.Background. Hooks run outside the registry
notification lock, but registry mutations are serialized for their duration.
They may read the kernel, but must not recursively mutate the same kernel.
External side effects are not rolled back and callbacks must cooperate with
cancellation. Outgoing handlers may remain active in in-flight snapshots;
hooks do not drain them or guarantee resource teardown safety.

## Initial scope and limitations

- Modules are statically linked Go values, with runtime install/replace/uninstall of those values; there is no dynamic binary plugin loader or sandbox.
- Supports one to three literal path segments, required and optional arguments, defaults, native Discord option kinds and string autocomplete. No subtree redirects, arbitrary Brigadier grammar, or prefix-message Discord adapter yet.
- Discord synchronization is automatic while the worker runs. Ownership is persisted by the default application; remote propagation, especially global commands, may lag behind local publication.
- All slash replies are ephemeral. Authorization is enforced at invocation, not command discovery.
- Keep suggestion providers fast (Discord's interaction acknowledgement deadline applies); handlers should honor cancellation and avoid unbounded work. The adapter passes cooperative deadlines (30 seconds for execution and 2 seconds for autocomplete); callbacks must honor context cancellation.
- The repository's existing license is retained.


## Node-based authorization

Kitsune supports an optional, platform-neutral `command.Authorizer` installed
with `command.NewWithAuthorizer`. Existing `command.New()` and
`.Requires(mask)` remain compatible. `.RequiresNodes("app.read")` adds
concrete permission requirements inherited by descendants, aliases and
redirects. Both legacy masks and node requirements must pass. Missing
authorizers, backend errors and denied nodes prevent execution and
autocomplete before argument parsing; text dispatch checks once.

The Discord adapter exposes `discord.NodeAuthorizer`, accepting a structural
interface implemented by [Kagi](https://github.com/aliceblackrose/kagi)'s
Discord authorizer. In an embedding application with access to both modules:

```go
import (
    "github.com/aliceblackrose/kagi"
    kagidiscord "github.com/aliceblackrose/kagi/adapter/discord"
    "github.com/aliceblackrose/kagi/provider/jsonfile"
    "github.com/aliceblackrose/kitsune/command"
    kitsunediscord "github.com/aliceblackrose/kitsune/adapter/discord"
)

store, err := jsonfile.Open("permissions.json")
if err != nil {
    return err
}
kernel := command.NewWithAuthorizer(
    kitsunediscord.NodeAuthorizer(kagidiscord.NewAuthorizer(kagi.New(store))),
)
```

Use `.RequiresNodes("discord.member.ban", "moderation.ban")` to require both
native and application permissions. Discord interactions supply member
identity, roles and effective mask; embedders must provide trusted identity
and native evidence for non-interaction calls. Do not use the Discord bridge
for other platforms. Native permissions do not replace role hierarchy or
bot-permission checks. Kagi is an optional dependency of the embedding
application, not of Kitsune's core or default executable. The default
executable continues to use the legacy kernel constructor.
