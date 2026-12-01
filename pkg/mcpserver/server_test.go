package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/require"
)

func testRoot() *cobra.Command {
	root := &cobra.Command{Use: "exo"}
	root.PersistentFlags().String("config", "", "configuration file")
	root.PersistentFlags().String("use-account", "", "account")
	root.PersistentFlags().String("output-format", "table", "format")
	root.PersistentFlags().Bool("quiet", false, "quiet")
	group := &cobra.Command{Use: "resource"}
	group.PersistentFlags().String("zone", "", "zone")
	root.AddCommand(group)
	for _, verb := range []string{"create", "list", "update", "delete"} {
		command := &cobra.Command{Use: verb + " NAME", Aliases: []string{verb[:1]}, Run: func(*cobra.Command, []string) {}}
		command.Flags().Bool("force", false, "confirm")
		command.Flags().Int64("count", 0, "count")
		command.Flags().StringSlice("label", nil, "labels")
		command.Flags().StringArray("item", nil, "items")
		command.Flags().String("hidden", "", "hidden")
		_ = command.Flags().MarkHidden("hidden")
		group.AddCommand(command)
	}
	root.AddCommand(&cobra.Command{Use: "hidden", Hidden: true, Run: func(*cobra.Command, []string) {}})
	return root
}

func TestNewRejectsInvalidPermissions(t *testing.T) {
	for _, path := range []string{"", "missing", "resource", "resource c", "resource create extra", "hidden", "config show", "mcp serve"} {
		t.Run(path, func(t *testing.T) {
			_, err := New(testRoot(), []string{path}, "unused", nil, time.Minute, "test")
			require.Error(t, err)
		})
	}
	_, err := New(testRoot(), nil, "unused", nil, time.Minute, "test")
	require.ErrorContains(t, err, "--allow-command")
	_, err = New(testRoot(), []string{"resource create", "resource create"}, "unused", nil, time.Minute, "test")
	require.ErrorContains(t, err, "duplicate")
	_, err = New(testRoot(), []string{"resource create"}, "unused", nil, 0, "test")
	require.ErrorContains(t, err, "--call-timeout")
}

func testSession(t *testing.T, root *cobra.Command, allowed []string, timeout time.Duration) *mcp.ClientSession {
	t.Helper()
	t.Setenv("GO_WANT_MCP_HELPER", "1")
	t.Setenv("EXOSCALE_TRACE", "must-not-reach-tool-output")
	executable, err := os.Executable()
	require.NoError(t, err)
	server, err := New(root, allowed, executable, []string{"-test.run=^TestMCPHelperProcess$", "--", "--use-account=pinned"}, timeout, "test")
	require.NoError(t, err)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	ss, err := server.Connect(t.Context(), serverTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = ss.Close() })
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "test"}, nil)
	cs, err := client.Connect(t.Context(), clientTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func TestCRUDPermissionsAndIsolation(t *testing.T) {
	cs := testSession(t, testRoot(), []string{"resource create", "resource list", "resource update", "resource delete"}, time.Minute)
	tools, err := cs.ListTools(t.Context(), nil)
	require.NoError(t, err)
	require.Len(t, tools.Tools, 4)
	for _, verb := range []string{"create", "list", "update", "delete"} {
		result, err := cs.CallTool(t.Context(), &mcp.CallToolParams{
			Name: "exo_resource_" + verb,
			Arguments: map[string]any{
				"arguments": []string{"--config=untrusted", "delete", "$(not-a-shell)"},
				"flags":     map[string]any{"force": true, "zone": "ch-gva-2"},
			},
		})
		require.NoError(t, err)
		require.False(t, result.IsError, "%+v", result.Content)
		data, err := json.Marshal(result.StructuredContent)
		require.NoError(t, err)
		require.Contains(t, string(data), `"large":9007199254740993`)
		var output struct {
			Result struct {
				Args  []string `json:"args"`
				Trace string   `json:"trace"`
			} `json:"result"`
		}
		require.NoError(t, json.Unmarshal(data, &output))
		require.Equal(t, []string{"--use-account=pinned", "resource", verb, "--output-format=json", "--force=true", "--zone=ch-gva-2", "--", "--config=untrusted", "delete", "$(not-a-shell)"}, output.Result.Args)
		require.Empty(t, output.Result.Trace)
	}
}

func TestDeniedToolsAndFlags(t *testing.T) {
	cs := testSession(t, testRoot(), []string{"resource list"}, time.Minute)
	_, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "exo_resource_delete", Arguments: map[string]any{}})
	require.ErrorContains(t, err, "unknown tool")
	for _, input := range []any{
		map[string]any{"flags": map[string]any{"config": "untrusted"}},
		map[string]any{"flags": map[string]any{"use-account": "untrusted"}},
		map[string]any{"flags": map[string]any{"hidden": "untrusted"}},
		map[string]any{"flags": map[string]any{"force": "true"}},
		map[string]any{"flags": map[string]any{"force": nil}},
		map[string]any{"flags": map[string]any{"count": 1.5}},
		map[string]any{"flags": map[string]any{"item": []string{}}},
		map[string]any{"command": "resource delete"},
	} {
		result, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "exo_resource_list", Arguments: input})
		require.NoError(t, err)
		require.True(t, result.IsError, "accepted invalid input: %+v", input)
	}
}

