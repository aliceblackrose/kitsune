package command

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"unicode/utf8"
)

// Constraints is an immutable collection of input and domain restrictions.
// Use its value-returning methods to compose reusable validation rules.
type Constraints struct {
	configured bool
	intRange   bool
	intMin     int64
	intMax     int64
	numRange   bool
	numMin     float64
	numMax     float64
	length     bool
	minLength  int
	maxLength  int
	pattern    *regexp.Regexp
	patternErr error
	validator  func(context.Context, Invocation, any) error
}

// IntegerBetween sets inclusive bounds for an integer input.
func (c Constraints) IntegerBetween(minimum, maximum int64) Constraints {
	c.configured, c.intRange = true, true
	c.intMin, c.intMax = minimum, maximum
	return c
}

// NumberBetween sets inclusive bounds for a number input.
func (c Constraints) NumberBetween(minimum, maximum float64) Constraints {
	c.configured, c.numRange = true, true
	c.numMin, c.numMax = minimum, maximum
	return c
}

// LengthBetween sets inclusive Unicode code-point bounds for string inputs.
func (c Constraints) LengthBetween(minimum, maximum int) Constraints {
	c.configured, c.length = true, true
	c.minLength, c.maxLength = minimum, maximum
	return c
}

// Matching sets a Go regular expression for string input.
func (c Constraints) Matching(pattern string) Constraints {
	c.configured = true
	c.pattern, c.patternErr = regexp.Compile(pattern)
	return c
}

// ValidateWith validates the final parsed Go value with caller context and
// earlier parsed values. It replaces any previous custom validator.
func (c Constraints) ValidateWith(fn func(context.Context, Invocation, any) error) Constraints {
	c.configured = true
	c.validator = fn
	return c
}

func (c Constraints) validateKind(kind Kind) error {
	switch {
	case c.intRange && (kind != Integer || c.intMin > c.intMax):
		return fmt.Errorf("%w: invalid integer bounds", ErrInvalid)
	case c.numRange && (kind != Number || c.numMin > c.numMax ||
		math.IsNaN(c.numMin) || math.IsNaN(c.numMax) || math.IsInf(c.numMin, 0) || math.IsInf(c.numMax, 0)):
		return fmt.Errorf("%w: invalid number bounds", ErrInvalid)
	case c.length && (kind != String || c.minLength < 0 || c.minLength > c.maxLength):
		return fmt.Errorf("%w: invalid string length bounds", ErrInvalid)
	case c.patternErr != nil:
		return fmt.Errorf("%w: invalid regular expression: %v", ErrInvalid, c.patternErr)
	case c.pattern != nil && kind != String:
		return fmt.Errorf("%w: pattern requires string input", ErrInvalid)
	}
	return nil
}

func (c Constraints) checkPrimitive(value any) error {
	if c.intRange {
		n, ok := value.(int64)
		if !ok || n < c.intMin || n > c.intMax {
			return fmt.Errorf("%w: expected integer between %d and %d", ErrInvalid, c.intMin, c.intMax)
		}
	}
	if c.numRange {
		n, ok := value.(float64)
		if !ok || n < c.numMin || n > c.numMax {
			return fmt.Errorf("%w: expected number between %g and %g", ErrInvalid, c.numMin, c.numMax)
		}
	}
	if c.length || c.pattern != nil {
		s, ok := value.(string)
		if !ok || !utf8.ValidString(s) {
			return fmt.Errorf("%w: expected valid UTF-8 string", ErrInvalid)
		}
		if c.length {
			n := utf8.RuneCountInString(s)
			if n < c.minLength || n > c.maxLength {
				return fmt.Errorf("%w: expected length between %d and %d", ErrInvalid, c.minLength, c.maxLength)
			}
		}
		if c.pattern != nil && !c.pattern.MatchString(s) {
			return fmt.Errorf("%w: input does not match pattern", ErrInvalid)
		}
	}
	return nil
}

// IntegerBounds exposes configured bounds to platform adapters.
func (c Constraints) IntegerBounds() (int64, int64, bool) {
	return c.intMin, c.intMax, c.intRange
}

// NumberBounds exposes configured bounds to platform adapters.
func (c Constraints) NumberBounds() (float64, float64, bool) {
	return c.numMin, c.numMax, c.numRange
}

// LengthBounds exposes configured bounds to platform adapters.
func (c Constraints) LengthBounds() (int, int, bool) {
	return c.minLength, c.maxLength, c.length
}
