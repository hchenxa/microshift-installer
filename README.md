# microshift-installer

A Go-based installer for [MicroShift](https://github.com/openshift/microshift) clusters on **AWS** and **GCP**, modeled after `openshift-installer`.

It uses Terraform under the hood — generating HCL configs from an `install-config.yaml` and executing them via the [terraform-exec](https://github.com/hashicorp/terraform-exec) Go SDK.

## Prerequisites

- **Go** 1.22+ (to build)
- **Terraform** >= 1.5 **or** **OpenTofu** >= 1.6 (installed on `$PATH`)
- A **Red Hat subscription** (for RHEL + MicroShift)
- An **OpenShift pull secret** (download from https://console.redhat.com/openshift/downloads#tool-pull-secret)

Cloud-specific:

| Cloud | Requirements |
|---|---|
| **AWS** | AWS credentials (`AWS_ACCESS_KEY_ID` / `AWS_SECRET_ACCESS_KEY` or `~/.aws/credentials`); Route53 public hosted zone |
| **GCP** | GCP project with Compute Engine, Cloud DNS, and Cloud NAT APIs enabled; Cloud DNS managed zone; service account key (JSON) optional |

## Quick Start

```bash
# Build
git clone https://github.com/hchenxa/microshift-installer
cd microshift-installer
go build -o microshift-installer ./cmd/microshift-installer

# Create a cluster (interactive mode — no install-config needed)
./microshift-installer create cluster --dir=./my-cluster

# Or use a pre-written install-config.yaml
cat > install-config.yaml <<EOF
apiVersion: v1
metadata:
  name: my-cluster
baseDomain: example.com
cloudProvider: aws
pullSecret: '{"auths": {...}}'
sshKey: ssh-rsa AAAA...
rhsm:
  username: my-user
  password: my-password
platform:
  aws:
    region: us-east-2
    instanceType: t2.medium
EOF

./microshift-installer create cluster --dir=./my-cluster

# Destroy
./microshift-installer destroy cluster --dir=./my-cluster
```

## Commands

| Command | Description |
|---|---|
| `create cluster --dir=<path>` | Create a new MicroShift cluster |
| `destroy cluster --dir=<path>` | Destroy a MicroShift cluster |
| `version` | Print version |

If `--dir` is not provided, it defaults to `~/.microshift-installer/<cluster-name>/`.

## Configuration

### install-config.yaml

Full configuration reference:

```yaml
apiVersion: v1                                   # Required
metadata:
  name: my-cluster                               # Required — used for resource naming
baseDomain: example.com                           # Required — Route53 zone or Cloud DNS managed zone
cloudProvider: aws                                # Required — "aws" or "gcp"
ocpVersion: "4.14"                                # Optional — default: 4.14
pullSecret: '{...}'                               # Required — inline JSON pull secret
sshKey: |                                         # Required — public SSH key content
  ssh-rsa AAAA...
sshPrivateKeyPath: ~/.ssh/id_rsa                  # Optional — default: ~/.ssh/id_rsa
rhsm:
  username: my-user                               # Required — Red Hat subscription username
  password: my-password                           # Required — Red Hat subscription password
platform:
  aws:
    region: us-east-2                             # Optional — default: us-east-2
    instanceType: t2.medium                       # Optional — default: t2.medium
  gcp:
    project: my-project                           # Required when cloudProvider=gcp
    region: us-central1                           # Optional — default: us-central1
    zone: us-central1-a                           # Optional — default: us-central1-a
    machineType: e2-standard-2                    # Optional — default: e2-standard-2
    bootDiskSizeGB: 30                            # Optional — default: 30
    credentialsPath: ""                           # Optional — path to GCP SA key JSON
network:
  vpcCIDR: 10.0.0.0/16                            # Optional — default: 10.0.0.0/16
  publicSubnetCIDR: 10.0.0.0/20                   # Optional — default: 10.0.0.0/20
  privateSubnetCIDR: 10.0.16.0/20                 # Optional — default: 10.0.16.0/20
```

### Interactive mode

If no `install-config.yaml` exists in the asset directory, the installer starts an interactive questionnaire covering all required fields.

## Project Structure

```
microshift-installer/
├── cmd/
│   └── microshift-installer/
│       ├── main.go                 ← CLI entry point (cobra)
│       └── integration_test.go     ← Integration tests
├── pkg/
│   ├── types/
│   │   └── installconfig.go        ← InstallConfig struct + validation
│   ├── config/
│   │   ├── installconfig.go        ← YAML parse/save
│   │   └── interactive.go          ← Interactive prompts (survey)
│   ├── asset/
│   │   └── store.go                ← Asset directory management
│   ├── platform/
│   │   ├── platform.go             ← Platform interface
│   │   ├── aws.go                  ← AWS implementation
│   │   └── gcp.go                  ← GCP implementation
│   └── terraform/
│       ├── executor.go             ← terraform-exec wrapper
│       ├── config.go               ← Write embedded .tf + cloud-init
│       └── tfdata/                 ← Embedded HCL modules
│           ├── main.tf, variables.tf, output.tf
│           ├── cloud-init.sh       ← Cloud-init template (text/template)
│           └── modules/
│               ├── aws/{vpc,compute,sg,dns}/
│               └── gcp/{vpc,compute,firewall,dns}/
├── go.mod / go.sum
└── README.md
```

## How It Works

1. **Config**: Loads `install-config.yaml` from the asset directory (or interactively creates one)
2. **Generate**: Writes embedded HCL terraform files and a rendered cloud-init script to the asset directory
3. **Initialize**: Runs `terraform init` via `terraform-exec`
4. **Apply**: Runs `terraform apply` to provision infrastructure and install MicroShift via cloud-init
5. **Output**: Displays the node public IP, SSH command, and kubeconfig retrieval command
6. **Destroy**: Runs `terraform destroy` to tear down all cloud resources

## Outputs

After successful creation:

```
=== Cluster created successfully ===
Node Public IP:            54.123.45.67
SSH Command:               ssh -i ~/.ssh/id_rsa ec2-user@54.123.45.67
Kubeconfig Retrieval:      ssh -i ~/.ssh/id_rsa ec2-user@54.123.45.67 sudo cat /var/lib/microshift/resources/kubeadmin/my-cluster.example.com/kubeconfig
DNS FQDN:                  my-cluster.example.com
```

## Terraform State

Terraform state is stored in the asset directory under `terraform/terraform.tfstate`. Keep this directory safe — it's required for `destroy cluster`.

## Building from Source

```bash
go build -o microshift-installer ./cmd/microshift-installer
```

To cross-compile:

```bash
GOOS=linux GOARCH=amd64 go build -o microshift-installer ./cmd/microshift-installer
```

## Running Tests

```bash
# Unit / integration tests
go test -v -run TestIntegration ./cmd/microshift-installer/
```

## License

Apache 2.0
