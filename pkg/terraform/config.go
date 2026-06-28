package terraform

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"text/template"
)

//go:embed tfdata
var tfDataFS embed.FS

//go:embed tfdata/cloud-init.sh
var cloudInitTemplateRaw string

const tfDataRoot = "tfdata"

// CloudInitData holds the template variables for the cloud-init script.
type CloudInitData struct {
	BaseDNSDomain          string
	NodeName               string
	OCPVersion             string
	RHSubscriptionUsername string
	RHSubscriptionPassword string
	SSHUser                string
	OpenShiftPullSecretB64 string
}

// WriteConfig writes all embedded terraform config files and the rendered
// cloud-init script into the given directory.
func WriteConfig(dir string, cloudData *CloudInitData) error {
	// 1. Write embedded terraform .tf files (everything in tfdata/ except cloud-init.sh).
	if err := writeEmbeddedTF(dir); err != nil {
		return fmt.Errorf("writing terraform files: %w", err)
	}

	// 2. Render and write the cloud-init script into the terraform directory.
	//    terraform receives the rendered cloud-init as a variable, but we also
	//    write it out for reference.
	if err := writeCloudInit(filepath.Join(dir, "cloud-init.sh"), cloudData); err != nil {
		return fmt.Errorf("writing cloud-init: %w", err)
	}

	return nil
}

// writeEmbeddedTF recursively copies all .tf files from the embedded tfdata directory into dir.
func writeEmbeddedTF(dir string) error {
	return fs.WalkDir(tfDataFS, tfDataRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		// Compute the relative path stripping the tfdata prefix.
		rel := strings.TrimPrefix(path, tfDataRoot)
		rel = strings.TrimPrefix(rel, "/")
		target := filepath.Join(dir, rel)

		if d.IsDir() {
			return os.MkdirAll(target, 0755)
		}

		// Only copy .tf files (skip cloud-init.sh which is handled separately).
		if !strings.HasSuffix(path, ".tf") {
			return nil
		}

		data, err := tfDataFS.ReadFile(path)
		if err != nil {
			return fmt.Errorf("reading embedded %s: %w", path, err)
		}
		if err := os.WriteFile(target, data, 0644); err != nil {
			return fmt.Errorf("writing %s: %w", target, err)
		}
		return nil
	})
}

// writeCloudInit renders the cloud-init template to the specified path.
func writeCloudInit(path string, data *CloudInitData) error {
	rendered, err := RenderCloudInit(data)
	if err != nil {
		return err
	}
	return os.WriteFile(path, []byte(rendered), 0644)
}

// RenderCloudInit renders the cloud-init template to a string.
func RenderCloudInit(data *CloudInitData) (string, error) {
	tmpl, err := template.New("cloud-init").Parse(cloudInitTemplateRaw)
	if err != nil {
		return "", fmt.Errorf("parsing cloud-init template: %w", err)
	}

	var buf strings.Builder
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("rendering cloud-init template: %w", err)
	}
	return buf.String(), nil
}
