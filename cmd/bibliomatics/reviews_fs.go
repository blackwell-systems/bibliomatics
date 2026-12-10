package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/blackwell-systems/bibliomatics/internal/config"
	"github.com/blackwell-systems/bibliomatics/internal/execution"
	"github.com/blackwell-systems/bibliomatics/internal/validation"
	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

// dependencyInputs reads the derived-asset rules, example scope and example
// registry from a book configuration, when one is given.
func dependencyInputs(root workspace.Root, configPath string) (validation.DependencyInputs, error) {
	var in validation.DependencyInputs
	if configPath == "" {
		return in, nil
	}
	full, err := root.Resolve("", configPath)
	if err != nil {
		return in, err
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return in, err
	}
	c, _, err := config.Decode(data)
	if err != nil {
		return in, err
	}
	in.DerivedAssets, in.ExampleScope = c.DerivedAssets, c.ExampleScope
	if c.Examples != "" {
		p, err := root.Resolve("", c.Examples)
		if err != nil {
			return in, err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return in, err
		}
		if err = jsonUnmarshalStrict(b, &in.Examples); err != nil {
			return in, err
		}
	}
	return in, nil
}

func jsonUnmarshalStrict(b []byte, v *[]execution.Example) error {
	if err := json.Unmarshal(b, v); err != nil {
		return err
	}
	if *v == nil {
		return fmt.Errorf("example registry must contain a row array")
	}
	return nil
}
