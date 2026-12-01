package mcpserver

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/exoscale/cli/pkg/clicmd"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

type commandInput struct {
	Arguments []string                   `json:"arguments,omitempty"`
	Flags     map[string]json.RawMessage `json:"flags,omitempty"`
}

type commandOutput struct {
	Result    any    `json:"result"`
	Stderr    string `json:"stderr,omitempty"`
	Truncated bool   `json:"truncated,omitempty"`
}

// New exposes only the exact command paths selected by the server operator.
func New(root *cobra.Command, allowed []string, executable string, flags []string, timeout time.Duration, version string) (*mcp.Server, error) {
	if len(allowed) == 0 {
		return nil, fmt.Errorf("at least one --allow-command is required")
	}
	if timeout <= 0 {
		return nil, fmt.Errorf("--call-timeout must be a positive duration")
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "exoscale-cli", Version: version}, &mcp.ServerOptions{
		Instructions: "Only explicitly allowed CLI commands are available. Commands run non-interactively. Pass force=true explicitly for commands that require confirmation. Cancellation does not roll back cloud operations. Do not retry mutations without checking their result.",
	})
	seen := make(map[string]bool)
	for _, path := range allowed {
		parts := strings.Fields(path)
		command, err := findCommand(root, parts)
		if err != nil {
			return nil, fmt.Errorf("--allow-command %q: %w", path, err)
		}
		name := "exo_" + strings.Join(parts, "_")
		if seen[name] || len(name) > 128 {
			return nil, fmt.Errorf("--allow-command %q: duplicate or overlong tool name %q", path, name)
		}
		seen[name] = true
		schema, commandFlags, err := commandSchema(root, command)
		if err != nil {
			return nil, err
		}
		mcp.AddTool(server, &mcp.Tool{
			Name:        name,
			Description: strings.TrimSpace(command.Short + "\nUsage: " + command.UseLine() + "\n" + command.Long),
			InputSchema: schema,
		}, func(ctx context.Context, _ *mcp.CallToolRequest, input commandInput) (*mcp.CallToolResult, commandOutput, error) {
			args, err := commandArgs(parts, commandFlags, input)
			if err != nil {
				return nil, commandOutput{}, err
			}
			output, err := run(ctx, executable, append(slices.Clone(flags), args...), timeout)
			return nil, output, err
		})
	}
	return server, nil
}

func findCommand(root *cobra.Command, parts []string) (*cobra.Command, error) {
	if len(parts) == 0 || parts[0] == "mcp" || parts[0] == "config" {
		return nil, fmt.Errorf("select a public resource command, not config or mcp")
	}
	command := root
	for _, part := range parts {
		var next *cobra.Command
		for _, child := range command.Commands() {
			if child.Name() == part && !child.Hidden {
				next = child
				break
			}
		}
		if next == nil {
			return nil, fmt.Errorf("unknown or hidden command %q (aliases are not accepted)", part)
		}
		command = next
	}
	if !command.Runnable() || command.HasSubCommands() || command.DisableFlagParsing {
		return nil, fmt.Errorf("select a runnable leaf command with standard flag parsing")
	}
	return command, nil
}

func commandSchema(root, command *cobra.Command) (map[string]any, map[string]*pflag.Flag, error) {
	arguments, err := positionalSchema(command)
	if err != nil {
		return nil, nil, err
	}
	properties := make(map[string]any)
	flags := make(map[string]*pflag.Flag)
	for _, set := range []*pflag.FlagSet{command.LocalFlags(), command.InheritedFlags()} {
		set.VisitAll(func(flag *pflag.Flag) {
			if root.PersistentFlags().Lookup(flag.Name) != nil || flag.Hidden || flag.Deprecated != "" || flag.Name == "help" {
				return
			}
			schema := map[string]any{"type": "string", "description": flag.Usage}
			switch flag.Value.Type() {
			case "bool":
				schema["type"] = "boolean"
			case "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64":
				schema["type"] = "integer"
			case "float32", "float64":
				schema["type"] = "number"
			case "stringSlice", "stringArray":
				schema["type"] = "array"
				schema["items"] = map[string]any{"type": "string"}
				if flag.Value.Type() == "stringArray" {
					schema["minItems"] = 1
				}
			}
			properties[flag.Name] = schema
			flags[flag.Name] = flag
		})
	}
	return map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]any{
			"arguments": arguments,
			"flags":     map[string]any{"type": "object", "properties": properties, "additionalProperties": false},
		},
	}, flags, nil
}

