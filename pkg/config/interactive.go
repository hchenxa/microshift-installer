package config

import (
	"fmt"

	"github.com/AlecAivazis/survey/v2"
	"github.com/hchenxa/microshift-installer/pkg/types"
)

const (
	defaultSSHKeyPath = "~/.ssh/id_rsa.pub"
)

// Interactive prompts the user for all required fields that are empty and returns the filled config.
// cfg is used as the starting point (it may already have defaults or partial values).
func Interactive(cfg *types.InstallConfig) error {
	qs := []*survey.Question{}

	// ── Cluster identity ──
	if cfg.Metadata.Name == "" {
		qs = append(qs, &survey.Question{
			Name: "clusterName",
			Prompt: &survey.Input{
				Message: "Cluster name",
				Help:    "A short name used to tag cloud resources",
			},
			Validate: survey.Required,
		})
	}
	if cfg.BaseDomain == "" {
		qs = append(qs, &survey.Question{
			Name: "baseDomain",
			Prompt: &survey.Input{
				Message: "Base DNS domain",
				Help:    "Public DNS domain (Route53 hosted zone for AWS, Cloud DNS managed zone for GCP)",
			},
			Validate: survey.Required,
		})
	}

	// ── Cloud provider ──
	if cfg.CloudProvider == "" {
		qs = append(qs, &survey.Question{
			Name: "cloudProvider",
			Prompt: &survey.Select{
				Message: "Cloud provider",
				Options: []string{"aws", "gcp"},
				Default: "aws",
			},
			Validate: survey.Required,
		})
	}

	// ── AWS-specific ──
	if cfg.CloudProvider == types.CloudProviderAWS || cfg.CloudProvider == "" {
		if cfg.Platform.AWS == nil {
			cfg.Platform.AWS = &types.AWSPlatform{}
		}
		if cfg.Platform.AWS.Region == "" {
			qs = append(qs, &survey.Question{
				Name: "awsRegion",
				Prompt: &survey.Input{
					Message: "AWS region",
					Default: "us-east-2",
				},
				Validate: survey.Required,
			})
		}
		if cfg.Platform.AWS.InstanceType == "" {
			qs = append(qs, &survey.Question{
				Name: "awsInstanceType",
				Prompt: &survey.Input{
					Message: "AWS instance type",
					Default: "t2.medium",
				},
			})
		}
	}

	// ── GCP-specific (only if selected) ──
	if cfg.CloudProvider == types.CloudProviderGCP || cfg.CloudProvider == "" {
		type tempGCP struct {
			Project         string
			GCPRegion       string
			GCPZone         string
			MachineType     string
			BootDiskSizeGB  int
			CredentialsPath string
		}
		// We only ask GCP questions if the user has selected GCP.
		// If cloudProvider is empty, skip GCP questions for now —
		// they'll be asked after the user picks the provider.
	}

	// ── RHSM ──
	if cfg.RHSM.Username == "" {
		qs = append(qs, &survey.Question{
			Name: "rhsmUsername",
			Prompt: &survey.Input{
				Message: "Red Hat subscription username",
			},
			Validate: survey.Required,
		})
	}
	if cfg.RHSM.Password == "" {
		qs = append(qs, &survey.Question{
			Name: "rhsmPassword",
			Prompt: &survey.Password{
				Message: "Red Hat subscription password",
			},
			Validate: survey.Required,
		})
	}

	// ── Pull secret ──
	if cfg.PullSecret == "" {
		qs = append(qs, &survey.Question{
			Name: "pullSecret",
			Prompt: &survey.Multiline{
				Message: "OpenShift pull secret (JSON)",
				Help:    "Paste the full JSON pull secret from https://console.redhat.com/openshift/downloads#tool-pull-secret",
			},
			Validate: survey.Required,
		})
	}

	// ── SSH key ──
	if cfg.SSHKey == "" {
		qs = append(qs, &survey.Question{
			Name: "sshKey",
			Prompt: &survey.Multiline{
				Message: "SSH public key content",
				Help:    fmt.Sprintf("Paste the content of your public key (default file: %s)", defaultSSHKeyPath),
			},
			Validate: survey.Required,
		})
	}

	// Run the survey if there are questions to ask.
	answers := struct {
		ClusterName     string
		BaseDomain      string
		CloudProvider   string
		AwsRegion       string
		AwsInstanceType string
		RhsmUsername    string
		RhsmPassword    string
		PullSecret      string
		SSHKey          string
	}{}
	if len(qs) > 0 {
		if err := survey.Ask(qs, &answers); err != nil {
			return fmt.Errorf("interactive input cancelled: %w", err)
		}
	}

	// Map answers back to config.
	if answers.ClusterName != "" {
		cfg.Metadata.Name = answers.ClusterName
	}
	if answers.BaseDomain != "" {
		cfg.BaseDomain = answers.BaseDomain
	}
	if answers.CloudProvider != "" {
		cfg.CloudProvider = answers.CloudProvider
	}
	if answers.AwsRegion != "" {
		cfg.Platform.AWS.Region = answers.AwsRegion
	}
	if answers.AwsInstanceType != "" {
		cfg.Platform.AWS.InstanceType = answers.AwsInstanceType
	}
	if answers.RhsmUsername != "" {
		cfg.RHSM.Username = answers.RhsmUsername
	}
	if answers.RhsmPassword != "" {
		cfg.RHSM.Password = answers.RhsmPassword
	}
	if answers.PullSecret != "" {
		cfg.PullSecret = answers.PullSecret
	}
	if answers.SSHKey != "" {
		cfg.SSHKey = answers.SSHKey
	}

	// If GCP selected, ask GCP-specific questions now.
	if cfg.CloudProvider == types.CloudProviderGCP {
		gcpQs := []*survey.Question{}
		if cfg.Platform.GCP == nil {
			cfg.Platform.GCP = &types.GCPPlatform{}
		}
		if cfg.Platform.GCP.Project == "" {
			gcpQs = append(gcpQs, &survey.Question{
				Name: "gcpProject",
				Prompt: &survey.Input{
					Message: "GCP project ID",
				},
				Validate: survey.Required,
			})
		}
		if cfg.Platform.GCP.Zone == "" {
			gcpQs = append(gcpQs, &survey.Question{
				Name: "gcpZone",
				Prompt: &survey.Input{
					Message: "GCP zone",
					Default: "us-central1-a",
				},
			})
		}
		if cfg.Platform.GCP.MachineType == "" {
			gcpQs = append(gcpQs, &survey.Question{
				Name: "gcpMachineType",
				Prompt: &survey.Input{
					Message: "GCP machine type",
					Default: "e2-standard-2",
				},
			})
		}
		if cfg.Platform.GCP.BootDiskSizeGB == 0 {
			gcpQs = append(gcpQs, &survey.Question{
				Name: "gcpBootDiskSize",
				Prompt: &survey.Input{
					Message: "GCP boot disk size (GB)",
					Default: "30",
				},
			})
		}
		if len(gcpQs) > 0 {
			gcpAnswers := struct {
				GcpProject       string
				GcpZone          string
				GcpMachineType   string
				GcpBootDiskSize  int
			}{}
			if err := survey.Ask(gcpQs, &gcpAnswers); err != nil {
				return fmt.Errorf("GCP interactive input cancelled: %w", err)
			}
			if gcpAnswers.GcpProject != "" {
				cfg.Platform.GCP.Project = gcpAnswers.GcpProject
			}
			if gcpAnswers.GcpZone != "" {
				cfg.Platform.GCP.Zone = gcpAnswers.GcpZone
			}
			if gcpAnswers.GcpMachineType != "" {
				cfg.Platform.GCP.MachineType = gcpAnswers.GcpMachineType
			}
			if gcpAnswers.GcpBootDiskSize > 0 {
				cfg.Platform.GCP.BootDiskSizeGB = gcpAnswers.GcpBootDiskSize
			}
		}
	}

	return nil
}
