#─────────────────────────────────────────────────────────────────────────────#
#  CLOUD PROVIDER
#─────────────────────────────────────────────────────────────────────────────#

variable "cloud_provider" {
  type        = string
  description = "Target cloud provider: 'aws' or 'gcp'"
  default     = "aws"
}

#─────────────────────────────────────────────────────────────────────────────#
#  CLUSTER
#─────────────────────────────────────────────────────────────────────────────#

variable "cluster_name" {
  type        = string
  description = "Name of the cluster (used for resource naming)"
}

variable "ocp_version" {
  type        = string
  description = "Version of OpenShift / MicroShift to install"
  default     = "4.14"
}

#─────────────────────────────────────────────────────────────────────────────#
#  CLOUD-INIT (rendered by the installer)
#─────────────────────────────────────────────────────────────────────────────#

variable "cloud_init_rendered" {
  type        = string
  description = "Pre-rendered cloud-init script contents"
}

#─────────────────────────────────────────────────────────────────────────────#
#  AWS
#─────────────────────────────────────────────────────────────────────────────#

variable "aws_region" {
  type        = string
  description = "AWS region"
  default     = "us-east-2"
}

variable "aws_base_dns_domain" {
  type        = string
  description = "Base public DNS domain (Route53 hosted zone)"
  default     = ""
}

variable "instance_type" {
  type        = string
  description = "AWS EC2 instance type"
  default     = "t2.medium"
}

#─────────────────────────────────────────────────────────────────────────────#
#  GCP
#─────────────────────────────────────────────────────────────────────────────#

variable "gcp_project" {
  type        = string
  description = "GCP project ID"
  default     = ""
}

variable "gcp_region" {
  type        = string
  description = "GCP region"
  default     = "us-central1"
}

variable "gcp_zone" {
  type        = string
  description = "GCP zone"
  default     = "us-central1-a"
}

variable "gcp_credentials_path" {
  type        = string
  description = "Path to GCP service account JSON key (optional)"
  default     = ""
}

variable "gcp_base_dns_domain" {
  type        = string
  description = "Base public DNS domain matching a Cloud DNS managed zone"
  default     = ""
}

variable "gcp_dns_zone_name" {
  type        = string
  description = "Name of the Cloud DNS managed zone"
  default     = ""
}

variable "machine_type" {
  type        = string
  description = "GCP machine type"
  default     = "e2-standard-2"
}

variable "boot_disk_size" {
  type        = number
  description = "GCP boot disk size in GB"
  default     = 30
}

#─────────────────────────────────────────────────────────────────────────────#
#  SSH
#─────────────────────────────────────────────────────────────────────────────#

variable "ssh_private_key_path" {
  type        = string
  description = "Path to SSH private key"
  default     = "~/.ssh/id_rsa"
}

variable "ssh_public_key_path" {
  type        = string
  description = "Path to SSH public key"
  default     = "~/.ssh/id_rsa.pub"
}

#─────────────────────────────────────────────────────────────────────────────#
#  NETWORK
#─────────────────────────────────────────────────────────────────────────────#

variable "vpc_cidr" {
  type        = string
  description = "VPC CIDR block"
  default     = "10.0.0.0/16"
}

variable "public_subnet_cidr" {
  type        = string
  description = "Public subnet CIDR block"
  default     = "10.0.0.0/20"
}

variable "private_subnet_cidr" {
  type        = string
  description = "Private subnet CIDR block"
  default     = "10.0.16.0/20"
}