func positionalSchema(command *cobra.Command) (map[string]any, error) {
	schema := map[string]any{
		"type": "array", "items": map[string]any{"type": "string"},
		"description": "Positional arguments in CLI order: " + command.Use,
	}
	arguments, err := clicmd.PositionalArguments(command)
	if err != nil || arguments == nil {
		return schema, err
	}
	var descriptions []string
	var prefix []any
	afterList := false
	for _, argument := range arguments {
		kind := "required"
		switch {
		case argument.Variadic:
			kind = "zero or more"
			afterList = true
		case afterList:
			kind = "required, from the end"
		case !argument.Required:
			kind = "optional"
		}
		description := argument.Label + " (" + kind + ")"
		descriptions = append(descriptions, description)
		if !afterList {
			prefix = append(prefix, map[string]any{"type": "string", "title": argument.Label, "description": description})
		}
	}
	if len(descriptions) == 0 {
		schema["description"] = "No positional arguments"
	} else {
		schema["description"] = "Positional arguments in CLI order: " + strings.Join(descriptions, ", ")
	}
	if len(prefix) > 0 {
		schema["prefixItems"] = prefix
	}
	// Pre-run hooks can supply missing arguments, so tags aren't arity limits.
	return schema, nil
}

func commandArgs(path []string, flags map[string]*pflag.Flag, input commandInput) ([]string, error) {
	args := append(slices.Clone(path), "--output-format=json")
	for _, name := range slices.Sorted(maps.Keys(input.Flags)) {
		flag, ok := flags[name]
		if !ok {
			return nil, fmt.Errorf("flag --%s is not allowed", name)
		}
		value := input.Flags[name]
		switch flag.Value.Type() {
		case "stringSlice", "stringArray":
			var values []string
			if err := json.Unmarshal(value, &values); err != nil {
				return nil, fmt.Errorf("flag --%s: %w", name, err)
			}
			if flag.Value.Type() == "stringSlice" {
				var record bytes.Buffer
				writer := csv.NewWriter(&record)
				if err := writer.Write(values); err != nil {
					return nil, err
				}
				writer.Flush()
				text := strings.TrimSuffix(record.String(), "\n")
				if len(values) == 1 && values[0] == "" {
					text = `""`
				}
				args = append(args, "--"+name+"="+text)
			} else {
				for _, v := range values {
					args = append(args, "--"+name+"="+v)
				}
			}
		default:
			text := string(value)
			if len(value) > 0 && value[0] == '"' {
				if err := json.Unmarshal(value, &text); err != nil {
					return nil, err
				}
			}
			args = append(args, "--"+name+"="+text)
		}
	}
	// Never let positional arguments become flags or choose another command.
	args = append(args, "--")
	return append(args, input.Arguments...), nil
}

func run(ctx context.Context, executable string, args []string, timeout time.Duration) (commandOutput, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	command := exec.CommandContext(ctx, executable, args...)
	// HTTP traces can contain credentials. Never return them as tool output.
	command.Env = slices.DeleteFunc(os.Environ(), func(env string) bool { return strings.HasPrefix(env, "EXOSCALE_TRACE=") })
	command.WaitDelay = time.Second
	var stdout, stderr boundedBuffer
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Run(); err != nil {
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		return commandOutput{}, fmt.Errorf("command failed: %w\n%s%s", err, stdout.buffer.String(), stderr.buffer.String())
	}
	var result any = stdout.buffer.String()
	if json.Valid(stdout.buffer.Bytes()) {
		result = json.RawMessage(stdout.buffer.Bytes())
	}
	return commandOutput{Result: result, Stderr: stderr.buffer.String(), Truncated: stdout.truncated || stderr.truncated}, nil
}

const maxOutputBytes = 1 << 20

type boundedBuffer struct {
	buffer    bytes.Buffer
	truncated bool
}

func (b *boundedBuffer) Write(p []byte) (int, error) {
	n := len(p)
	remaining := maxOutputBytes - b.buffer.Len()
	if n > remaining {
		p = p[:remaining]
		b.truncated = true
	}
	_, err := b.buffer.Write(p)
	return n, err
}
