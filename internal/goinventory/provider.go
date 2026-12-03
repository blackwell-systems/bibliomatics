// Package goinventory extracts declarations from the installed Go toolchain.
// The generic inventory model does not depend on this provider.
package goinventory

import (
	"context"
	"encoding/json"
	"fmt"
	"go/importer"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"sort"
	"strings"

	"github.com/blackwell-systems/technical-book-toolkit/internal/inventory"
)

type listedPackage struct {
	ImportPath string
	Standard   bool
	Export     string
}

func command(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Env = append(os.Environ(), "GO111MODULE=off", "GOWORK=off", "GOTOOLCHAIN=local", "GOFLAGS=", "GOPROXY=off", "GOSUMDB=off", "CGO_ENABLED=0")
	return cmd
}

// Generate inventories explicit standard-library packages for the effective
// Go target, with cgo disabled. It never expands wildcard package patterns.
func Generate(ctx context.Context, packages []string) (inventory.Inventory, error) {
	var result inventory.Inventory
	if len(packages) == 0 {
		return result, fmt.Errorf("at least one standard package required")
	}
	requested := map[string]bool{}
	for _, p := range packages {
		if p == "" || strings.HasPrefix(p, "-") || strings.ContainsAny(p, "\\ :@*?\r\n\t") ||
			strings.Contains(p, "...") || p == "std" || p == "all" || p == "cmd" || p == "builtin" ||
			strings.HasPrefix(p, "cmd/") || requested[p] {
			return result, fmt.Errorf("invalid or duplicate explicit package %q", p)
		}
		requested[p] = true
	}
	data, err := command(ctx, "env", "-json", "GOVERSION", "GOOS", "GOARCH", "GOAMD64", "GOARM64", "GOARM", "GO386", "GOMIPS", "GOMIPS64", "GOPPC64", "GORISCV64", "GOWASM", "GOEXPERIMENT").Output()
	if err != nil {
		return result, fmt.Errorf("go env: %w", err)
	}
	var env map[string]string
	if err = json.Unmarshal(data, &env); err != nil {
		return result, err
	}
	if env["GOVERSION"] == "" || env["GOOS"] == "" || env["GOARCH"] == "" {
		return result, fmt.Errorf("incomplete Go toolchain identity")
	}
	target := env["GOOS"] + "/" + env["GOARCH"] + ";cgo=0"
	keys := []string{"GO386", "GOAMD64", "GOARM", "GOARM64", "GOEXPERIMENT", "GOMIPS", "GOMIPS64", "GOPPC64", "GORISCV64", "GOWASM"}
	for _, k := range keys {
		if env[k] != "" {
			target += ";" + k + "=" + env[k]
		}
	}
	args := append([]string{"list", "-deps", "-export", "-json=ImportPath,Standard,Export"}, packages...)
	cmd := command(ctx, args...)
	output, err := cmd.Output()
	if err != nil {
		if e, ok := err.(*exec.ExitError); ok {
			return result, fmt.Errorf("go list: %w: %s", err, e.Stderr)
		}
		return result, err
	}
	dec := json.NewDecoder(strings.NewReader(string(output)))
	exports := map[string]string{}
	found := map[string]bool{}
	for {
		var p listedPackage
		err = dec.Decode(&p)
		if err == io.EOF {
			break
		}
		if err != nil {
			return result, err
		}
		if !p.Standard {
			return result, fmt.Errorf("non-standard package in provider graph: %s", p.ImportPath)
		}
		exports[p.ImportPath] = p.Export
		if requested[p.ImportPath] {
			found[p.ImportPath] = true
		}
	}
	imp := importer.ForCompiler(token.NewFileSet(), "gc", func(name string) (io.ReadCloser, error) {
		file := exports[name]
		if file == "" {
			return nil, fmt.Errorf("no export data for %s", name)
		}
		return os.Open(file)
	})
	ordered := append([]string(nil), packages...)
	sort.Strings(ordered)
	// Scope includes the selection so a subset cannot be confused with all std.
	result = inventory.Inventory{SchemaVersion: 1, Scope: inventory.Scope{
		Language: "go", Library: "stdlib:" + strings.Join(ordered, ","), Version: env["GOVERSION"], Target: target,
	}, Provider: "booktool-go-export-v1", Symbols: []inventory.Symbol{}}
	for _, name := range ordered {
		if !found[name] {
			return result, fmt.Errorf("standard package not found: %s", name)
		}
		pkg, err := imp.Import(name)
		if err != nil {
			return result, fmt.Errorf("import %s: %w", name, err)
		}
		result.Symbols = append(result.Symbols, declarations(pkg)...)
	}
	sort.Slice(result.Symbols, func(i, j int) bool { return result.Symbols[i].ID < result.Symbols[j].ID })
	return result, result.Validate()
}

func declarations(pkg *types.Package) []inventory.Symbol {
	out := []inventory.Symbol{{ID: "package:" + pkg.Path(), Kind: "package", Name: pkg.Name(), Signature: "package " + pkg.Name()}}
	qualify := func(p *types.Package) string { return p.Path() }
	add := func(id, kind string, obj types.Object) {
		if !obj.Exported() {
			return
		}
		signature := types.ObjectString(obj, qualify)
		if c, ok := obj.(*types.Const); ok {
			signature += " = " + c.Val().ExactString()
		}
		out = append(out, inventory.Symbol{ID: id, Kind: kind, Name: obj.Name(), Signature: signature})
	}
	for _, name := range pkg.Scope().Names() {
		obj := pkg.Scope().Lookup(name)
		if !obj.Exported() {
			continue
		}
		id := pkg.Path() + "." + name
		switch obj := obj.(type) {
		case *types.Const:
			add(id, "constant", obj)
		case *types.Var:
			add(id, "variable", obj)
		case *types.Func:
			add(id, "function", obj)
		case *types.TypeName:
			add(id, "type", obj)
			named, ok := obj.Type().(*types.Named)
			if !ok || obj.IsAlias() {
				continue
			}
			for i := 0; i < named.NumMethods(); i++ {
				m := named.Method(i)
				add(id+"."+m.Name(), "method", m)
			}
			switch t := named.Underlying().(type) {
			case *types.Struct:
				for i := 0; i < t.NumFields(); i++ {
					f := t.Field(i)
					add(id+"."+f.Name(), "field", f)
				}
			case *types.Interface:
				for i := 0; i < t.NumExplicitMethods(); i++ {
					m := t.ExplicitMethod(i)
					add(id+"."+m.Name(), "method", m)
				}
			}
		}
	}
	return out
}
