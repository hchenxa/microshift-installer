data "google_dns_managed_zone" "base_dns" {
  name = var.dns_zone_name
}

resource "google_dns_record_set" "cluster_a" {
  name         = "${var.cluster_id}.${data.google_dns_managed_zone.base_dns.dns_name}"
  type         = "A"
  ttl          = 300
  managed_zone = data.google_dns_managed_zone.base_dns.name

  rrdatas = [var.node_public_ip]
}
