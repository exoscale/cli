package mcpserver

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/exoscale/cli/pkg/clicmd"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
)

type schemaTestSettings struct{}

func (schemaTestSettings) CmdAliases() []string                  { return nil }
func (schemaTestSettings) CmdShort() string                      { return "" }
func (schemaTestSettings) CmdLong() string                       { return "" }
func (schemaTestSettings) CmdRun(*cobra.Command, []string) error { return nil }

type schemaFixedCmd struct {
	schemaTestSettings `cli-cmd:"-"`
	_                  bool `cli-cmd:"fixed"`

	Name    string             `cli-arg:"#" cli-usage:"NAME"`
	Payload clicmd.BinaryValue `cli-arg:"#" cli-usage:"PAYLOAD"`
	Tag     string             `cli-arg:"?" cli-usage:"TAG"`

	PayloadFile string             `cli-usage:"read the positional payload from a file instead"`
	Expires     time.Duration      `cli-usage:"expiration"`
	Since       time.Time          `cli-usage:"start time"`
	Context     clicmd.BinaryValue `cli-usage:"binary context"`
	Labels      map[string]string  `cli-usage:"labels"`
	Enabled     bool               `cli-usage:"enabled"`
}

func (c *schemaFixedCmd) CmdPreRun(cmd *cobra.Command, args []string) error {
	file, err := cmd.Flags().GetString("payload-file")
	if err != nil {
		return err
	}
	if file != "" && len(args) == 1 {
		args = append(args, "fileb://"+file)
	}
	return clicmd.CliCommandDefaultPreRun(c, cmd, args)
}

type schemaUploadCmd struct {
	schemaTestSettings `cli-cmd:"-"`
	_                  bool `cli-cmd:"upload"`

	Files       []string `cli-arg:"#" cli-usage:"FILE"`
	Destination string   `cli-arg:"#" cli-usage:"DESTINATION"`
}

func (c *schemaUploadCmd) CmdPreRun(cmd *cobra.Command, args []string) error {
	return clicmd.CliCommandDefaultPreRun(c, cmd, args)
}

type schemaItemsCmd struct {
	schemaTestSettings `cli-cmd:"-"`
	_                  bool `cli-cmd:"items"`

	Items []string `cli-arg:"#" cli-usage:"ITEM"`
}

func (c *schemaItemsCmd) CmdPreRun(cmd *cobra.Command, args []string) error {
	return clicmd.CliCommandDefaultPreRun(c, cmd, args)
}

func registeredTestRoot(t *testing.T) (*cobra.Command, *schemaFixedCmd, *schemaUploadCmd) {
	t.Helper()
	root := testRoot()
	fixed := &schemaFixedCmd{Expires: 15 * time.Minute, Enabled: true}
	upload := &schemaUploadCmd{}
	require.NoError(t, clicmd.RegisterCLICommand(root, fixed))
	require.NoError(t, clicmd.RegisterCLICommand(root, upload))
	require.NoError(t, clicmd.RegisterCLICommand(root, &schemaItemsCmd{}))
	return root, fixed, upload
}

func TestRegisteredPositionalSchemas(t *testing.T) {
	root, _, _ := registeredTestRoot(t)
	cs := testSession(t, root, []string{"fixed", "upload", "items", "resource list"}, time.Minute)
	tools, err := cs.ListTools(t.Context(), nil)
	require.NoError(t, err)
	for _, tool := range tools.Tools {
		t.Run(tool.Name, func(t *testing.T) {
			data, err := json.Marshal(tool.InputSchema)
			require.NoError(t, err)
			var schema struct {
				Properties struct {
					Arguments struct {
						Description string `json:"description"`
						PrefixItems []struct {
							Title       string `json:"title"`
							Description string `json:"description"`
						} `json:"prefixItems"`
					} `json:"arguments"`
				} `json:"properties"`
			}
			require.NoError(t, json.Unmarshal(data, &schema))
			arguments := schema.Properties.Arguments
			switch tool.Name {
			case "exo_fixed":
				require.Len(t, arguments.PrefixItems, 3)
				require.Equal(t, "NAME", arguments.PrefixItems[0].Title)
				require.Contains(t, arguments.PrefixItems[0].Description, "required")
				require.Equal(t, "PAYLOAD", arguments.PrefixItems[1].Title)
				require.Equal(t, "TAG", arguments.PrefixItems[2].Title)
				require.Contains(t, arguments.PrefixItems[2].Description, "optional")
			case "exo_upload":
				require.Empty(t, arguments.PrefixItems)
				require.Contains(t, arguments.Description, "FILE (zero or more)")
				require.Contains(t, arguments.Description, "DESTINATION (required, from the end)")
			case "exo_items":
				require.Contains(t, arguments.Description, "ITEM (zero or more)")
			case "exo_resource_list":
				require.Empty(t, arguments.PrefixItems)
				require.Equal(t, "Positional arguments in CLI order: list NAME", arguments.Description)
			default:
				t.Fatalf("unexpected tool %q", tool.Name)
			}
		})
	}
}

