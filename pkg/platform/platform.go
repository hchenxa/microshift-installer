package platform

import (
	"github.com/hchenxa/microshift-installer/pkg/types"
)

// Platform abstracts provider-specific behaviour for AWS and GCP.
type Platform interface {
	// Name returns "aws" or "gcp".
	Name() string

	// Validate checks provider-specific configuration.
	Validate() error

	// TFVars returns the provider-specific terraform variable map.
	TFVars(cfg *types.InstallConfig) map[string]interface{}

	// SSHUser returns the default SSH username for this platform.
	SSHUser() string
}

// New creates the appropriate platform from the install config.
func New(cfg *types.InstallConfig) Platform {
	switch cfg.CloudProvider {
	case types.CloudProviderAWS:
		return &awsPlatform{}
	case types.CloudProviderGCP:
		return &gcpPlatform{}
	default:
		return nil
	}
}
