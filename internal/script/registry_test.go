package script

import "github.com/rnocx/irkki/internal/command"

func commandRegistryNames() []string {
	var out []string
	for _, s := range command.Registry {
		out = append(out, s.Name)
		out = append(out, s.Aliases...)
	}
	return out
}
