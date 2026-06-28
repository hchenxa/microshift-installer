resource "aws_key_pair" "default" {
  key_name   = "${var.cluster_id}_ssh_key"
  public_key = var.ssh_public_key
}

data "aws_ami" "rhel" {
  most_recent = true
  owners      = ["309956199498"] # Red Hat's account ID

  filter {
    name   = "architecture"
    values = ["x86_64"]
  }
  filter {
    name   = "root-device-type"
    values = ["ebs"]
  }
  filter {
    name   = "virtualization-type"
    values = ["hvm"]
  }
  filter {
    name   = "name"
    values = ["RHEL-9.2.0_HVM*"]
  }
}

resource "aws_instance" "microshift_node" {
  ami           = data.aws_ami.rhel.id
  instance_type = var.instance_type
  key_name      = aws_key_pair.default.key_name
  subnet_id     = var.subnet_id
  vpc_security_group_ids = [
    var.security_group_id,
  ]
  associate_public_ip_address = true
  user_data                   = var.cloud_init_rendered

  tags = merge(
    var.common_tags,
    { "Name" = "${var.cluster_id}-microshift" }
  )
}
