package sks

import (
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	exocmd "github.com/exoscale/cli/cmd"
	"github.com/exoscale/cli/pkg/clicmd"
	"github.com/exoscale/cli/pkg/globalstate"
	"github.com/exoscale/cli/pkg/output"
	"github.com/exoscale/cli/utils"
	v3 "github.com/exoscale/egoscale/v3"
)

const (
	kubeletImageGcLowThreshold  = 80
	kubeletImageGcHighThreshold = 85
	kubeletMaxPods              = 110
	kubeletImageGcMinAge        = "2m"
)

type sksNodepoolAddCmd struct {
	clicmd.CliCommandSettings `cli-cmd:"-"`

	_ bool `cli-cmd:"add"`

	Cluster string `cli-arg:"#" cli-usage:"CLUSTER-NAME|ID"`
	Name    string `cli-arg:"#" cli-usage:"NODEPOOL-NAME"`

	AntiAffinityGroups      []string `cli-flag:"anti-affinity-group" cli-usage:"Nodepool Anti-Affinity Group NAME|ID (can be specified multiple times)"`
	CPUManagerPolicy        string   `cli-flag:"cpu-manager-policy" cli-usage:"kubelet CPU management policy (none|static); the \"static\" policy requires a CPU reservation in --kube-reserved-cpu or --system-reserved-cpu"`
	CPUManagerOptions       []string `cli-flag:"cpu-manager-policy-options" cli-usage:"kubelet CPU manager policy option (can be specified multiple times, only valid with --cpu-manager-policy static)"`
	CPUManagerReconcile     string   `cli-flag:"cpu-manager-reconcile-period" cli-usage:"kubelet CPU manager reconcile period (e.g. 10s)"`
	DeployTarget            string   `cli-usage:"Nodepool Deploy Target NAME|ID"`
	Description             string   `cli-usage:"Nodepool description"`
	DiskSize                int64    `cli-usage:"Nodepool Compute instances disk size"`
	ImageGcLowThreshold     int64    `cli-flag:"image-gc-low-threshold" cli-usage:"the percent of disk usage after which image garbage collection is never run"`
	ImageGcHighThreshold    int64    `cli-flag:"image-gc-high-threshold" cli-usage:"the percent of disk usage after which image garbage collection is always run"`
	ImageGcMinAge           string   `cli-flag:"image-gc-min-age" cli-usage:"maximum age an image can be unused before it is garbage collected"`
	KubeReservedCPU         string   `cli-flag:"kube-reserved-cpu" cli-usage:"CPU reserved for Kubernetes components (e.g. 200m)"`
	KubeReservedMemory      string   `cli-flag:"kube-reserved-memory" cli-usage:"memory reserved for Kubernetes components (e.g. 512Mi)"`
	KubeReservedEphemeral   string   `cli-flag:"kube-reserved-ephemeral-storage" cli-usage:"ephemeral storage reserved for Kubernetes components (e.g. 1Gi)"`
	KubeletMaxPods          int64    `cli-flag:"kubelet-max-pods" cli-usage:"maximum number of pods that can run on a node (default: 110)"`
	InstancePrefix          string   `cli-usage:"string to prefix Nodepool member names with"`
	InstanceType            string   `cli-usage:"Nodepool Compute instances type"`
	Labels                  []string `cli-flag:"label" cli-usage:"Nodepool label (format: key=value)"`
	NvidiaMigProfile        string   `cli-flag:"nvidia-mig-profile" cli-usage:"Nvidia MIG profile to enable on the Nodepool GPUs (e.g. 4g.24gb); the GPU family is inferred from the instance type"`
	NvidiaDraDriver         bool     `cli-flag:"nvidia-dra-driver" cli-usage:"expose the Nodepool GPUs with the Nvidia DRA driver instead of the device plugin (requires Kubernetes 1.34+)"`
	PrivateNetworks         []string `cli-flag:"private-network" cli-usage:"Nodepool Private Network NAME|ID (can be specified multiple times)"`
	SecurityGroups          []string `cli-flag:"security-group" cli-usage:"Nodepool Security Group NAME|ID (can be specified multiple times)"`
	Size                    int64    `cli-usage:"Nodepool size"`
	StorageLvm              bool     `cli-usage:"Create nodes with non-standard partitioning for persistent storage"`
	SystemReservedCPU       string   `cli-flag:"system-reserved-cpu" cli-usage:"CPU reserved for system components (e.g. 100m)"`
	SystemReservedMemory    string   `cli-flag:"system-reserved-memory" cli-usage:"memory reserved for system components (e.g. 256Mi)"`
	SystemReservedEphemeral string   `cli-flag:"system-reserved-ephemeral-storage" cli-usage:"ephemeral storage reserved for system components (e.g. 2Gi)"`
	Taints                  []string `cli-flag:"taint" cli-usage:"Kubernetes taint to apply to Nodepool Nodes (format: KEY=VALUE:EFFECT, can be specified multiple times)"`
	VPC                     string   `cli-flag:"vpc" cli-usage:"VPC NAME|ID to attach the Nodepool instances to (requires --vpc-subnet)"`
	VPCSubnets              []string `cli-flag:"vpc-subnet" cli-usage:"VPC Subnet NAME|ID to attach the Nodepool instances to (can be specified multiple times)"`
	IPForwarding            bool     `cli-flag:"ip-forwarding" cli-usage:"allow the Nodepool instances to act as routers in their VPC (IP forwarding)"`
	Zone                    string   `cli-short:"z" cli-usage:"SKS cluster zone"`
	PublicIPAssignment      string   `cli-flag:"public-ip" cli-usage:"Configures public IP assignment of the Instances (inet4|dual). (default: inet4)"`
}

