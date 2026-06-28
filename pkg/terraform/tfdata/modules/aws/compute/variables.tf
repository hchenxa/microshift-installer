variable "cluster_id" {
  type = string
}
variable "common_tags" {
  type = map(string)
  default = {}
}
variable "subnet_id" {
  type = string
}
variable "security_group_id" {
  type = string
}
variable "ssh_public_key" {
  type = string
}
variable "instance_type" {
  type = string
}
variable "cloud_init_rendered" {
  type = string
}
