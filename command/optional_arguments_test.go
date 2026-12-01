package command

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
)

func TestOptionalArgumentsAndDefaults(t *testing.T) {
	var received map[string]any
	handler := func(_ context.Context, inv Invocation) (string, error) {
		received = inv.Values
		return "ok", nil
	}

	tree := Literal("configure").DescribedAs("Configure").Then(
		RequiredArgument("name", String).DescribedAs("Name").Then(
			OptionalArgument("count", Integer).DescribedAs("Count").Default(10).Then(
				OptionalArgument("enabled", Boolean).DescribedAs("Enabled").Default(true).Then(
					OptionalArgument("message", String).DescribedAs("Message").Default("hello").Then(
						OptionalArgument("note", String).DescribedAs("Note").Executes(handler),
					),
				),
			),
		),
	)
	module, err := BuildModule(Module{ID: "settings"}, tree)
	if err != nil {
		t.Fatal(err)
	}
	kernel := New()
	if err := kernel.Install(module); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	inv := Invocation{Path: "configure"}
	tests := []struct {
		name string
		raw  map[string]string
		want map[string]any
	}{
		{
			name: "all defaults",
			raw:  map[string]string{"name": "test"},
			want: map[string]any{"name": "test", "count": int64(10), "enabled": true, "message": "hello"},
		},
		{
			name: "explicit zero false and empty",
			raw:  map[string]string{"name": "test", "count": "0", "enabled": "false", "message": ""},
			want: map[string]any{"name": "test", "count": int64(0), "enabled": false, "message": ""},
		},
		{
			name: "named optional gaps",
			raw:  map[string]string{"name": "test", "note": "provided"},
			want: map[string]any{"name": "test", "count": int64(10), "enabled": true, "message": "hello", "note": "provided"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := kernel.Execute(ctx, inv, tt.raw); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(received, tt.want) {
				t.Fatalf("got %#v, want %#v", received, tt.want)
			}
		})
	}

	if _, err := kernel.ExecuteText(ctx, inv, "configure test 0 false"); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"name": "test", "count": int64(0), "enabled": false, "message": "hello"}
	if !reflect.DeepEqual(received, want) {
		t.Fatalf("text values: %#v, want %#v", received, want)
	}

	for _, raw := range []map[string]string{
		{},
		{"name": "test", "unknown": "value"},
		{"name": "test", "count": "bad"},
	} {
		if _, err := kernel.Execute(ctx, inv, raw); !errors.Is(err, ErrInvalid) {
			t.Fatalf("expected ErrInvalid for %v, got %v", raw, err)
		}
	}
	for _, input := range []string{"configure", "configure test 1 true message note extra"} {
		if _, err := kernel.ExecuteText(ctx, inv, input); !errors.Is(err, ErrInvalid) {
			t.Fatalf("expected ErrInvalid for %q, got %v", input, err)
		}
	}
}

func TestDefaultCustomParser(t *testing.T) {
	type setting string
	typ := NewArgumentType(String, func(_ context.Context, inv Invocation, raw string) (setting, error) {
		if raw == "invalid" {
			return "", errors.New("invalid setting")
		}
		prefix, ok := Value[string](inv, "prefix")
		if !ok {
			return "", errors.New("missing previous argument")
		}
		return setting(prefix + raw), nil
	})

	argument := OptionalCustomArgument("value", typ).DescribedAs("Value")
	handler := func(_ context.Context, inv Invocation) (string, error) {
		value, ok := Value[setting](inv, "value")
		if !ok {
			return "", ErrInvalid
		}
		return string(value), nil
	}

	root := func(name string, value *Builder) *Builder {
		return Literal(name).DescribedAs("Test").Then(
			RequiredArgument("prefix", String).DescribedAs("Prefix").Then(value.Executes(handler)),
		)
	}

	module, err := BuildModule(
		Module{ID: "custom-default"},
		root("good", argument.Default("default")),
		root("bad", argument.Default("invalid")),
	)
	if err != nil {
		t.Fatal(err)
	}
	kernel := New()
	if err := kernel.Install(module); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	if got, err := kernel.ExecuteText(ctx, Invocation{}, "good pre-"); err != nil || got != "pre-default" {
		t.Fatalf("default parsing: %q, %v", got, err)
	}
	if got, err := kernel.ExecuteText(ctx, Invocation{}, "good pre- supplied"); err != nil || got != "pre-supplied" {
		t.Fatalf("explicit parsing: %q, %v", got, err)
	}
	if _, err := kernel.ExecuteText(ctx, Invocation{}, "bad pre-"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("invalid custom default: %v", err)
	}
}

