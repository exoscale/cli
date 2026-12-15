package sks

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	exocmd "github.com/exoscale/cli/cmd"
	"github.com/exoscale/cli/pkg/clicmd"
	"github.com/exoscale/cli/pkg/globalstate"
	"github.com/exoscale/cli/pkg/output"
	"github.com/exoscale/cli/utils"
	v3 "github.com/exoscale/egoscale/v3"
)

type sksNodepoolShowOutput struct {
	ID                      v3.UUID                          `json:"id"`
	Name                    string                           `json:"name"`
	Description             string                           `json:"description"`
	CreationDate            string                           `json:"creation_date"`
	InstancePoolID          v3.UUID                          `json:"instance_pool_id"`
	InstancePrefix          string                           `json:"instance_prefix"`
	InstanceType            string                           `json:"instance_type"`
	Template                string                           `json:"template"`
	TemplateID              v3.UUID                          `json:"template_id"`
	TemplateSelection       string                           `json:"template_selection"`
	DiskSize                int64                            `json:"disk_size"`
	PublicIPAssignment      v3.SKSNodepoolPublicIPAssignment `json:"public_ip"`
	IPv6                    bool                             `json:"ipv6_enabled" outputLabel:"IPv6"`
	AntiAffinityGroups      []string                         `json:"anti_affinity_groups"`
	SecurityGroups          []string                         `json:"security_groups"`
	PrivateNetworks         []string                         `json:"private_networks"`
	VPC                     string                           `json:"vpc"`
	VPCSubnets              []string                         `json:"vpc_subnets"`
	IPForwarding            bool                             `json:"ip_forwarding"`
	Version                 string                           `json:"version"`
	Size                    int64                            `json:"size"`
	State                   string                           `json:"state"`
	Taints                  []string                         `json:"taints"`
	Labels                  map[string]string                `json:"labels"`
	NvidiaMigProfile        string                           `json:"nvidia_mig_profile"`
	NvidiaDraDriver         bool                             `json:"nvidia_dra_driver"`
	AddOns                  []string                         `json:"addons"`
	ImageGCMin              string                           `json:"image_gc_min_age"`
	ImageGcLowThreshold     int64                            `json:"image_gc_low_threshold"`
	ImageGcHighThreshold    int64                            `json:"image_gc_high_threshold"`
	KubeletMaxPods          int64                            `json:"kubelet_max_pods"`
	KubeReserved            map[string]string                `json:"kube_reserved"`
	SystemReserved          map[string]string                `json:"system_reserved"`
	CPUManagerPolicy        string                           `json:"cpu_manager_policy"`
	CPUManagerPolicyOptions []string                         `json:"cpu_manager_policy_options"`
	CPUManagerReconcile     string                           `json:"cpu_manager_reconcile_period"`
}

func (o *sksNodepoolShowOutput) Type() string { return "SKS Nodepool" }
func (o *sksNodepoolShowOutput) ToJSON()      { output.JSON(o) }
func (o *sksNodepoolShowOutput) ToText()      { output.Text(o) }
func (o *sksNodepoolShowOutput) ToTable()     { output.Table(o) }

// reservedResourcesOutput renders kubelet reserved resources (kube or system)
// as a map for output, omitting empty values. It returns nil for unset
// resources.
func reservedResourcesOutput(rr *v3.ReservedResources) map[string]string {
	if rr == nil {
		return nil
	}

	m := map[string]string{}
	if rr.CPU != "" {
		m["cpu"] = rr.CPU
	}
	if rr.Memory != "" {
		m["memory"] = rr.Memory
	}
	if rr.EphemeralStorage != "" {
		m["ephemeral_storage"] = rr.EphemeralStorage
	}
	return m
}

type sksNodepoolShowCmd struct {
	clicmd.CliCommandSettings `cli-cmd:"-"`

	_ bool `cli-cmd:"show"`

	Cluster  string `cli-arg:"#" cli-usage:"CLUSTER-NAME|ID"`
	Nodepool string `cli-arg:"#" cli-usage:"NODEPOOL-NAME|ID"`

	Zone v3.ZoneName `cli-short:"z" cli-usage:"SKS cluster zone"`
}

