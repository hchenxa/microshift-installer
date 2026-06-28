variable "cluster_id" {
  type = string
}
variable "common_tags" {
  type = map(string)
  default = {}
}
variable "vpc_cidr" {
  type = string
}
variable "public_subnet_cidr" {
  type = string
}
variable "private_subnet_cidr" {
  type = string
}
