package main

import (
	"errors"
	"fmt"
)

// tag::main[]
func main() {
	target := errors.New("not found")
	wrapped := fmt.Errorf("lookup: %w", target)
	fmt.Println(errors.Is(wrapped, target))
}

// end::main[]
