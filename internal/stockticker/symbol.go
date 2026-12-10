package stockticker

import (
	"errors"
	"regexp"
	"strings"
)

var (
	ErrInvalidSymbol = errors.New("the symbol must be 1 to 10 letters or digits, with up to 2 suffixes of 1 to 5 letters or digits, each after a dot or a hyphen")

	symbolPattern = regexp.MustCompile(`^[A-Z0-9]{1,10}([.-][A-Z0-9]{1,5}){0,2}$`)
)

type Symbol struct {
	value string
}

func ParseSymbol(input string) (Symbol, error) {
	normalized := strings.ToUpper(strings.TrimSpace(input))
	if !symbolPattern.MatchString(normalized) {
		return Symbol{}, ErrInvalidSymbol
	}

	return Symbol{value: normalized}, nil
}

func (symbol Symbol) String() string {
	return symbol.value
}
