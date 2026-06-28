output "node_ssh" {
  description = "SSH command for accessing the MicroShift node"
  value       = "ssh -i ${var.ssh_private_key_path} ${local.ssh_user}@${local.node_public_ip}"
}

output "kubeconfig_file" {
  description = "Command to retrieve the kubeconfig file from the node"
  value       = "ssh -i ${var.ssh_private_key_path} ${local.ssh_user}@${local.node_public_ip} sudo cat /var/lib/microshift/resources/kubeadmin/${var.cluster_name}.${local.base_dns_domain}/kubeconfig"
}

output "node_public_ip" {
  description = "Public IP of the MicroShift node"
  value       = local.node_public_ip
}

output "dns_fqdn" {
  description = "Fully qualified DNS name (GCP only)"
  value       = try(module.gcp_dns[0].cluster_fqdn, null)
}
