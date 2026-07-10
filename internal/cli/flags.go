package cli

import (
	"flag"
	"strings"
)

// parseFlags parses args with fs, accepting flags before or after positional
// arguments (stdlib flag stops at the first positional; users naturally type
// `vectl test hi-five --dry-run`).
func parseFlags(fs *flag.FlagSet, args []string) error {
	var flags, positional []string
	i := 0
	for i < len(args) {
		a := args[i]
		if strings.HasPrefix(a, "-") && a != "-" && a != "--" {
			flags = append(flags, a)
			// A flag defined as non-bool consumes the next arg as its value
			// unless given as --flag=value.
			if !strings.Contains(a, "=") {
				name := strings.TrimLeft(a, "-")
				if f := fs.Lookup(name); f != nil {
					if bf, ok := f.Value.(interface{ IsBoolFlag() bool }); !ok || !bf.IsBoolFlag() {
						if i+1 < len(args) {
							i++
							flags = append(flags, args[i])
						}
					}
				}
			}
		} else {
			positional = append(positional, a)
		}
		i++
	}
	return fs.Parse(append(flags, positional...))
}
