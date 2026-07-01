package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// ProvisionerOperation describes the operation a provisioner should perform.
type ProvisionerOperation string

const (
	// OperationCreate means the provisioner is creating a new cluster.
	OperationCreate ProvisionerOperation = "Create"
	// OperationDestroy means the provisioner is tearing down a cluster.
	OperationDestroy ProvisionerOperation = "Destroy"
)

// ProvisionerPhase describes the lifecycle phase of a provisioner.
type ProvisionerPhase string

const (
	// ProvisionerPhasePending means the provisioner has been created but work
	// has not yet started.
	ProvisionerPhasePending ProvisionerPhase = "Pending"
	// ProvisionerPhaseRunning means the provisioner is actively creating or
	// destroying resources.
	ProvisionerPhaseRunning ProvisionerPhase = "Running"
	// ProvisionerPhaseSucceeded means the operation completed successfully.
	ProvisionerPhaseSucceeded ProvisionerPhase = "Succeeded"
	// ProvisionerPhaseFailed means the operation failed.
	ProvisionerPhaseFailed ProvisionerPhase = "Failed"
)

// MicroShiftProvisionerSpec defines the desired state of a provisioner.
type MicroShiftProvisionerSpec struct {
	// ClusterName is the name of the cluster (used for resource naming).
	ClusterName string `json:"clusterName"`

	// Operation is the operation to perform: "Create" or "Destroy".
	Operation ProvisionerOperation `json:"operation"`

	// InstallConfig is the full install configuration, serialised from the
	// referenced ConfigMap by the deployment controller.
	// +optional
	InstallConfig string `json:"installConfig,omitempty"`

	// CloudProvider is "aws" or "gcp".
	CloudProvider string `json:"cloudProvider"`

	// CredentialsRef holds references to cloud-provider credential secrets.
	// +optional
	CredentialsRef *CredentialsRef `json:"credentialsRef,omitempty"`

	// Resources lists the cloud resources to destroy. Only used when
	// operation is "Destroy".
	// +optional
	Resources []ResourceRecord `json:"resources,omitempty"`
}

// MicroShiftProvisionerStatus defines the observed state.
type MicroShiftProvisionerStatus struct {
	// Phase is the current operation phase.
	// +optional
	Phase ProvisionerPhase `json:"phase,omitempty"`

	// Conditions represent the latest available observations.
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`

	// ClusterInfo holds post-creation cluster details.
	// +optional
	ClusterInfo *ClusterInfo `json:"clusterInfo,omitempty"`

	// Resources lists the cloud resources created (for Create) or destroyed
	// (for Destroy).
	// +optional
	Resources []ResourceRecord `json:"resources,omitempty"`

	// ObservedGeneration is the last generation that was reconciled.
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:object:generate=true
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Operation",type="string",JSONPath=".spec.operation",description="Operation"
// +kubebuilder:printcolumn:name="Phase",type="string",JSONPath=".status.phase",description="Current phase"

// MicroShiftProvisioner is the Schema for managing cluster provisioning operations.
type MicroShiftProvisioner struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   MicroShiftProvisionerSpec   `json:"spec,omitempty"`
	Status MicroShiftProvisionerStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:object:generate=true

// MicroShiftProvisionerList contains a list of MicroShiftProvisioner.
type MicroShiftProvisionerList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []MicroShiftProvisioner `json:"items"`
}

func init() {
	SchemeBuilder.Register(&MicroShiftProvisioner{}, &MicroShiftProvisionerList{})
}
