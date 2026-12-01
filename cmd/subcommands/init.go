/*
The purpose of this file is to initialize all of the commands, that are spread across different folders,
and to keep the imports in one place, keeping main.go clean.
*/

package subcommands

import (
	_ "github.com/exoscale/cli/cmd/aiservices"
	_ "github.com/exoscale/cli/cmd/aiservices/deployment"
	_ "github.com/exoscale/cli/cmd/aiservices/model"
	_ "github.com/exoscale/cli/cmd/compute/anti_affinity_group"
	_ "github.com/exoscale/cli/cmd/compute/blockstorage"
	_ "github.com/exoscale/cli/cmd/compute/deploy_target"
	_ "github.com/exoscale/cli/cmd/compute/elastic_ip"
	_ "github.com/exoscale/cli/cmd/compute/instance"
	_ "github.com/exoscale/cli/cmd/compute/instance_pool"
	_ "github.com/exoscale/cli/cmd/compute/instance_template"
	_ "github.com/exoscale/cli/cmd/compute/instance_type"
	_ "github.com/exoscale/cli/cmd/compute/load_balancer"
	_ "github.com/exoscale/cli/cmd/compute/private_network"
	_ "github.com/exoscale/cli/cmd/compute/security_group"
	_ "github.com/exoscale/cli/cmd/compute/sks"
	_ "github.com/exoscale/cli/cmd/compute/ssh_key"
	_ "github.com/exoscale/cli/cmd/config"
	_ "github.com/exoscale/cli/cmd/dbaas"
	_ "github.com/exoscale/cli/cmd/dns"
	_ "github.com/exoscale/cli/cmd/iam"
	_ "github.com/exoscale/cli/cmd/kms"
	_ "github.com/exoscale/cli/cmd/kms/crypto"
	_ "github.com/exoscale/cli/cmd/kms/key"
	_ "github.com/exoscale/cli/cmd/kms/keystore"
	_ "github.com/exoscale/cli/cmd/mcp"
	_ "github.com/exoscale/cli/cmd/networking"
	_ "github.com/exoscale/cli/cmd/networking/vpc"
	_ "github.com/exoscale/cli/cmd/storage"
)
