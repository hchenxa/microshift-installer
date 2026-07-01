package v1alpha1

import (
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// MicroShiftDeploymentPhase describes the lifecycle phase of a deployment.
type MicroShiftDeploymentPhase string

const (
	// DeploymentPhasePending means the deployment has been created but provisioning
	// has not yet started.
	DeploymentPhasePending MicroShiftDeploymentPhase = "Pending"
	// DeploymentPhaseProvisioning means a provisioner is actively creating resources.
	DeploymentPhaseProvisioning MicroShiftDeploymentPhase = "Provisioning"
	// DeploymentPhaseReady means the cluster is fully provisioned and available.
	DeploymentPhaseReady MicroShiftDeploymentPhase = "Ready"
	// DeploymentPhaseDeleting means the cluster is being torn down.
	DeploymentPhaseDeleting MicroShiftDeploymentPhase = "Deleting"
	// DeploymentPhaseFailed means provisioning or destruction has failed.
	DeploymentPhaseFailed MicroShiftDeploymentPhase = "Failed"
)

const (
	// MicroShiftDeploymentFinalizer is used to ensure cluster resources are destroyed
	// before the CR is deleted.
	MicroShiftDeploymentFinalizer = "microshiftdeployment.cluster-install.io/finalizer"
)

// ConfigMapRef references a ConfigMap by name in the same namespace.
type ConfigMapRef struct {
	// Name is the name of the ConfigMap containing install-config.yaml.
	Name string `json:"name"`
}

// SecretRef references a Secret by name in the same namespace.
type SecretRef struct {
	// Name is the name of the Secret.
	Name string `json:"name"`
}

// CredentialsRef holds references to cloud-provider credential secrets.
type CredentialsRef struct {
	// GCPServiceAccountKey references a Secret containing a GCP service account key.
	// The Secret should have a key named "service-account.json".
	// +optional
	GCPServiceAccountKey *SecretRef `json:"gcpServiceAccountKey,omitempty"`
}

// ClusterInfo holds post-creation information about the provisioned cluster.
type ClusterInfo struct {
	// NodePublicIP is the public IP address of the MicroShift node.
	// +optional
	NodePublicIP string `json:"nodePublicIP,omitempty"`
	// SSHCommand is a shell command to SSH into the node.
	// +optional
	SSHCommand string `json:"sshCommand,omitempty"`
	// KubeconfigCommand is a shell command to retrieve the kubeconfig.
	// +optional
	KubeconfigCommand string `json:"kubeconfigCommand,omitempty"`
	// DNSFQDN is the fully qualified DNS name of the cluster, if configured.
	// +optional
	DNSFQDN string `json:"dnsFQDN,omitempty"`
}

// ResourceRecord represents a single cloud resource created for this cluster.
type ResourceRecord struct {
	// Name is the logical name (e.g. "vpc", "microshift_node").
	Name string `json:"name"`
	// Type is the resource type (e.g. "aws_vpc", "gcp_compute_instance").
	Type string `json:"type"`
	// Provider is the cloud provider ("aws" or "gcp").
	Provider string `json:"provider"`
	// ID is the cloud resource identifier.
	ID string `json:"id"`
}

// MicroShiftDeploymentSpec defines the desired state of a MicroShift deployment.
type MicroShiftDeploymentSpec struct {
	// ClusterName is used for naming cloud resources. Defaults to metadata.name.
	// +optional
	ClusterName string `json:"clusterName,omitempty"`

	// InstallConfigRef references a ConfigMap containing install-config.yaml.
	// The ConfigMap must exist in the same namespace as this CR.
	// +optional
	InstallConfigRef *ConfigMapRef `json:"installConfigRef,omitempty"`

	// CredentialsRef holds references to cloud-provider credential secrets.
	// +optional
	CredentialsRef *CredentialsRef `json:"credentialsRef,omitempty"`

	// ProvisionTimeoutSeconds is the timeout for provisioning operations.
	// Defaults to 1800 (30 minutes).
	// +optional
	ProvisionTimeoutSeconds *int32 `json:"provisionTimeoutSeconds,omitempty"`

	// AutoDestroy controls whether cloud resources are automatically destroyed
	// when this CR is deleted. Defaults to true.
	// +optional
	AutoDestroy *bool `json:"autoDestroy,omitempty"`
}

// MicroShiftDeploymentStatus defines the observed state.
type MicroShiftDeploymentStatus struct {
	// Phase is the current lifecycle phase.
	// +optional
	Phase MicroShiftDeploymentPhase `json:"phase,omitempty"`

	// Conditions represent the latest available observations.
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`

	// ProvisionerRef references the active MicroShiftProvisioner managing this deployment.
	// +optional
	ProvisionerRef *corev1.ObjectReference `json:"provisionerRef,omitempty"`

	// ClusterInfo holds post-creation cluster details.
	// +optional
	ClusterInfo *ClusterInfo `json:"clusterInfo,omitempty"`

	// Resources lists all cloud resources created for this cluster.
	// This is used during destroy to know which resources to tear down.
	// +optional
	Resources []ResourceRecord `json:"resources,omitempty"`

	// ObservedGeneration is the last generation that was reconciled.
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:object:generate=true
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Phase",type="string",JSONPath=".status.phase",description="Current phase"
// +kubebuilder:printcolumn:name="Age",type="date",JSONPath=".metadata.creationTimestamp"

// MicroShiftDeployment is the Schema for managing MicroShift cluster deployments.
type MicroShiftDeployment struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   MicroShiftDeploymentSpec   `json:"spec,omitempty"`
	Status MicroShiftDeploymentStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:object:generate=true

// MicroShiftDeploymentList contains a list of MicroShiftDeployment.
type MicroShiftDeploymentList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []MicroShiftDeployment `json:"items"`
}

func init() {
	SchemeBuilder.Register(&MicroShiftDeployment{}, &MicroShiftDeploymentList{})
}
