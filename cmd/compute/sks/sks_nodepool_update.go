package sks

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	exocmd "github.com/exoscale/cli/cmd"
	"github.com/exoscale/cli/cmd/compute"
	"github.com/exoscale/cli/pkg/clicmd"
	"github.com/exoscale/cli/pkg/globalstate"
	"github.com/exoscale/cli/pkg/output"
	"github.com/exoscale/cli/utils"
	v3 "github.com/exoscale/egoscale/v3"
)

type sksNodepoolUpdateCmd struct {
	clicmd.CliCommandSettings `cli-cmd:"-"`

	_ bool `cli-cmd:"update"`

	Cluster  string `cli-arg:"#" cli-usage:"CLUSTER-NAME|ID"`
	Nodepool string `cli-arg:"#" cli-usage:"NODEPOOL-NAME|ID"`

	AntiAffinityGroups      []string    `cli-flag:"anti-affinity-group" cli-usage:"Nodepool Anti-Affinity Group NAME|ID (can be specified multiple times)"`
	CPUManagerPolicy        string      `cli-flag:"cpu-manager-policy" cli-usage:"kubelet CPU management policy (none|static), empty to unset; the \"static\" policy requires a CPU reservation in --kube-reserved-cpu or --system-reserved-cpu"`
	CPUManagerOptions       []string    `cli-flag:"cpu-manager-policy-options" cli-usage:"kubelet CPU manager policy option (can be specified multiple times, only valid with the \"static\" policy), empty to clear them"`
	CPUManagerReconcile     string      `cli-flag:"cpu-manager-reconcile-period" cli-usage:"kubelet CPU manager reconcile period (e.g. 10s), empty for the default"`
	DeployTarget            string      `cli-usage:"Nodepool Deploy Target NAME|ID"`
	Description             string      `cli-usage:"Nodepool description"`
	DiskSize                int64       `cli-usage:"Nodepool Compute instances disk size"`
	InstancePrefix          string      `cli-usage:"string to prefix Nodepool member names with"`
	InstanceType            string      `cli-usage:"Nodepool Compute instances type"`
	KubeReservedCPU         string      `cli-flag:"kube-reserved-cpu" cli-usage:"CPU reserved for Kubernetes components (e.g. 200m), empty to clear it"`
	KubeReservedMemory      string      `cli-flag:"kube-reserved-memory" cli-usage:"memory reserved for Kubernetes components (e.g. 512Mi), empty to clear it"`
	KubeReservedEphemeral   string      `cli-flag:"kube-reserved-ephemeral-storage" cli-usage:"ephemeral storage reserved for Kubernetes components (e.g. 1Gi), empty to clear it"`
	Labels                  []string    `cli-flag:"label" cli-usage:"Nodepool label (format: KEY=VALUE, can be repeated multiple times)"`
	Name                    string      `cli-usage:"Nodepool name"`
	NvidiaMigProfile        string      `cli-flag:"nvidia-mig-profile" cli-usage:"Nvidia MIG profile to enable on the Nodepool GPUs (e.g. 4g.24gb), empty to disable; the GPU family is inferred from the instance type"`
	NvidiaDraDriver         bool        `cli-flag:"nvidia-dra-driver" cli-usage:"expose the Nodepool GPUs with the Nvidia DRA driver instead of the device plugin (requires Kubernetes 1.34+, --nvidia-dra-driver=false to disable)"`
	PrivateNetworks         []string    `cli-flag:"private-network" cli-usage:"Nodepool Private Network NAME|ID (can be specified multiple times)"`
	SecurityGroups          []string    `cli-flag:"security-group" cli-usage:"Nodepool Security Group NAME|ID (can be specified multiple times)"`
	SystemReservedCPU       string      `cli-flag:"system-reserved-cpu" cli-usage:"CPU reserved for system components (e.g. 100m), empty to clear it"`
	SystemReservedMemory    string      `cli-flag:"system-reserved-memory" cli-usage:"memory reserved for system components (e.g. 256Mi), empty to clear it"`
	SystemReservedEphemeral string      `cli-flag:"system-reserved-ephemeral-storage" cli-usage:"ephemeral storage reserved for system components (e.g. 2Gi), empty to clear it"`
	Taints                  []string    `cli-flag:"taint" cli-usage:"Kubernetes taint to apply to Nodepool Nodes (format: KEY=VALUE:EFFECT, can be specified multiple times)"`
	Template                string      `cli-usage:"pin the Nodepool to a template NAME|ID of its Kubernetes version, empty to follow the latest template again"`
	VPC                     string      `cli-flag:"vpc" cli-usage:"VPC NAME|ID to attach the Nodepool instances to (requires --vpc-subnet), empty to detach them"`
	VPCSubnets              []string    `cli-flag:"vpc-subnet" cli-usage:"VPC Subnet NAME|ID to attach the Nodepool instances to (can be specified multiple times)"`
	IPForwarding            bool        `cli-flag:"ip-forwarding" cli-usage:"allow the Nodepool instances to act as routers in their VPC (IP forwarding), only applies to new instances (--ip-forwarding=false to disable)"`
	Zone                    v3.ZoneName `cli-short:"z" cli-usage:"SKS cluster zone"`
	IPv6                    bool        `cli-flag:"ipv6" cli-usage:"Enable public IPv6 assignment to Nodepool nodes"`
	KubeletMaxPods          int64       `cli-flag:"kubelet-max-pods" cli-usage:"maximum number of pods that can run on a node"`
}

