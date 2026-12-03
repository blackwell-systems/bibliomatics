package persistence

import (
	"errors"
	"strings"
	"testing"
)

func TestGenerationContract(t *testing.T) {
	cfg := strings.Repeat("a", 64)
	input := []byte("opaque canonical generation")
	first, err := NewGeneration(1, cfg, input)
	if err != nil {
		t.Fatal(err)
	}
	input[0] = 'X'
	if err := first.Validate(); err != nil {
		t.Fatal("input was aliased", err)
	}
	second, err := NewGeneration(2, cfg, []byte("next"))
	if err != nil {
		t.Fatal(err)
	}
	if ValidateSuccessor(Identity{}, first) != nil || ValidateSuccessor(first.Identity, second) != nil {
		t.Fatal("valid successor refused")
	}
	if err := ValidateSuccessor(Identity{}, second); !errors.Is(err, ErrConflict) {
		t.Fatal("noninitial generation accepted", err)
	}
	if Resolve(first.Identity, second, first.Identity) != Refused ||
		Resolve(first.Identity, second, second.Identity) != Committed ||
		Resolve(first.Identity, second, Identity{}) != Unknown {
		t.Fatal("incorrect resolution")
	}
	second.Bytes[0] = 'X'
	if err := second.Validate(); !errors.Is(err, ErrInvalid) {
		t.Fatal("corrupt payload accepted", err)
	}
}