func TestRepeatedFlags(t *testing.T) {
	for _, values := range [][]string{{}, {""}, {"one,two", "three\nfour", `five"six`}} {
		root := testRoot()
		command, err := findCommand(root, []string{"resource", "create"})
		require.NoError(t, err)
		_, flags, err := commandSchema(root, command)
		require.NoError(t, err)
		encoded, err := json.Marshal(values)
		require.NoError(t, err)
		args, err := commandArgs([]string{"resource", "create"}, flags, commandInput{Flags: map[string]json.RawMessage{"label": encoded}})
		require.NoError(t, err)
		parsed := pflag.NewFlagSet("test", pflag.ContinueOnError)
		var labels []string
		parsed.StringSliceVar(&labels, "label", nil, "labels")
		require.NoError(t, parsed.Parse(args[3:len(args)-1]))
		require.Equal(t, values, labels)
	}
	root := testRoot()
	command, err := findCommand(root, []string{"resource", "create"})
	require.NoError(t, err)
	_, flags, err := commandSchema(root, command)
	require.NoError(t, err)
	args, err := commandArgs([]string{"resource", "create"}, flags, commandInput{Flags: map[string]json.RawMessage{"item": json.RawMessage(`["a,b","c"]`), "count": json.RawMessage(`9007199254740993`)}})
	require.NoError(t, err)
	require.Contains(t, args, "--count=9007199254740993")
	require.Contains(t, args, "--item=a,b")
	require.Contains(t, args, "--item=c")
}

func TestToolErrorsDoNotStopServer(t *testing.T) {
	cs := testSession(t, testRoot(), []string{"resource create"}, 2*time.Second)
	for _, argument := range []string{"fail", "wait"} {
		result, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "exo_resource_create", Arguments: commandInput{Arguments: []string{argument}}})
		require.NoError(t, err)
		require.True(t, result.IsError)
	}
	result, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "exo_resource_create", Arguments: commandInput{Arguments: []string{"ok"}}})
	require.NoError(t, err)
	require.False(t, result.IsError)
}

func TestBoundedOutput(t *testing.T) {
	var output boundedBuffer
	size := maxOutputBytes + 100
	n, err := io.Copy(&output, strings.NewReader(strings.Repeat("x", size)))
	require.NoError(t, err)
	require.EqualValues(t, size, n)
	require.Equal(t, maxOutputBytes, output.buffer.Len())
	require.True(t, output.truncated)
	_, err = output.Write([]byte("more"))
	require.NoError(t, err)
	require.Equal(t, maxOutputBytes, output.buffer.Len())
}

func TestMCPHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_MCP_HELPER") != "1" {
		return
	}
	args := os.Args[slices.Index(os.Args, "--")+1:]
	if slices.Contains(args, "fail") {
		fmt.Fprintln(os.Stderr, "expected command failure")
		os.Exit(1)
	}
	if slices.Contains(args, "wait") {
		if args[0] == "wait" && len(args) == 2 {
			if err := os.WriteFile(args[1], []byte("ready"), 0o600); err != nil {
				os.Exit(1)
			}
		}
		time.Sleep(time.Minute)
	}
	if err := json.NewEncoder(os.Stdout).Encode(map[string]any{"args": args, "trace": os.Getenv("EXOSCALE_TRACE"), "large": json.Number("9007199254740993")}); err != nil {
		os.Exit(1)
	}
	os.Exit(0)
}

func TestCancelledCall(t *testing.T) {
	t.Setenv("GO_WANT_MCP_HELPER", "1")
	executable, err := os.Executable()
	require.NoError(t, err)
	ready := filepath.Join(t.TempDir(), "ready")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	finished := make(chan error, 1)
	go func() {
		_, err := run(ctx, executable, []string{"-test.run=^TestMCPHelperProcess$", "--", "wait", ready}, 5*time.Second)
		finished <- err
	}()
	require.Eventually(t, func() bool {
		_, err := os.Stat(ready)
		return err == nil
	}, 3*time.Second, 10*time.Millisecond)
	cancel()
	select {
	case err := <-finished:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(3 * time.Second):
		t.Fatal("cancelled child did not exit")
	}
}
