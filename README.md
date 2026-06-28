# microshift-installer

A Go-based installer for [MicroShift](https://github.com/openshift/microshift) clusters on **AWS** and **GCP**, modeled after `openshift-installer`.

Unlike wrapping Terraform HCL, this installer uses the cloud provider's **native Go SDKs** to provision resources directly:

- **AWS**: [aws-sdk-go-v2](https://github.com/aws/aws-sdk-go-v2) — EC2, VPC, Route53
- **GCP**: [google-cloud-go](https://github.com/googleapis/google-cloud-go) / [google-api-go-client](https://github.com/googleapis/google-api-go-client) — Compute Engine, Cloud DNS

## Prerequisites

- **Go** 1.22+ (to build)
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

# Create a cluster (interactive mode — prompts for all required fields)
./microshift-installer create cluster --dir=./my-cluster

# Or use a pre-written install-config.yaml (see examples/)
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

Full reference — see [`examples/install-config.yaml.example`](examples/install-config.yaml.example) for a completed template.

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
    dnsZoneName: ""                               # Required for GCP DNS — Cloud DNS managed zone name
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
│       └── main.go                        ← CLI entry point (cobra)
├── pkg/
│   ├── types/
│   │   └── installconfig.go               ← InstallConfig struct + validation
│   ├── config/
│   │   ├── installconfig.go               ← YAML parse/save
│   │   └── interactive.go                 ← Interactive prompts (survey)
│   ├── asset/
│   │   └── store.go                       ← Asset directory management
│   ├── state/
│   │   └── state.go                       ← Cluster resource state (JSON)
│   └── platform/
│       ├── platform.go                    ← Platform interface
│       ├── aws.go                         ← AWS: EC2, VPC, Route53 via aws-sdk-go-v2
│       └── gcp.go                         ← GCP: Compute Engine, DNS via google-cloud-go
├── examples/
│   └── install-config.yaml.example        ← Example config template
├── go.mod / go.sum
└── README.md
```

## How It Works

1. **Config**: Loads `install-config.yaml` from the asset directory (or interactively creates one)
2. **Create**: The selected platform implementation calls cloud SDK APIs directly:
   - AWS: CreateVPC → CreateInternetGateway → CreateSubnet → CreateRouteTable → CreateSecurityGroup → ImportKeyPair → RunInstances → Route53 Upsert
   - GCP: InsertNetwork → InsertSubnetwork → InsertRouter/NAT → InsertFirewall → InsertInstance → DNS Create
3. **State**: Every created resource is recorded in `cluster-state.json` in the asset directory
4. **Output**: Displays the node public IP, SSH command, and kubeconfig retrieval command
5. **Destroy**: Reads the state file and deletes resources in reverse creation order

## State Management

The `cluster-state.json` file tracks every cloud resource. It is critical for destruction — keep it safe alongside the asset directory.

```json
{
  "resources": [
    { "name": "vpc", "type": "aws_vpc", "provider": "aws", "id": "vpc-abc123" },
    { "name": "microshift_node", "type": "aws_instance", "provider": "aws", "id": "i-abc123" }
  ]
}
```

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
go test ./...
```