func (c *sksNodepoolAddCmd) CmdAliases() []string { return nil }

func (c *sksNodepoolAddCmd) CmdShort() string { return "Add a Nodepool to an SKS cluster" }

func (c *sksNodepoolAddCmd) CmdLong() string {
	return fmt.Sprintf(`This command adds a Nodepool to an SKS cluster.

Supported output template annotations: %s`,
		strings.Join(output.TemplateAnnotations(&sksNodepoolShowOutput{}), ", "))
}

func (c *sksNodepoolAddCmd) CmdPreRun(cmd *cobra.Command, args []string) error {
	clicmd.CmdSetZoneFlagFromDefault(cmd)
	if err := clicmd.CliCommandDefaultPreRun(c, cmd, args); err != nil {
		return err
	}
	if err := validateVPCFlags("vpc", "vpc-subnet", c.VPC, c.VPCSubnets); err != nil {
		return err
	}
	if err := validateCPUManagerPolicy(c.CPUManagerPolicy); err != nil {
		return err
	}
	if err := validateCPUManagerPolicyOptions(c.CPUManagerPolicy, c.CPUManagerOptions); err != nil {
		return err
	}
	return validateCPUManagerReconcilePeriod(c.CPUManagerReconcile)
}

func (c *sksNodepoolAddCmd) CmdRun(_ *cobra.Command, _ []string) error {
	ctx := exocmd.GContext

	client, err := exocmd.SwitchClientZoneV3(ctx, globalstate.EgoscaleV3Client, v3.ZoneName(c.Zone))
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

	labels := make(map[string]string)
	if len(c.Labels) > 0 {
		labels, err = utils.SliceToMap(c.Labels)
		if err != nil {
			return fmt.Errorf("label: %w", err)
		}
	}
	publicIPAssignment := v3.CreateSKSNodepoolRequestPublicIPAssignmentInet4
	if c.PublicIPAssignment != "" {
		if !slices.Contains([]v3.CreateSKSNodepoolRequestPublicIPAssignment{
			v3.CreateSKSNodepoolRequestPublicIPAssignmentInet4, v3.CreateSKSNodepoolRequestPublicIPAssignmentDual,
		}, v3.CreateSKSNodepoolRequestPublicIPAssignment(c.PublicIPAssignment)) {
			return fmt.Errorf("error invalid public-ip: %s", c.PublicIPAssignment)
		}
		publicIPAssignment = v3.CreateSKSNodepoolRequestPublicIPAssignment(c.PublicIPAssignment)
	}

	opts := CreateNodepoolOpts{
		Name:               c.Name,
		Description:        c.Description,
		DiskSize:           c.DiskSize,
		InstancePrefix:     c.InstancePrefix,
		Size:               c.Size,
		InstanceType:       c.InstanceType,
		Labels:             labels,
		AntiAffinityGroups: c.AntiAffinityGroups,
		DeployTarget:       c.DeployTarget,
		PrivateNetworks:    c.PrivateNetworks,
		SecurityGroups:     c.SecurityGroups,
		Taints:             c.Taints,
		VPC:                c.VPC,
		VPCSubnets:         c.VPCSubnets,
		IPForwarding:       c.IPForwarding,
		KubeletImageGC: &v3.KubeletImageGC{
			MinAge:        c.ImageGcMinAge,
			LowThreshold:  c.ImageGcLowThreshold,
			HighThreshold: c.ImageGcHighThreshold,
		},
		KubeletMaxPods:     c.KubeletMaxPods,
		PublicIPAssignment: publicIPAssignment,
		NvidiaMigProfile:   c.NvidiaMigProfile,
		NvidiaDraDriver:    c.NvidiaDraDriver,
		KubeReserved:       buildReservedResources(c.KubeReservedCPU, c.KubeReservedMemory, c.KubeReservedEphemeral),
		SystemReserved:     buildReservedResources(c.SystemReservedCPU, c.SystemReservedMemory, c.SystemReservedEphemeral),
		CPUManager:         buildCPUManager(c.CPUManagerPolicy, c.CPUManagerOptions, c.CPUManagerReconcile),
	}

	nodepoolReq, err := createNodepoolRequest(ctx, client, opts)
	if err != nil {
		return err
	}

	addOns := map[string]bool{
		"storage-lvm": c.StorageLvm,
	}

	nodepoolReq.Addons = []string{}
	for k, v := range addOns {
		if v {
			nodepoolReq.Addons = append(nodepoolReq.Addons, k)
		}
	}

	op, err := client.CreateSKSNodepool(ctx, cluster.ID, nodepoolReq)
	if err != nil {
		return err
	}
	utils.DecorateAsyncOperation(fmt.Sprintf("Adding Nodepool %q...", nodepoolReq.Name), func() {
		op, err = client.Wait(ctx, op, v3.OperationStateSuccess)
	})
	if err != nil {
		return err
	}

	if !globalstate.Quiet {
		return (&sksNodepoolShowCmd{
			CliCommandSettings: c.CliCommandSettings,
			Cluster:            cluster.ID.String(),
			Nodepool:           op.Reference.ID.String(),
			Zone:               v3.ZoneName(c.Zone),
		}).CmdRun(nil, nil)
	}

	return nil
}

func init() {
	cobra.CheckErr(clicmd.RegisterCLICommand(sksNodepoolCmd, &sksNodepoolAddCmd{
		CliCommandSettings: clicmd.DefaultCLICmdSettings(),

		Size:                 2,
		InstanceType:         defaultInstanceType,
		DiskSize:             50,
		ImageGcLowThreshold:  kubeletImageGcLowThreshold,
		ImageGcHighThreshold: kubeletImageGcHighThreshold,
		ImageGcMinAge:        kubeletImageGcMinAge,
	}))
}
