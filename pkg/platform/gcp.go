package platform

import (
	"github.com/hchenxa/microshift-installer/pkg/types"
)

type gcpPlatform struct{}

func (p *gcpPlatform) Name() string {
	return types.CloudProviderGCP
}

func (p *gcpPlatform) SSHUser() string {
	return "rhel"
}

func (p *gcpPlatform) Validate() error {
	return nil
}

// TFVars returns the full set of terraform variables for a GCP deployment.
func (p *gcpPlatform) TFVars(cfg *types.InstallConfig) map[string]interface{} {
	gcp := cfg.Platform.GCP
	if gcp == nil {
		gcp = &types.GCPPlatform{}
	}

	vars := commonVars(cfg)
	vars["cloud_provider"] = "gcp"
	vars["gcp_project"] = gcp.Project
	vars["gcp_region"] = gcp.Region
	vars["gcp_zone"] = gcp.Zone
	vars["machine_type"] = gcp.MachineType
	vars["boot_disk_size"] = gcp.BootDiskSizeGB
	vars["gcp_base_dns_domain"] = cfg.BaseDomain

	if gcp.CredentialsPath != "" {
		vars["gcp_credentials_path"] = gcp.CredentialsPath
	}
	return vars
}

// Ensure interface compliance.
var _ Platform = (*gcpPlatform)(nil)
