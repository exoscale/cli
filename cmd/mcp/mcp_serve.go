package mcp

import (
	"fmt"
	"os"
	"time"

	exocmd "github.com/exoscale/cli/cmd"
	"github.com/exoscale/cli/pkg/clicmd"
	"github.com/exoscale/cli/pkg/globalstate"
	"github.com/exoscale/cli/pkg/mcpserver"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"
)

type mcpServeCmd struct {
	clicmd.CliCommandSettings `cli-cmd:"-"`

	_ bool `cli-cmd:"serve"`

	AllowCommand []string      `cli-usage:"exact command path to expose, repeat for each command (e.g. 'compute instance list')"`
	CallTimeout  time.Duration `cli-usage:"maximum duration of each tool call"`
}

func (c *mcpServeCmd) CmdAliases() []string { return nil }
func (c *mcpServeCmd) CmdShort() string     { return "Run an MCP server over stdin/stdout" }
func (c *mcpServeCmd) CmdLong() string {
	return `Expose explicitly allowed commands as MCP tools over stdin/stdout.
No commands are exposed unless selected with --allow-command. Use exact,
canonical command paths, without 'exo'. Create, read, update and delete
commands can all be enabled independently.

Tools cannot override global flags such as --config or --use-account.
Set these when starting the server. Exoscale IAM permissions still apply.
Commands run non-interactively. Pass the force flag explicitly where needed.
Only allow commands whose arguments and local file access you trust.`
}

func (c *mcpServeCmd) CmdPreRun(cmd *cobra.Command, args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("unexpected arguments, select tools with --allow-command")
	}
	return clicmd.CliCommandDefaultPreRun(c, cmd, args)
}

func (c *mcpServeCmd) CmdRun(_ *cobra.Command, _ []string) error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}

	var flags []string
	for _, name := range []string{"config", "use-account", "timeout", "quiet"} {
		flag := exocmd.RootCmd.PersistentFlags().Lookup(name)
		if flag.Changed {
			flags = append(flags, "--"+name+"="+flag.Value.String())
		}
	}
	server, err := mcpserver.New(exocmd.RootCmd, c.AllowCommand, executable, flags, c.CallTimeout, globalstate.GitVersion)
	if err != nil {
		return err
	}
	return server.Run(exocmd.GContext, &mcp.StdioTransport{})
}

func init() {
	cobra.CheckErr(clicmd.RegisterCLICommand(Cmd, &mcpServeCmd{
		CliCommandSettings: clicmd.DefaultCLICmdSettings(),
		CallTimeout:        5 * time.Minute,
	}))
}
