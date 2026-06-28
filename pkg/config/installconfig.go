package config

import (
	"fmt"
	"os"

	"github.com/hchenxa/microshift-installer/pkg/types"
	"gopkg.in/yaml.v3"
)

const installConfigFilename = "install-config.yaml"

// LoadInstallConfig reads an install-config.yaml file from the given path.
func LoadInstallConfig(path string) (*types.InstallConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading install config %s: %w", path, err)
	}

	cfg := types.DefaultInstallConfig()
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parsing install config: %w", err)
	}

	// Fields not set in the YAML keep their defaults from DefaultInstallConfig.
	return cfg, nil
}

// SaveInstallConfig writes an InstallConfig to YAML at the given path.
func SaveInstallConfig(cfg *types.InstallConfig, path string) error {
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("marshalling install config: %w", err)
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		return fmt.Errorf("writing install config %s: %w", path, err)
	}
	return nil
}
