output "vpc_id" {
  value = aws_vpc.microshift_vpc.id
}
output "public_subnet_id" {
  value = aws_subnet.microshift_public_subnet.id
}
output "internet_gateway_id" {
  value = aws_internet_gateway.microshift_internet_gw.id
}
