package terraform

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/hashicorp/terraform-exec/tfexec"
)

// OutputMeta is the structure returned by 'terraform output -json'.
type OutputMeta struct {
	Sensitive bool            `json:"sensitive"`
	Type      json.RawMessage `json:"type"`
	Value     json.RawMessage `json:"value"`
}

// Executor wraps terraform-exec to manage a MicroShift cluster.
type Executor struct {
	tf       *tfexec.Terraform
	workDir  string
	varsPath string
}

// NewExecutor creates an Executor working in the given directory.
func NewExecutor(workDir string) (*Executor, error) {
	if err := os.MkdirAll(workDir, 0755); err != nil {
		return nil, fmt.Errorf("creating terraform work dir: %w", err)
	}

	tfPath, err := findTerraformBinary()
	if err != nil {
		return nil, err
	}

	tf, err := tfexec.NewTerraform(workDir, tfPath)
	if err != nil {
		return nil, fmt.Errorf("initializing terraform exec: %w", err)
	}

	return &Executor{
		tf:       tf,
		workDir:  workDir,
		varsPath: filepath.Join(workDir, "terraform.tfvars.json"),
	}, nil
}

// findTerraformBinary looks for terraform or tofu on $PATH.
func findTerraformBinary() (string, error) {
	candidates := []string{"tofu", "terraform"}
	for _, name := range candidates {
		if path, err := exec.LookPath(name); err == nil {
			log.Printf("Using terraform binary: %s", path)
			return path, nil
		}
	}
	return "", fmt.Errorf("terraform or tofu binary not found on $PATH; install it from https://developer.hashicorp.com/terraform/install or https://opentofu.org")
}

// WriteTFVars writes the terraform variable map as terraform.tfvars.json.
func (e *Executor) WriteTFVars(vars map[string]interface{}) error {
	data, err := json.MarshalIndent(vars, "", "  ")
	if err != nil {
		return fmt.Errorf("marshalling tfvars: %w", err)
	}
	if err := os.WriteFile(e.varsPath, data, 0644); err != nil {
		return fmt.Errorf("writing %s: %w", e.varsPath, err)
	}
	log.Printf("Wrote terraform variables to %s", e.varsPath)
	return nil
}

// Init runs terraform init in the work directory.
func (e *Executor) Init(ctx context.Context) error {
	log.Printf("Running terraform init in %s…", e.workDir)
	if err := e.tf.Init(ctx, tfexec.Upgrade(true)); err != nil {
		return fmt.Errorf("terraform init failed: %w", err)
	}
	log.Printf("terraform init successful")
	return nil
}

// Apply runs terraform apply.
func (e *Executor) Apply(ctx context.Context) error {
	log.Printf("Running terraform apply…")
	if err := e.tf.Apply(ctx); err != nil {
		return fmt.Errorf("terraform apply failed: %w", err)
	}
	log.Printf("terraform apply successful")
	return nil
}

// Destroy runs terraform destroy.
func (e *Executor) Destroy(ctx context.Context) error {
	log.Printf("Running terraform destroy…")
	if err := e.tf.Destroy(ctx); err != nil {
		return fmt.Errorf("terraform destroy failed: %w", err)
	}
	log.Printf("terraform destroy successful")
	return nil
}

// Outputs returns the terraform outputs as a map.
func (e *Executor) Outputs(ctx context.Context) (map[string]OutputMeta, error) {
	outputs, err := e.tf.Output(ctx)
	if err != nil {
		return nil, fmt.Errorf("reading terraform outputs: %w", err)
	}
	// Convert to our OutputMeta format
	result := make(map[string]OutputMeta, len(outputs))
	for k, v := range outputs {
		result[k] = OutputMeta{
			Sensitive: v.Sensitive,
			Type:      v.Type,
			Value:     v.Value,
		}
	}
	return result, nil
}