func TestRegisteredFlagsRoundTrip(t *testing.T) {
	for _, explicit := range []bool{false, true} {
		t.Run(map[bool]string{false: "defaults", true: "explicit values"}[explicit], func(t *testing.T) {
			root, fixed, _ := registeredTestRoot(t)
			command, err := findCommand(root, []string{"fixed"})
			require.NoError(t, err)
			_, flags, err := commandSchema(root, command)
			require.NoError(t, err)
			input := commandInput{Arguments: []string{"resource", "aGk="}}
			if explicit {
				input.Arguments = append(input.Arguments, "my-tag", "ignored-extra")
				input.Flags = map[string]json.RawMessage{
					"expires": json.RawMessage(`"1h30m"`),
					"since":   json.RawMessage(`"2026-11-30T12:00:00+02:00"`),
					"context": json.RawMessage(`"AP8Q"`),
					"labels":  json.RawMessage(`"env=test,owner=cli"`),
					"enabled": json.RawMessage(`false`),
				}
			}
			args, err := commandArgs([]string{"fixed"}, flags, input)
			require.NoError(t, err)
			root.SetArgs(args)
			require.NoError(t, root.Execute())
			require.Equal(t, "resource", fixed.Name)
			require.Equal(t, clicmd.BinaryValue("hi"), fixed.Payload)
			if explicit {
				require.Equal(t, "my-tag", fixed.Tag)
				require.Equal(t, 90*time.Minute, fixed.Expires)
				require.Equal(t, "2026-11-30T12:00:00+02:00", fixed.Since.Format(time.RFC3339))
				require.Equal(t, clicmd.BinaryValue{0, 255, 16}, fixed.Context)
				require.Equal(t, map[string]string{"env": "test", "owner": "cli"}, fixed.Labels)
				require.False(t, fixed.Enabled)
			} else {
				require.Equal(t, 15*time.Minute, fixed.Expires)
				require.True(t, fixed.Since.IsZero())
				require.True(t, fixed.Enabled)
			}
			quiet, err := root.PersistentFlags().GetBool("quiet")
			require.NoError(t, err)
			require.False(t, quiet, "quiet can suppress command results")
		})
	}
}

func TestRegisteredVariadicRoundTrip(t *testing.T) {
	for _, files := range [][]string{nil, {"a.txt", "b.txt"}} {
		root, _, upload := registeredTestRoot(t)
		args, err := commandArgs([]string{"upload"}, nil, commandInput{Arguments: append(files, "sos://bucket/prefix/")})
		require.NoError(t, err)
		root.SetArgs(args)
		require.NoError(t, root.Execute())
		require.Equal(t, files, upload.Files)
		require.Equal(t, "sos://bucket/prefix/", upload.Destination)
	}
}

func TestConditionalPositionalRequirements(t *testing.T) {
	root, fixed, _ := registeredTestRoot(t)
	file := filepath.Join(t.TempDir(), "payload")
	require.NoError(t, os.WriteFile(file, []byte("from file"), 0o600))
	input := map[string]any{"arguments": []string{"resource"}, "flags": map[string]any{"payload-file": file}}
	cs := testSession(t, root, []string{"fixed"}, time.Minute)
	result, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "exo_fixed", Arguments: input})
	require.NoError(t, err)
	require.False(t, result.IsError)
	command, err := findCommand(root, []string{"fixed"})
	require.NoError(t, err)
	_, flags, err := commandSchema(root, command)
	require.NoError(t, err)
	encoded, err := json.Marshal(file)
	require.NoError(t, err)
	args, err := commandArgs([]string{"fixed"}, flags, commandInput{Arguments: []string{"resource"}, Flags: map[string]json.RawMessage{"payload-file": encoded}})
	require.NoError(t, err)
	root.SetArgs(args)
	require.NoError(t, root.Execute())
	require.Equal(t, clicmd.BinaryValue("from file"), fixed.Payload)
}
