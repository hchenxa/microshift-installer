package types

import "fmt"

const (
	CloudProviderAWS = "aws"
	CloudProviderGCP = "gcp"
)

// InstallConfig is the top-level configuration for a MicroShift installation.
// It is intended to be written as install-config.yaml, similar to openshift-installer.
type InstallConfig struct {
	APIVersion string `yaml:"apiVersion" json:"apiVersion"`
	Metadata   `yaml:"metadata" json:"metadata"`

	// BaseDomain is the DNS base domain, e.g. "example.com".
	// On AWS this must match a Route53 public hosted zone.
	// On GCP this must match a Cloud DNS managed zone.
	BaseDomain string `yaml:"baseDomain" json:"baseDomain"`

	// CloudProvider selects the target platform: "aws" or "gcp".
	CloudProvider string `yaml:"cloudProvider" json:"cloudProvider"`

	// OCPVersion is the OpenShift / MicroShift version to install.
	OCPVersion string `yaml:"ocpVersion" json:"ocpVersion"`

	// PullSecret is the OpenShift pull secret JSON (inline).
	PullSecret string `yaml:"pullSecret" json:"pullSecret"`

	// SSHKey is the public SSH key content for node access.
	SSHKey string `yaml:"sshKey" json:"sshKey"`

	// Platform contains provider-specific configuration.
	Platform `yaml:"platform" json:"platform"`

	// RHSM contains Red Hat Subscription Manager credentials.
	RHSM `yaml:"rhsm" json:"rhsm"`

	// Network contains network configuration.
	Network `yaml:"network" json:"network"`

	// SSHPrivateKeyPath is the path to the SSH private key (used for output commands).
	SSHPrivateKeyPath string `yaml:"sshPrivateKeyPath,omitempty" json:"sshPrivateKeyPath,omitempty"`
}

type Metadata struct {
	Name string `yaml:"name" json:"name"`
}

// Platform holds provider-specific configuration blocks.
type Platform struct {
	AWS *AWSPlatform `yaml:"aws,omitempty" json:"aws,omitempty"`
	GCP *GCPPlatform `yaml:"gcp,omitempty" json:"gcp,omitempty"`
}

type AWSPlatform struct {
	Region       string `yaml:"region" json:"region"`
	InstanceType string `yaml:"instanceType" json:"instanceType"`
}

type GCPPlatform struct {
	Project         string `yaml:"project" json:"project"`
	Region          string `yaml:"region" json:"region"`
	Zone            string `yaml:"zone" json:"zone"`
	MachineType     string `yaml:"machineType" json:"machineType"`
	BootDiskSizeGB  int    `yaml:"bootDiskSizeGB" json:"bootDiskSizeGB"`
	CredentialsPath string `yaml:"credentialsPath,omitempty" json:"credentialsPath,omitempty"`
	DNSZoneName     string `yaml:"dnsZoneName,omitempty" json:"dnsZoneName,omitempty"`
}

type RHSM struct {
	Username string `yaml:"username" json:"username"`
	Password string `yaml:"password" json:"password"`
}

type Network struct {
	VPCCIDR           string `yaml:"vpcCIDR,omitempty" json:"vpcCIDR,omitempty"`
	PublicSubnetCIDR  string `yaml:"publicSubnetCIDR,omitempty" json:"publicSubnetCIDR,omitempty"`
	PrivateSubnetCIDR string `yaml:"privateSubnetCIDR,omitempty" json:"privateSubnetCIDR,omitempty"`
}

// DefaultInstallConfig returns a config with sensible defaults.
func DefaultInstallConfig() *InstallConfig {
	return &InstallConfig{
		APIVersion:        "v1",
		OCPVersion:        "4.14",
		SSHPrivateKeyPath: "~/.ssh/id_rsa",
		Platform: Platform{
			AWS: &AWSPlatform{
				Region:       "us-east-2",
				InstanceType: "t2.medium",
			},
			GCP: &GCPPlatform{
				Region:         "us-central1",
				Zone:           "us-central1-a",
				MachineType:    "e2-standard-2",
				BootDiskSizeGB: 30,
			},
		},
		Network: Network{
			VPCCIDR:           "10.0.0.0/16",
			PublicSubnetCIDR:  "10.0.0.0/20",
			PrivateSubnetCIDR: "10.0.16.0/20",
		},
	}
}

// Validate checks the install config for completeness.
func (c *InstallConfig) Validate() error {
	if c.Metadata.Name == "" {
		return fmt.Errorf("metadata.name is required")
	}
	if c.BaseDomain == "" {
		return fmt.Errorf("baseDomain is required")
	}
	if c.CloudProvider != CloudProviderAWS && c.CloudProvider != CloudProviderGCP {
		return fmt.Errorf("cloudProvider must be %q or %q", CloudProviderAWS, CloudProviderGCP)
	}
	if c.PullSecret == "" {
		return fmt.Errorf("pullSecret is required")
	}
	if c.SSHKey == "" {
		return fmt.Errorf("sshKey is required")
	}
	if c.RHSM.Username == "" {
		return fmt.Errorf("rhsm.username is required")
	}
	if c.RHSM.Password == "" {
		return fmt.Errorf("rhsm.password is required")
	}

	switch c.CloudProvider {
	case CloudProviderAWS:
		if c.Platform.AWS == nil {
			return fmt.Errorf("platform.aws is required when cloudProvider is %q", CloudProviderAWS)
		}
		if c.Platform.AWS.Region == "" {
			return fmt.Errorf("platform.aws.region is required")
		}
	case CloudProviderGCP:
		if c.Platform.GCP == nil {
			return fmt.Errorf("platform.gcp is required when cloudProvider is %q", CloudProviderGCP)
		}
		if c.Platform.GCP.Project == "" {
			return fmt.Errorf("platform.gcp.project is required")
		}
		if c.Platform.GCP.Zone == "" {
			return fmt.Errorf("platform.gcp.zone is required")
		}
	}

	return nil
}
