package main

import "strings"

// completionCandidates is pure metadata discovery. Words contain arguments
// before the cursor and the current prefix, not the binary.
func completionCandidates(words []string) []string {
	if len(words) == 0 || len(words) > 256 {
		return nil
	}
	for _, word := range words {
		if len(word) > 4096 {
			return nil
		}
	}
	prefix := words[len(words)-1]
	prior := words[:len(words)-1]
	commands := catalog().Commands
	match := func(names []string) []string {
		var result []string
		for _, name := range names {
			if strings.HasPrefix(name, prefix) {
				result = append(result, name)
			}
		}
		return result
	}
	rootNames := func() []string {
		names := []string{}
		for _, command := range commands {
			names = append(names, command.Name)
		}
		return names
	}
	if len(prior) == 0 {
		return match(append([]string{"help"}, rootNames()...))
	}
	help := prior[0] == "help"
	if help {
		prior = prior[1:]
		if len(prior) == 0 {
			return match(rootNames())
		}
	}
	var selected *commandDescription
	for i := range commands {
		if commands[i].Name == prior[0] {
			selected = &commands[i]
			break
		}
	}
	if selected == nil {
		return nil
	}
	prior = prior[1:]
	if len(selected.Children) != 0 {
		if len(prior) == 0 {
			return match(childNames(*selected))
		}
		var child *commandDescription
		for i := range selected.Children {
			if selected.Children[i].Name == prior[0] {
				child = &selected.Children[i]
				break
			}
		}
		if child == nil {
			return nil
		}
		selected = child
		prior = prior[1:]
	}
	if help {
		return nil
	}
	options := []string{"--help"}
	types := map[string]string{}
	for _, f := range selected.Flags {
		options = append(options, "--"+f.Name)
		types[f.Name] = f.Type
	}
	needValue := false
	for _, word := range prior {
		if needValue {
			needValue = false
			continue
		}
		if word == "--" || word == "-" || !strings.HasPrefix(word, "-") {
			return nil
		}
		name, _, inline := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(word, "-"), "-"), "=")
		kind, known := types[name]
		if !known {
			return nil
		}
		needValue = kind != "bool" && !inline
	}
	if needValue || strings.Contains(prefix, "=") {
		return nil
	}
	return match(options)
}
