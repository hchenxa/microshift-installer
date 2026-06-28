package asset

import (
	"fmt"
	"os"
	"path/filepath"
)

const (
	InstallConfigFile  = "install-config.yaml"
	TerraformDirName   = "terraform"
	ClusterStateFile   = "cluster-state.json"
	terraformDirPrefix = ""
)

// Store manages the asset directory for a single cluster installation.
// This mirrors the terraform state / asset directory concept from openshift-installer.
type Store struct {
	dir string
}

// NewStore creates or opens an asset store at the given directory.
func NewStore(dir string) (*Store, error) {
	if dir == "" {
		return nil, fmt.Errorf("asset directory path is empty")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("resolving asset directory: %w", err)
	}
	if err := os.MkdirAll(abs, 0755); err != nil {
		return nil, fmt.Errorf("creating asset directory %s: %w", abs, err)
	}
	return &Store{dir: abs}, nil
}

// Dir returns the asset directory path.
func (s *Store) Dir() string {
	return s.dir
}

// TerraformDir returns the path where terraform configs should be written.
func (s *Store) TerraformDir() string {
	return filepath.Join(s.dir, TerraformDirName)
}

// Path returns a path within the asset directory.
func (s *Store) Path(elem ...string) string {
	return filepath.Join(append([]string{s.dir}, elem...)...)
}

// ConfigPath returns the path to install-config.yaml within the asset directory.
func (s *Store) ConfigPath() string {
	return filepath.Join(s.dir, InstallConfigFile)
}

// ConfigExists checks if install-config.yaml exists in the asset directory.
func (s *Store) ConfigExists() bool {
	_, err := os.Stat(s.ConfigPath())
	return err == nil
}
