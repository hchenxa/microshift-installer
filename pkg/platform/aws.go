package platform

import (
	"github.com/hchenxa/microshift-installer/pkg/types"
)

type awsPlatform struct{}

func (p *awsPlatform) Name() string {
	return types.CloudProviderAWS
}

func (p *awsPlatform) SSHUser() string {
	return "ec2-user"
}

func (p *awsPlatform) Validate() error {
	// AWS-specific validation is handled by InstallConfig.Validate().
	return nil
}

// TFVars returns the full set of terraform variables for an AWS deployment.
func (p *awsPlatform) TFVars(cfg *types.InstallConfig) map[string]interface{} {
	aws := cfg.Platform.AWS
	if aws == nil {
		aws = &types.AWSPlatform{}
	}

	vars := commonVars(cfg)
	vars["cloud_provider"] = "aws"
	vars["aws_region"] = aws.Region
	vars["instance_type"] = aws.InstanceType
	vars["aws_base_dns_domain"] = cfg.BaseDomain
	return vars
}

func commonVars(cfg *types.InstallConfig) map[string]interface{} {
	return map[string]interface{}{
		"cluster_name":              cfg.Metadata.Name,
		"ocp_version":               cfg.OCPVersion,
		"rh_subscription_username":  cfg.RHSM.Username,
		"rh_subscription_password":  cfg.RHSM.Password,
		"openshift_image_pullsecret": cfg.PullSecret,
		"ssh_public_key_path":       "~/.ssh/id_rsa.pub",
		"ssh_private_key_path":      cfg.SSHPrivateKeyPath,
		"vpc_cidr":                  cfg.Network.VPCCIDR,
		"public_subnet_cidr":        cfg.Network.PublicSubnetCIDR,
		"private_subnet_cidr":       cfg.Network.PrivateSubnetCIDR,

		// Pull secret handling: we pass it inline to terraform
		// as the file content. The TF config writes it into the cloud-init.
		// We encode it here.
		"pull_secret_inline": cfg.PullSecret,
	}
}

// Ensure interface compliance.
var _ Platform = (*awsPlatform)(nil)
