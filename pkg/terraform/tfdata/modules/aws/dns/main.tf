data "aws_route53_zone" "base_dns" {
  name         = var.aws_base_dns_domain
  private_zone = false
}

resource "aws_route53_record" "public_dns_record" {
  zone_id = data.aws_route53_zone.base_dns.zone_id
  name    = var.cluster_id
  type    = "A"
  ttl     = 300
  records = [var.node_public_ip]
}
