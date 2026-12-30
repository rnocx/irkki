//go:build noweb

package command

import "slices"

func init() {
	Registry = slices.DeleteFunc(slices.Clone(allCommands), func(s Spec) bool { return s.Name == "/web" || s.Name == "/relay" })
}