func (c *sksNodepoolUpdateCmd) CmdAliases() []string { return nil }

func (c *sksNodepoolUpdateCmd) CmdShort() string { return "Update an SKS cluster Nodepool" }

func (c *sksNodepoolUpdateCmd) CmdLong() string {
	return fmt.Sprintf(`This command updates an SKS Nodepool.

Supported output template annotations: %s`,
		strings.Join(output.TemplateAnnotations(&sksNodepoolShowOutput{}), ", "),
	)
}

func (c *sksNodepoolUpdateCmd) CmdPreRun(cmd *cobra.Command, args []string) error {
	clicmd.CmdSetZoneFlagFromDefault(cmd)
	if err := clicmd.CliCommandDefaultPreRun(c, cmd, args); err != nil {
		return err
	}
	if err := validateVPCFlags("vpc", "vpc-subnet", c.VPC, c.VPCSubnets); err != nil {
		return err
	}
	// The --cpu-manager-policy-options / --cpu-manager-policy consistency
	// check needs the effective policy (possibly inherited from the Nodepool),
	// so it is done in CmdRun; here we only validate the flag values.
	if err := validateCPUManagerPolicy(c.CPUManagerPolicy); err != nil {
		return err
	}
	return validateCPUManagerReconcilePeriod(c.CPUManagerReconcile)
}