func (c *sksNodepoolShowCmd) CmdAliases() []string { return clicmd.GShowAlias }

func (c *sksNodepoolShowCmd) CmdShort() string { return "Show an SKS cluster Nodepool details" }

func (c *sksNodepoolShowCmd) CmdLong() string {
	return fmt.Sprintf(`This command shows an SKS cluster Nodepool details.

Supported output template annotations: %s`,
		strings.Join(output.TemplateAnnotations(&sksNodepoolShowOutput{}), ", "))
}

func (c *sksNodepoolShowCmd) CmdPreRun(cmd *cobra.Command, args []string) error {
	clicmd.CmdSetZoneFlagFromDefault(cmd)
	return clicmd.CliCommandDefaultPreRun(c, cmd, args)
}

func (c *sksNodepoolShowCmd) CmdRun(_ *cobra.Command, _ []string) error {
	var nodepool *v3.SKSNodepool

	ctx := exocmd.GContext
	client, err := exocmd.SwitchClientZoneV3(ctx, globalstate.EgoscaleV3Client, c.Zone)
	if err != nil {
		return err
	}

	clusters, err := client.ListSKSClusters(ctx)
	if err != nil {
		return err
	}

	cluster, err := clusters.FindSKSCluster(c.Cluster)
	if err != nil {
		return err
	}

	for _, n := range cluster.Nodepools {
		if n.ID.String() == c.Nodepool || n.Name == c.Nodepool {
			nodepool = &n
			break
		}
	}
	if nodepool == nil {
		return errors.New("nodepool not found")
	}

	out := sksNodepoolShowOutput{
		AddOns: func() (v []string) {
			if nodepool.Addons != nil {
				v = nodepool.Addons
			}
			return
		}(),
		AntiAffinityGroups: make([]string, 0),
		CreationDate:       nodepool.CreatedAT.String(),
		Description:        utils.DefaultString(&nodepool.Description, ""),
		DiskSize:           nodepool.DiskSize,
		ID:                 nodepool.ID,
		InstancePoolID:     nodepool.InstancePool.ID,
		InstancePrefix:     utils.DefaultString(&nodepool.InstancePrefix, ""),
		Labels: func() (v map[string]string) {
			if nodepool.Labels != nil {
				v = nodepool.Labels
			}
			return
		}(),
		Name: nodepool.Name,
		NvidiaMigProfile: func() string {
			if nodepool.NvidiaMigProfiles == nil {
				return ""
			}
			switch {
			case nodepool.NvidiaMigProfiles.A3024gb != "":
				return string(nodepool.NvidiaMigProfiles.A3024gb)
			case nodepool.NvidiaMigProfiles.Rtxpro600096gb != "":
				return string(nodepool.NvidiaMigProfiles.Rtxpro600096gb)
			default:
				return ""
			}
		}(),
		NvidiaDraDriver:    nodepool.NvidiaDraDriver != nil && *nodepool.NvidiaDraDriver,
		SecurityGroups:     make([]string, 0),
		PrivateNetworks:    make([]string, 0),
		VPCSubnets:         make([]string, 0),
		IPForwarding:       nodepool.IPForwarding != nil && *nodepool.IPForwarding,
		Size:               nodepool.Size,
		State:              string(nodepool.State),
		TemplateID:         nodepool.Template.ID,
		TemplateSelection:  string(nodepool.TemplateSelection),
		IPv6:               nodepool.PublicIPAssignment == v3.SKSNodepoolPublicIPAssignmentDual,
		PublicIPAssignment: nodepool.PublicIPAssignment,
		Taints: func() (v []string) {
			if nodepool.Taints != nil {
				v = make([]string, 0)
				for k, t := range nodepool.Taints {
					v = append(v, fmt.Sprintf("%s=%s:%s", k, t.Value, t.Effect))
				}
			}
			return
		}(),
		ImageGCMin: func() (s string) {
			if nodepool.KubeletImageGC != nil && nodepool.KubeletImageGC.MinAge != "" {
				return nodepool.KubeletImageGC.MinAge
			}
			return kubeletImageGcMinAge
		}(),
		ImageGcLowThreshold: func() (s int64) {
			if nodepool.KubeletImageGC != nil && nodepool.KubeletImageGC.LowThreshold != 0 {
				return nodepool.KubeletImageGC.LowThreshold
			}
			return kubeletImageGcLowThreshold
		}(),
		ImageGcHighThreshold: func() (s int64) {
			if nodepool.KubeletImageGC != nil && nodepool.KubeletImageGC.HighThreshold != 0 {
				return nodepool.KubeletImageGC.HighThreshold
			}
			return kubeletImageGcHighThreshold
		}(),
		KubeletMaxPods: func() (s int64) {
			if nodepool.KubeletMaxPods != nil && *nodepool.KubeletMaxPods != 0 {
				return *nodepool.KubeletMaxPods
			}
			return kubeletMaxPods
		}(),
		KubeReserved:   reservedResourcesOutput(nodepool.KubeReserved),
		SystemReserved: reservedResourcesOutput(nodepool.SystemReserved),
		CPUManagerPolicy: func() string {
			if nodepool.CPUManager != nil {
				return string(nodepool.CPUManager.Policy)
			}
			return ""
		}(),
		CPUManagerPolicyOptions: func() []string {
			if nodepool.CPUManager != nil {
				return nodepool.CPUManager.PolicyOptions
			}
			return nil
		}(),
		CPUManagerReconcile: func() string {
			if nodepool.CPUManager != nil {
				return nodepool.CPUManager.ReconcilePeriod
			}
			return ""
		}(),
		Version: nodepool.Version,
	}

	if nodepool.AntiAffinityGroups != nil {
		for _, ag := range nodepool.AntiAffinityGroups {
			antiAffinityGroup, err := client.GetAntiAffinityGroup(ctx, ag.ID)
			if err != nil {
				return fmt.Errorf("error retrieving Anti-Affinity Group: %w", err)
			}
			out.AntiAffinityGroups = append(out.AntiAffinityGroups, antiAffinityGroup.Name)
		}
	}

	if nodepool.PrivateNetworks != nil {
		for _, pn := range nodepool.PrivateNetworks {
			privateNetwork, err := client.GetPrivateNetwork(ctx, pn.ID)
			if err != nil {
				return fmt.Errorf("error retrieving Private Network: %w", err)
			}
			out.PrivateNetworks = append(out.PrivateNetworks, privateNetwork.Name)
		}
	}

	if nodepool.Vpc != nil {
		vpc, err := client.GetVpc(ctx, nodepool.Vpc.ID)
		if err != nil {
			return fmt.Errorf("error retrieving VPC: %w", err)
		}
		out.VPC = vpc.Name

		for _, s := range nodepool.Vpc.Subnets {
			subnet, err := client.GetSubnet(ctx, nodepool.Vpc.ID, s.ID)
			if err != nil {
				return fmt.Errorf("error retrieving VPC Subnet: %w", err)
			}
			out.VPCSubnets = append(out.VPCSubnets, subnet.Name)
		}
	}

	if nodepool.SecurityGroups != nil {
		for _, sg := range nodepool.SecurityGroups {
			securityGroup, err := client.GetSecurityGroup(ctx, sg.ID)
			if err != nil {
				return fmt.Errorf("error retrieving Security Group: %w", err)
			}
			out.SecurityGroups = append(out.SecurityGroups, securityGroup.Name)
		}
	}

	instanceType, err := client.GetInstanceType(ctx, nodepool.InstanceType.ID)
	if err != nil {
		return fmt.Errorf("error retrieving service offering: %w", err)
	}
	out.InstanceType = fmt.Sprintf("%s.%s", instanceType.Family, instanceType.Size)

	template, err := client.GetTemplate(ctx, nodepool.Template.ID)
	if err != nil {
		return fmt.Errorf("error retrieving template: %w", err)
	}
	out.Template = template.Name

	return c.OutputFunc(&out, nil)
}

func init() {
	cobra.CheckErr(clicmd.RegisterCLICommand(sksNodepoolCmd, &sksNodepoolShowCmd{
		CliCommandSettings: clicmd.DefaultCLICmdSettings(),
	}))
}
