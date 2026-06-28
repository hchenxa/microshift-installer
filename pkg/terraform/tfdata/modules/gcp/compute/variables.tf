variable "cluster_id" {
  type = string
}
variable "zone" {
  type = string
}
variable "subnet_id" {
  type = string
}
variable "ssh_public_key" {
  type = string
}
variable "ssh_user" {
  type = string
}
variable "machine_type" {
  type = string
}
variable "cloud_init_rendered" {
  type = string
}
variable "boot_disk_size" {
  type = number
  default = 30
}
