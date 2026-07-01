package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// DeprovisionerPhase describes the lifecycle phase of a deprovisioner.
type DeprovisionerPhase string

const (
	// DeprovisionerPhasePending means work has not yet started.
	DeprovisionerPhasePending DeprovisionerPhase = "Pending"
	// DeprovisionerPhaseRunning means resources are being destroyed.
	DeprovisionerPhaseRunning DeprovisionerPhase = "Running"
	// DeprovisionerPhaseSucceeded means destruction completed successfully.
	DeprovisionerPhaseSucceeded DeprovisionerPhase = "Succeeded"
	// DeprovisionerPhaseFailed means destruction failed.
	DeprovisionerPhaseFailed DeprovisionerPhase = "Failed"
)

// MicroShiftDeprovisionerSpec defines the desired state of a deprovisioner.
type MicroShiftDeprovisionerSpec struct {
	// ClusterName is the name of the cluster to destroy.
	ClusterName string `json:"clusterName"`

	// CloudProvider is "aws" or "gcp".
	CloudProvider string `json:"cloudProvider"`

	// InstallConfig is the install-config YAML (used for region/project settings).
	// +optional
	InstallConfig string `json:"installConfig,omitempty"`

	// Resources lists the cloud resources to destroy.
	// +optional
	Resources []ResourceRecord `json:"resources,omitempty"`

	// CredentialsRef holds references to cloud-provider credential secrets.
	// +optional
	CredentialsRef *CredentialsRef `json:"credentialsRef,omitempty"`
}

// MicroShiftDeprovisionerStatus defines the observed state.
type MicroShiftDeprovisionerStatus struct {
	// Phase is the current operation phase.
	// +optional
	Phase DeprovisionerPhase `json:"phase,omitempty"`

	// Conditions represent the latest available observations.
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the last generation that was reconciled.
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:object:generate=true
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Phase",type="string",JSONPath=".status.phase",description="Current phase"

// MicroShiftDeprovisioner is the Schema for destroying cluster resources.
type MicroShiftDeprovisioner struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   MicroShiftDeprovisionerSpec   `json:"spec,omitempty"`
	Status MicroShiftDeprovisionerStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:object:generate=true

// MicroShiftDeprovisionerList contains a list of MicroShiftDeprovisioner.
type MicroShiftDeprovisionerList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []MicroShiftDeprovisioner `json:"items"`
}

func init() {
	SchemeBuilder.Register(&MicroShiftDeprovisioner{}, &MicroShiftDeprovisionerList{})
}