func TestDefaultValidationAndReuse(t *testing.T) {
	base := RequiredArgument("value", Integer).DescribedAs("Value").Executes(builderNoop)
	wrap := func(arg *Builder) *Builder {
		return Literal("test").DescribedAs("Test").Then(arg)
	}
	original, err := wrap(base).Build()
	if err != nil {
		t.Fatal(err)
	}
	derived, err := wrap(base.Default(0)).Build()
	if err != nil {
		t.Fatal(err)
	}
	if original[0].Arguments[0].Optional || !derived[0].Arguments[0].Optional ||
		!derived[0].Arguments[0].HasDefault || derived[0].Arguments[0].DefaultValue != "0" {
		t.Fatal("builder did not preserve independent defaults")
	}

	tests := []*Builder{
		wrap(base.Default("not an integer")),
		wrap(base.Default(nil)),
		wrap(base.Default([]int{1, 2})),
		Literal("test").DescribedAs("Test").Optional().Executes(builderNoop),
		Literal("test").DescribedAs("Test").Default("value").Executes(builderNoop),
		Literal("test").DescribedAs("Test").Then(
			OptionalArgument("first", String).DescribedAs("First").Then(base),
		),
	}
	for i, tree := range tests {
		if _, err := tree.Build(); !errors.Is(err, ErrInvalid) {
			t.Errorf("case %d: expected ErrInvalid, got %v", i, err)
		}
	}

	kernel := New()
	d := Definition{
		Path:        "raw",
		Description: "Raw",
		Run:         builderNoop,
		Arguments: []Argument{
			{Name: "value", Description: "Value", Kind: Integer, HasDefault: true, DefaultValue: "2"},
		},
	}
	if err := kernel.Install(Module{ID: "raw", Commands: []Definition{d}}); err == nil {
		t.Fatal("raw definition accepted default on required argument")
	}
}

func TestNativeKinds(t *testing.T) {
	tests := []struct {
		kind Kind
		raw  string
		want any
	}{
		{kind: User, raw: "123456789012345678", want: UserID("123456789012345678")},
		{kind: Channel, raw: "123", want: ChannelID("123")},
		{kind: Role, raw: "123", want: RoleID("123")},
		{kind: Mentionable, raw: "123", want: MentionableID("123")},
		{kind: Attachment, raw: "123", want: AttachmentID("123")},
		{kind: Number, raw: "2.5", want: float64(2.5)},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprint(tt.kind), func(t *testing.T) {
			got, err := parsePrimitive("value", tt.kind, tt.raw)
			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got (%#v, %v), want %#v", got, err, tt.want)
			}
		})
	}

	for _, raw := range []string{"0", "-1", "abc", "1.2", "001", "18446744073709551616"} {
		if _, err := parsePrimitive("user", User, raw); !errors.Is(err, ErrInvalid) {
			t.Errorf("invalid snowflake %q: %v", raw, err)
		}
	}
	for _, raw := range []string{"NaN", "Inf", "-Inf", "1e999", "abc"} {
		if _, err := parsePrimitive("number", Number, raw); !errors.Is(err, ErrInvalid) {
			t.Errorf("invalid number %q: %v", raw, err)
		}
	}
}
