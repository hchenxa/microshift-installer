package platform

import (
	"context"

	"github.com/hchenxa/microshift-installer/pkg/state"
	"github.com/hchenxa/microshift-installer/pkg/types"
)

// ClusterInfo holds the post-creation outputs displayed to the user.
type ClusterInfo struct {
	NodePublicIP  string
	SSHCommand    string
	KubeconfigCmd string
	DNSFQDN       string
}

// Platform abstracts provider-specific resource management for AWS and GCP.
// Implementations create cloud resources directly via the provider's Go SDK
// and record them in the shared State for later destruction.
type Platform interface {
	// Name returns "aws" or "gcp".
	Name() string

	// SSHUser returns the default SSH username for the platform.
	SSHUser() string

	// Create provisions all infrastructure for a MicroShift cluster and
	// records every created resource in state.
	Create(ctx context.Context, cfg *types.InstallConfig, st *state.State) (*ClusterInfo, error)

	// Destroy tears down every resource listed in state in reverse order.
	Destroy(ctx context.Context, st *state.State) error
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
