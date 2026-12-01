package command

import (
	"errors"
	"slices"
	"testing"
)

func TestTokenize(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []string
	}{
		{name: "spaces", input: "  server   ping ", want: []string{"server", "ping"}},
		{name: "double quotes", input: `echo "hello world"`, want: []string{"echo", "hello world"}},
		{name: "single quotes", input: "echo 'hello world'", want: []string{"echo", "hello world"}},
		{name: "escaped space", input: `echo hello\ world`, want: []string{"echo", "hello world"}},
		{name: "empty argument", input: `echo ""`, want: []string{"echo", ""}},
		{name: "unicode", input: "echo 狐", want: []string{"echo", "狐"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tokenize(tt.input)
			if err != nil || !slices.Equal(got, tt.want) {
				t.Fatalf("tokenize(%q) = (%q, %v), want %q", tt.input, got, err, tt.want)
			}
		})
	}
}

func TestTokenizeInvalid(t *testing.T) {
	for _, input := range []string{`echo "unfinished`, "echo unfinished\\"} {
		if _, err := tokenize(input); !errors.Is(err, ErrInvalid) {
			t.Errorf("tokenize(%q) = %v, want ErrInvalid", input, err)
		}
	}
}
