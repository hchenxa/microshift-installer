terraform {
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 5.0"
    }
    google = {
      source  = "hashicorp/google"
      version = "~> 5.0"
    }
  }
}

locals {
  is_aws = var.cloud_provider == "aws"
  is_gcp = var.cloud_provider == "gcp"
  ssh_user = local.is_aws ? "ec2-user" : "rhel"
  common_tags = local.is_aws ? {
    "Cluster"                                   = var.cluster_name
    "kubernetes.io/cluster/${var.cluster_name}" = "owned"
  } : {}
  base_dns_domain = local.is_aws ? var.aws_base_dns_domain : var.gcp_base_dns_domain
  node_public_ip  = try(module.aws_compute[0].public_ip, module.gcp_compute[0].public_ip)
}

provider "aws" {
  region                      = var.aws_region
  skip_credentials_validation = true
  skip_requesting_account_id  = true
}

provider "google" {
  project     = var.gcp_project
  region      = var.gcp_region
  credentials = var.gcp_credentials_path != "" ? file(var.gcp_credentials_path) : null
}

#~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~#
#      AWS MODULES                                                         #
#~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~#

module "aws_vpc" {
  count  = local.is_aws ? 1 : 0
  source = "./modules/aws/vpc"

  cluster_id          = var.cluster_name
  common_tags         = local.common_tags
  vpc_cidr            = var.vpc_cidr
  public_subnet_cidr  = var.public_subnet_cidr
  private_subnet_cidr = var.private_subnet_cidr
}

module "aws_security_group" {
  count  = local.is_aws ? 1 : 0
  source = "./modules/aws/sg"

  cluster_id  = var.cluster_name
  vpc_id      = one(module.aws_vpc[*].vpc_id)
  common_tags = local.common_tags
}

module "aws_compute" {
  count  = local.is_aws ? 1 : 0
  source = "./modules/aws/compute"

  cluster_id          = var.cluster_name
  common_tags         = local.common_tags
  subnet_id           = one(module.aws_vpc[*].public_subnet_id)
  security_group_id   = one(module.aws_security_group[*].security_group_id)
  ssh_public_key      = file(var.ssh_public_key_path)
  instance_type       = var.instance_type
  cloud_init_rendered = var.cloud_init_rendered

  depends_on = [
    module.aws_vpc,
    module.aws_security_group,
  ]
}

module "aws_dns" {
  count  = local.is_aws ? 1 : 0
  source = "./modules/aws/dns"

  cluster_id          = var.cluster_name
  aws_base_dns_domain = var.aws_base_dns_domain
  node_public_ip      = one(module.aws_compute[*].public_ip)

  depends_on = [module.aws_compute]
}

#~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~#
#      GCP MODULES                                                         #
#~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~#

module "gcp_vpc" {
  count  = local.is_gcp ? 1 : 0
  source = "./modules/gcp/vpc"

  cluster_id         = var.cluster_name
  region             = var.gcp_region
  public_subnet_cidr = var.public_subnet_cidr
}

module "gcp_firewall" {
  count  = local.is_gcp ? 1 : 0
  source = "./modules/gcp/firewall"

  cluster_id         = var.cluster_name
  network_id         = one(module.gcp_vpc[*].network_id)
  public_subnet_cidr = var.public_subnet_cidr
}

module "gcp_compute" {
  count  = local.is_gcp ? 1 : 0
  source = "./modules/gcp/compute"

  cluster_id          = var.cluster_name
  zone                = var.gcp_zone
  subnet_id           = one(module.gcp_vpc[*].subnet_id)
  ssh_public_key      = file(var.ssh_public_key_path)
  ssh_user            = local.ssh_user
  machine_type        = var.machine_type
  cloud_init_rendered = var.cloud_init_rendered
  boot_disk_size      = var.boot_disk_size

  depends_on = [
    module.gcp_vpc,
    module.gcp_firewall,
  ]
}

module "gcp_dns" {
  count  = local.is_gcp ? 1 : 0
  source = "./modules/gcp/dns"

  cluster_id     = var.cluster_name
  dns_zone_name  = var.gcp_dns_zone_name
  node_public_ip = one(module.gcp_compute[*].public_ip)

  depends_on = [module.gcp_compute]
}
