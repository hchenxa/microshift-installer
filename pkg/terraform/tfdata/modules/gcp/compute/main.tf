resource "google_compute_project_metadata_item" "ssh_keys" {
  key   = "ssh-keys"
  value = "${var.ssh_user}:${var.ssh_public_key}"
}

data "google_compute_image" "rhel" {
  family  = "rhel-9"
  project = "rhel-cloud"
}

resource "google_compute_instance" "microshift_node" {
  name         = "${var.cluster_id}-microshift"
  machine_type = var.machine_type
  zone         = var.zone
  tags         = ["${var.cluster_id}-microshift"]

  boot_disk {
    initialize_params {
      image = data.google_compute_image.rhel.self_link
      size  = var.boot_disk_size
    }
  }

  network_interface {
    subnetwork = var.subnet_id

    access_config {
      # Ephemeral public IP
    }
  }

  metadata = {
    user-data = var.cloud_init_rendered
  }

  service_account {
    scopes = ["cloud-platform"]
  }
}
