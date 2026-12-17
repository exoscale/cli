package security_group

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	exocmd "github.com/exoscale/cli/cmd"
	"github.com/exoscale/cli/pkg/account"
	"github.com/exoscale/cli/pkg/clicmd"
	"github.com/exoscale/cli/pkg/globalstate"
	"github.com/exoscale/cli/pkg/output"
	"github.com/exoscale/cli/utils"
	v3 "github.com/exoscale/egoscale/v3"
)

type securityGroupUpdateCmd struct {
	clicmd.CliCommandSettings `cli-cmd:"-"`

	_ bool `cli-cmd:"update"`

	SecurityGroup string `cli-arg:"#" cli-usage:"NAME|ID"`

	Name        string            `cli-usage:"Security Group name"`
	Description string            `cli-usage:"Security Group description"`
	Labels      map[string]string `cli-flag:"label" cli-usage:"Security Group label (format: key=value)"`
}

func (c *securityGroupUpdateCmd) CmdAliases() []string { return clicmd.GUpdateAlias }

func (c *securityGroupUpdateCmd) CmdShort() string {
	return "Update a Security Group"
}

func (c *securityGroupUpdateCmd) CmdLong() string {
	return fmt.Sprintf(`This command updates a Compute instance Security Group name, description and/or labels.

Supported output template annotations: %s`,
		strings.Join(output.TemplateAnnotations(&securityGroupShowOutput{}), ", "))
}

func (c *securityGroupUpdateCmd) CmdPreRun(cmd *cobra.Command, args []string) error {
	if err := clicmd.CliCommandDefaultPreRun(c, cmd, args); err != nil {
		return err
	}

	if !cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.Name)) &&
		!cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.Description)) &&
		!cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.Labels)) {
		clicmd.CmdExitOnUsageError(cmd, "either --name, --description or --label is required")
	}

	// TODO: remove this validation once the spec marks these fields as nullable
	// and egoscale can send empty values, instead of dropping them via omitempty.
	if cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.Name)) && c.Name == "" {
		clicmd.CmdExitOnUsageError(cmd, "--name must not be empty")
	}
	if cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.Description)) && c.Description == "" {
		clicmd.CmdExitOnUsageError(cmd, "clearing the description is not supported yet")
	}
	if cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.Labels)) {
		if v, ok := c.Labels[""]; ok && v == "" {
			clicmd.CmdExitOnUsageError(cmd, "clearing the labels is not supported yet")
		}
	}

	return nil
}

func (c *securityGroupUpdateCmd) CmdRun(cmd *cobra.Command, _ []string) error {
	ctx := exocmd.GContext
	client, err := exocmd.SwitchClientZoneV3(ctx, globalstate.EgoscaleV3Client, v3.ZoneName(account.CurrentAccount.DefaultZone))
	if err != nil {
		return err
	}

	securityGroups, err := client.ListSecurityGroups(ctx)
	if err != nil {
		return err
	}

	securityGroup, err := securityGroups.FindSecurityGroup(c.SecurityGroup)
	if err != nil {
		return err
	}

	request := v3.UpdateSecurityGroupRequest{
		Name:        securityGroup.Name,
		Description: securityGroup.Description,
		Labels:      securityGroup.Labels,
	}

	if cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.Name)) {
		request.Name = c.Name
	}

	if cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.Description)) {
		request.Description = c.Description
	}

	if cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.Labels)) {
		request.Labels = c.Labels
	}

	op, err := client.UpdateSecurityGroup(ctx, securityGroup.ID, request)
	if err != nil {
		return err
	}
	utils.DecorateAsyncOperation(fmt.Sprintf("Updating Security Group %q...", c.SecurityGroup), func() {
		op, err = client.Wait(ctx, op, v3.OperationStateSuccess)
	})
	if err != nil {
		return err
	}

	if !globalstate.Quiet {
		return (&securityGroupShowCmd{
			CliCommandSettings: c.CliCommandSettings,
			SecurityGroup:      securityGroup.ID.String(),
		}).CmdRun(nil, nil)
	}

	return nil
}

func init() {
	cobra.CheckErr(clicmd.RegisterCLICommand(securityGroupCmd, &securityGroupUpdateCmd{
		CliCommandSettings: clicmd.DefaultCLICmdSettings(),
	}))
}
