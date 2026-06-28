#!/usr/bin/env bash
set -euxo pipefail

# Write the OpenShift pull secret (base64 encoded to avoid escaping issues)
echo "{{.OpenShiftPullSecretB64}}" | base64 -d > /tmp/openshift-pull-secret

sudo yum -y update

# Update the Hostname
hostnamectl hostname {{.NodeName}}.{{.BaseDNSDomain}}

# Register system
sudo subscription-manager unregister || true
sudo subscription-manager register --username {{.RHSubscriptionUsername}} --password {{.RHSubscriptionPassword}}
subscription-manager config --rhsm.manage_repos=1
sudo subscription-manager refresh
sudo subscription-manager repos --enable rhocp-{{.OCPVersion}}-for-rhel-9-$(uname -m)-rpms --enable fast-datapath-for-rhel-9-$(uname -m)-rpms

# Install microshift
sudo dnf install -y microshift

# Copy the image pull secret
sudo cp /tmp/openshift-pull-secret /etc/crio/openshift-pull-secret
sudo chown root:root /etc/crio/openshift-pull-secret
sudo chmod 600 /etc/crio/openshift-pull-secret

# Configure the baseDomain
sudo cp /etc/microshift/config.yaml.default /etc/microshift/config.yaml
sudo sed -i "s/#baseDomain: microshift.example.com/baseDomain: {{.BaseDNSDomain}}/g" /etc/microshift/config.yaml

# Start microshift
sudo systemctl start microshift
sudo systemctl enable microshift

touch /home/{{.SSHUser}}/cloud-init-complete