func (c *sksNodepoolUpdateCmd) CmdRun(cmd *cobra.Command, _ []string) error { //nolint:gocyclo
	var updated bool

	ctx := exocmd.GContext
	client, err := exocmd.SwitchClientZoneV3(ctx, globalstate.EgoscaleV3Client, c.Zone)
	if err != nil {
		return err
	}
	resp, err := client.ListSKSClusters(ctx)
	if err != nil {
		return err
	}

	cluster, err := resp.FindSKSCluster(c.Cluster)
	if err != nil {
		return err
	}

	var nodepool *v3.SKSNodepool
	for _, n := range cluster.Nodepools {
		if n.ID.String() == c.Nodepool || n.Name == c.Nodepool {
			nodepool = &n
			break
		}
	}
	if nodepool == nil {
		return errors.New("nodepool not found")
	}

	updateReq := v3.UpdateSKSNodepoolRequest{}

	if cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.Description)) {
		updateReq.Description = c.Description
		updated = true
	}

	if cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.DiskSize)) {
		updateReq.DiskSize = c.DiskSize
		updated = true
	}

	if cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.InstancePrefix)) {
		updateReq.InstancePrefix = c.InstancePrefix
		updated = true
	}

	if cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.Name)) {
		updateReq.Name = c.Name
		updated = true
	}

	if cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.AntiAffinityGroups)) ||
		cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.DeployTarget)) ||
		cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.InstanceType)) ||
		cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.PrivateNetworks)) ||
		cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.SecurityGroups)) {

		if cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.AntiAffinityGroups)) {
			aags, err := lookupAntiAffinityGroups(ctx, client, c.AntiAffinityGroups)
			if err != nil {
				return err
			}
			updateReq.AntiAffinityGroups = aags
			updated = true
		}

		if cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.DeployTarget)) {
			dt, err := lookupDeployTarget(ctx, client, c.DeployTarget)
			if err != nil {
				return err
			}
			if dt != nil {
				updateReq.DeployTarget = dt
				updated = true
			}
		}

		if cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.InstanceType)) {
			it, err := lookupInstanceType(ctx, client, c.InstanceType)
			if err != nil {
				return err
			}
			if it != nil {
				updateReq.InstanceType = it
				updated = true
			}
		}

		if cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.PrivateNetworks)) {
			pns, err := lookupPrivateNetworks(ctx, client, c.PrivateNetworks)
			if err != nil {
				return err
			}
			updateReq.PrivateNetworks = pns
			updated = true
		}

		if cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.SecurityGroups)) {
			sgs, err := lookupSecurityGroups(ctx, client, c.SecurityGroups)
			if err != nil {
				return err
			}
			updateReq.SecurityGroups = sgs
			updated = true
		}
	}

	if cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.Labels)) {
		if updateReq.Labels == nil {
			updateReq.Labels = v3.SKSNodepoolLabels{}
		}
		if len(c.Labels) > 0 {
			labels, err := utils.SliceToMap(c.Labels)
			if err != nil {
				return fmt.Errorf("label: %w", err)
			}
			for k, v := range labels {
				(updateReq.Labels)[k] = v
			}
		}
		updated = true
	}

	if cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.Taints)) {
		if updateReq.Taints == nil {
			updateReq.Taints = v3.SKSNodepoolTaints{}
		}
		for _, t := range c.Taints {
			key, taint, err := parseSKSNodepoolTaint(t)
			if err != nil {
				return fmt.Errorf("invalid taint value %q: %w", t, err)
			}
			(updateReq.Taints)[key] = *taint
		}

		updated = true
	}

	if cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.NvidiaMigProfile)) {
		var family v3.InstanceTypeFamily
		if c.NvidiaMigProfile != "" {
			// The GPU family is inferred from the Nodepool instance type; when
			// the instance type is being changed in the same command, use the
			// new one.
			var it *v3.InstanceType
			if cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.InstanceType)) {
				it, err = lookupInstanceType(ctx, client, c.InstanceType)
			} else {
				it, err = client.GetInstanceType(ctx, nodepool.InstanceType.ID)
			}
			if err != nil {
				return err
			}
			family = it.Family
		}

		profiles, err := buildNvidiaMigProfiles(family, c.NvidiaMigProfile)
		if err != nil {
			return err
		}
		if profiles == nil {
			profiles = &v3.NvidiaMigProfiles{}
		}
		updateReq.NvidiaMigProfiles = profiles
		updated = true
	}

	if cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.Template)) {
		updateReq.Template = &v3.TemplateRef{}
		if c.Template != "" {
			updateReq.Template.ID, err = compute.ResolveTemplateID(ctx, client, c.Template, "public", c.Zone)
			if err != nil {
				return err
			}
		}
		updated = true
	}

	// A null VPC detaches the Nodepool from it, so keep the current one unless
	// --vpc is given.
	updateReq.Vpc = (*v3.UpdateSKSNodepoolRequestVpc)(nodepool.Vpc)
	if cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.VPC)) {
		ref, err := lookupVPC(ctx, client, c.VPC, c.VPCSubnets)
		if err != nil {
			return err
		}
		updateReq.Vpc = (*v3.UpdateSKSNodepoolRequestVpc)(ref)
		updated = true
	}

	if cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.IPForwarding)) {
		updateReq.IPForwarding = &c.IPForwarding
		updated = true
	}

	if cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.NvidiaDraDriver)) {
		updateReq.NvidiaDraDriver = &c.NvidiaDraDriver
		updated = true
	}

	if cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.IPv6)) {
		if c.IPv6 {
			updateReq.PublicIPAssignment = v3.UpdateSKSNodepoolRequestPublicIPAssignmentDual
		} else {
			updateReq.PublicIPAssignment = v3.UpdateSKSNodepoolRequestPublicIPAssignmentInet4
		}
		updated = true
	}

	if cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.KubeletMaxPods)) {
		if c.KubeletMaxPods != 0 {
			updateReq.KubeletMaxPods = &c.KubeletMaxPods
		} else {
			maxPods := int64(kubeletMaxPods)
			updateReq.KubeletMaxPods = &maxPods
		}
		updated = true
	}

	if cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.KubeReservedCPU)) ||
		cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.KubeReservedMemory)) ||
		cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.KubeReservedEphemeral)) {

		rr := v3.ReservedResources{}
		if nodepool.KubeReserved != nil {
			rr.CPU = nodepool.KubeReserved.CPU
			rr.Memory = nodepool.KubeReserved.Memory
			rr.EphemeralStorage = nodepool.KubeReserved.EphemeralStorage
		}
		if cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.KubeReservedCPU)) {
			rr.CPU = c.KubeReservedCPU
		}
		if cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.KubeReservedMemory)) {
			rr.Memory = c.KubeReservedMemory
		}
		if cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.KubeReservedEphemeral)) {
			rr.EphemeralStorage = c.KubeReservedEphemeral
		}
		updateReq.KubeReserved = &rr
		updated = true
	}

	if cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.SystemReservedCPU)) ||
		cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.SystemReservedMemory)) ||
		cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.SystemReservedEphemeral)) {

		rr := v3.ReservedResources{}
		if nodepool.SystemReserved != nil {
			rr.CPU = nodepool.SystemReserved.CPU
			rr.Memory = nodepool.SystemReserved.Memory
			rr.EphemeralStorage = nodepool.SystemReserved.EphemeralStorage
		}
		if cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.SystemReservedCPU)) {
			rr.CPU = c.SystemReservedCPU
		}
		if cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.SystemReservedMemory)) {
			rr.Memory = c.SystemReservedMemory
		}
		if cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.SystemReservedEphemeral)) {
			rr.EphemeralStorage = c.SystemReservedEphemeral
		}
		updateReq.SystemReserved = &rr
		updated = true
	}

	if cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.CPUManagerPolicy)) ||
		cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.CPUManagerOptions)) ||
		cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.CPUManagerReconcile)) {

		cm := v3.CPUManager{}
		if nodepool.CPUManager != nil {
			cm.Policy = nodepool.CPUManager.Policy
			cm.PolicyOptions = nodepool.CPUManager.PolicyOptions
			cm.ReconcilePeriod = nodepool.CPUManager.ReconcilePeriod
		}
		if cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.CPUManagerPolicy)) {
			cm.Policy = v3.CPUManagerPolicy(c.CPUManagerPolicy)
			if cm.Policy != v3.CPUManagerPolicyStatic {
				// Policy options are only valid with the "static" policy
				// and would otherwise be inherited from the Nodepool.
				cm.PolicyOptions = nil
			}
		}
		if cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.CPUManagerOptions)) {
			cm.PolicyOptions = c.CPUManagerOptions
		}
		if cmd.Flags().Changed(clicmd.MustCLICommandFlagName(c, &c.CPUManagerReconcile)) {
			cm.ReconcilePeriod = c.CPUManagerReconcile
		}

		if err := validateCPUManagerPolicy(string(cm.Policy)); err != nil {
			return err
		}
		if err := validateCPUManagerPolicyOptions(string(cm.Policy), cm.PolicyOptions); err != nil {
			return err
		}
		if err := validateCPUManagerReconcilePeriod(cm.ReconcilePeriod); err != nil {
			return err
		}

		updateReq.CPUManager = &cm
		updated = true
	}

	if updated {
		op, err := client.UpdateSKSNodepool(ctx, cluster.ID, nodepool.ID, updateReq)
		if err != nil {
			return err
		}
		utils.DecorateAsyncOperation(fmt.Sprintf("Updating Nodepool %q...", c.Nodepool), func() {
			_, err = client.Wait(ctx, op, v3.OperationStateSuccess)
		})
		if err != nil {
			return err
		}
	}

	if !globalstate.Quiet {
		return (&sksNodepoolShowCmd{
			CliCommandSettings: c.CliCommandSettings,
			Cluster:            cluster.ID.String(),
			Nodepool:           nodepool.ID.String(),
			Zone:               v3.ZoneName(c.Zone),
		}).CmdRun(nil, nil)
	}

	return nil
}

func init() {
	cobra.CheckErr(clicmd.RegisterCLICommand(sksNodepoolCmd, &sksNodepoolUpdateCmd{
		CliCommandSettings: clicmd.DefaultCLICmdSettings(),
	}))
}
