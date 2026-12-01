package mcp

import (
	exocmd "github.com/exoscale/cli/cmd"
	"github.com/spf13/cobra"
)

var Cmd = &cobra.Command{
	Use:   "mcp",
	Short: "Expose selected CLI commands through MCP",
}

func init() {
	exocmd.RootCmd.AddCommand(Cmd)
}
