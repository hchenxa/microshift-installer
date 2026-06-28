output "cluster_fqdn" {
  value = google_dns_record_set.cluster_a.name
}
