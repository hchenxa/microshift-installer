resource "aws_security_group" "microshift_sg" {
  name        = "${var.cluster_id}-sg"
  description = "MicroShift cluster security group"
  vpc_id      = var.vpc_id

  tags = merge(
    var.common_tags,
    { "Name" = "${var.cluster_id}-sg" }
  )
}

# SSH access from anywhere
resource "aws_vpc_security_group_ingress_rule" "ssh" {
  security_group_id = aws_security_group.microshift_sg.id
  cidr_ipv4         = "0.0.0.0/0"
  from_port         = 22
  to_port           = 22
  ip_protocol       = "tcp"
}

# MicroShift API (6443)
resource "aws_vpc_security_group_ingress_rule" "api" {
  security_group_id = aws_security_group.microshift_sg.id
  cidr_ipv4         = "0.0.0.0/0"
  from_port         = 6443
  to_port           = 6443
  ip_protocol       = "tcp"
}

# mDNS / DNS-SD (5353)
resource "aws_vpc_security_group_ingress_rule" "mdns" {
  security_group_id = aws_security_group.microshift_sg.id
  cidr_ipv4         = "0.0.0.0/0"
  from_port         = 5353
  to_port           = 5353
  ip_protocol       = "udp"
}

# All outbound traffic
resource "aws_vpc_security_group_egress_rule" "all" {
  security_group_id = aws_security_group.microshift_sg.id
  cidr_ipv4         = "0.0.0.0/0"
  ip_protocol       = "-1"
}
