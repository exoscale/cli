package clicmd

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"
)

const positionalArgumentsAnnotation = "exo:positional-arguments"

// PositionalArgument retains the argument declaration used by the CLI parser.
type PositionalArgument struct {
	Label    string `json:"label"`
	Required bool   `json:"required"`
	Variadic bool   `json:"variadic"`
}

// PositionalArguments returns nil for commands not built by RegisterCLICommand.
func PositionalArguments(cmd *cobra.Command) ([]PositionalArgument, error) {
	encoded, ok := cmd.Annotations[positionalArgumentsAnnotation]
	if !ok {
		return nil, nil
	}
	var arguments []PositionalArgument
	if err := json.Unmarshal([]byte(encoded), &arguments); err != nil {
		return nil, fmt.Errorf("invalid positional argument metadata for %q: %w", cmd.CommandPath(), err)
	}
	return arguments, nil
}
