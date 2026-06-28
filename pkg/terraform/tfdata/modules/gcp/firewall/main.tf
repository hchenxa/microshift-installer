resource "google_compute_firewall" "allow_ssh" {
  name    = "${var.cluster_id}-allow-ssh"
  network = var.network_id

  allow {
    protocol = "tcp"
    ports    = ["22"]
  }

  source_ranges = ["0.0.0.0/0"]
  target_tags   = ["${var.cluster_id}-microshift"]
}

resource "google_compute_firewall" "allow_api" {
  name    = "${var.cluster_id}-allow-api"
  network = var.network_id

  allow {
    protocol = "tcp"
    ports    = ["6443"]
  }

  source_ranges = ["0.0.0.0/0"]
  target_tags   = ["${var.cluster_id}-microshift"]
}

resource "google_compute_firewall" "allow_internal" {
  name    = "${var.cluster_id}-allow-internal"
  network = var.network_id

  allow {
    protocol = "tcp"
    ports    = ["1-65535"]
  }
  allow {
    protocol = "udp"
    ports    = ["1-65535"]
  }
  allow {
    protocol = "icmp"
  }

  source_ranges = [var.public_subnet_cidr]
}
