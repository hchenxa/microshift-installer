package controllers

import (
	"context"
	"fmt"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/log"

	v1alpha1 "github.com/hchenxa/microshift-installer/api/v1alpha1"
)

// MicroShiftDeploymentReconciler reconciles MicroShiftDeployment resources.
type MicroShiftDeploymentReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// +kubebuilder:rbac:groups=cluster-install.io,resources=microshiftdeployments,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=cluster-install.io,resources=microshiftdeployments/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=cluster-install.io,resources=microshiftdeployments/finalizers,verbs=update
// +kubebuilder:rbac:groups=cluster-install.io,resources=microshiftprovisioners,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=cluster-install.io,resources=microshiftprovisioners/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=cluster-install.io,resources=microshiftdeprovisioners,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=cluster-install.io,resources=microshiftdeprovisioners/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=core,resources=configmaps,verbs=get;list;watch
// +kubebuilder:rbac:groups=core,resources=secrets,verbs=get;list;watch
// +kubebuilder:rbac:groups=core,resources=events,verbs=create;patch

func (r *MicroShiftDeploymentReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)
	logger.V(1).Info("Reconciling MicroShiftDeployment", "name", req.NamespacedName)

	var deploy v1alpha1.MicroShiftDeployment
	if err := r.Get(ctx, req.NamespacedName, &deploy); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	// Handle deletion — finalizer-based teardown
	if !deploy.DeletionTimestamp.IsZero() {
		return r.reconcileDelete(ctx, &deploy)
	}

	// Ensure finalizer is present
	if !controllerutil.ContainsFinalizer(&deploy, v1alpha1.MicroShiftDeploymentFinalizer) {
		controllerutil.AddFinalizer(&deploy, v1alpha1.MicroShiftDeploymentFinalizer)
		if err := r.Update(ctx, &deploy); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{Requeue: true}, nil
	}

	// Handle normal lifecycle
	return r.reconcileNormal(ctx, &deploy)
}

// reconcileNormal handles the create/update lifecycle.
func (r *MicroShiftDeploymentReconciler) reconcileNormal(ctx context.Context, deploy *v1alpha1.MicroShiftDeployment) (ctrl.Result, error) {
	switch deploy.Status.Phase {
	case "", v1alpha1.DeploymentPhasePending:
		return r.startProvisioning(ctx, deploy)

	case v1alpha1.DeploymentPhaseProvisioning:
		return r.checkProvisionerStatus(ctx, deploy)

	case v1alpha1.DeploymentPhaseReady:
		return ctrl.Result{}, nil

	case v1alpha1.DeploymentPhaseFailed:
		// If spec generation changed, retry
		if deploy.Generation != deploy.Status.ObservedGeneration {
			deploy.Status.Phase = v1alpha1.DeploymentPhasePending
			deploy.Status.ObservedGeneration = deploy.Generation
			_ = r.Status().Update(ctx, deploy)
			return ctrl.Result{Requeue: true}, nil
		}
		return ctrl.Result{}, nil
	}

	return ctrl.Result{}, nil
}

// startProvisioning creates a MicroShiftProvisioner CR with Operation=Create.
func (r *MicroShiftDeploymentReconciler) startProvisioning(ctx context.Context, deploy *v1alpha1.MicroShiftDeployment) (ctrl.Result, error) {
	logger := log.FromContext(ctx)
	logger.Info("Starting provisioning", "deployment", deploy.Name)

	installConfigYAML, err := r.readInstallConfig(ctx, deploy)
	if err != nil {
		r.setDeploymentCondition(deploy, metav1.ConditionFalse, "ConfigReadFailed", err.Error())
		deploy.Status.Phase = v1alpha1.DeploymentPhaseFailed
		_ = r.Status().Update(ctx, deploy)
		return ctrl.Result{}, err
	}

	clusterName := deploy.Spec.ClusterName
	if clusterName == "" {
		clusterName = deploy.Name
	}

	cloudProvider := extractCloudProvider(installConfigYAML)

	prov := &v1alpha1.MicroShiftProvisioner{
		ObjectMeta: metav1.ObjectMeta{
			Name:      fmt.Sprintf("%s-provisioner", clusterName),
			Namespace: deploy.Namespace,
		},
		Spec: v1alpha1.MicroShiftProvisionerSpec{
			ClusterName:    clusterName,
			InstallConfig:  installConfigYAML,
			CloudProvider:  cloudProvider,
			CredentialsRef: cloneCredentialsRef(deploy.Spec.CredentialsRef),
		},
	}

	if err := controllerutil.SetOwnerReference(deploy, prov, r.Scheme); err != nil {
		return ctrl.Result{}, err
	}

	if err := r.Create(ctx, prov); err != nil {
		if !apierrors.IsAlreadyExists(err) {
			return ctrl.Result{}, err
		}
		// Already exists — fetch latest
		_ = r.Get(ctx, client.ObjectKeyFromObject(prov), prov)
	}

	deploy.Status.Phase = v1alpha1.DeploymentPhaseProvisioning
	deploy.Status.ProvisionerRef = &corev1.ObjectReference{
		APIVersion: v1alpha1.GroupVersion.String(),
		Kind:       "MicroShiftProvisioner",
		Name:       prov.Name,
		Namespace:  prov.Namespace,
		UID:        prov.UID,
	}
	r.setDeploymentCondition(deploy, metav1.ConditionFalse, "ProvisionerCreated",
		fmt.Sprintf("Provisioner %s created", prov.Name))
	_ = r.Status().Update(ctx, deploy)

	return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
}

// checkProvisionerStatus syncs the provisioner's status back to the deployment.
func (r *MicroShiftDeploymentReconciler) checkProvisionerStatus(ctx context.Context, deploy *v1alpha1.MicroShiftDeployment) (ctrl.Result, error) {
	if deploy.Status.ProvisionerRef == nil {
		return ctrl.Result{}, nil
	}

	var prov v1alpha1.MicroShiftProvisioner
	if err := r.Get(ctx, types.NamespacedName{
		Name:      deploy.Status.ProvisionerRef.Name,
		Namespace: deploy.Status.ProvisionerRef.Namespace,
	}, &prov); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	switch prov.Status.Phase {
	case v1alpha1.ProvisionerPhaseSucceeded:
		deploy.Status.Phase = v1alpha1.DeploymentPhaseReady
		deploy.Status.ClusterInfo = prov.Status.ClusterInfo
		deploy.Status.Resources = prov.Status.Resources
		deploy.Status.ObservedGeneration = deploy.Generation
		r.setDeploymentCondition(deploy, metav1.ConditionTrue, "ProvisioningSucceeded",
			"Cluster provisioning completed successfully")
		return ctrl.Result{}, r.Status().Update(ctx, deploy)

	case v1alpha1.ProvisionerPhaseFailed:
		msg := getConditionMessage(prov.Status.Conditions)
		deploy.Status.Phase = v1alpha1.DeploymentPhaseFailed
		r.setDeploymentCondition(deploy, metav1.ConditionFalse, "ProvisioningFailed", msg)
		_ = r.Status().Update(ctx, deploy)
		return ctrl.Result{}, nil

	default:
		return ctrl.Result{RequeueAfter: 10 * time.Second}, nil
	}
}

// reconcileDelete handles deletion with finalizer-based auto-destroy.
func (r *MicroShiftDeploymentReconciler) reconcileDelete(ctx context.Context, deploy *v1alpha1.MicroShiftDeployment) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	autoDestroy := true
	if deploy.Spec.AutoDestroy != nil {
		autoDestroy = *deploy.Spec.AutoDestroy
	}
	if !autoDestroy {
		controllerutil.RemoveFinalizer(deploy, v1alpha1.MicroShiftDeploymentFinalizer)
		return ctrl.Result{}, r.Update(ctx, deploy)
	}

	clusterName := deploy.Spec.ClusterName
	if clusterName == "" {
		clusterName = deploy.Name
	}
	deprovName := fmt.Sprintf("%s-deprovisioner", clusterName)

	// Check if a deprovisioner already exists
	var existingDeprov v1alpha1.MicroShiftDeprovisioner
	if err := r.Get(ctx, types.NamespacedName{Name: deprovName, Namespace: deploy.Namespace}, &existingDeprov); err == nil {
		switch existingDeprov.Status.Phase {
		case v1alpha1.DeprovisionerPhaseSucceeded:
			controllerutil.RemoveFinalizer(deploy, v1alpha1.MicroShiftDeploymentFinalizer)
			return ctrl.Result{}, r.Update(ctx, deploy)
		case v1alpha1.DeprovisionerPhaseFailed:
			logger.Info("Deprovision failed, removing finalizer (manual cleanup may be needed)")
			controllerutil.RemoveFinalizer(deploy, v1alpha1.MicroShiftDeploymentFinalizer)
			return ctrl.Result{}, r.Update(ctx, deploy)
		default:
			deploy.Status.Phase = v1alpha1.DeploymentPhaseDeleting
			_ = r.Status().Update(ctx, deploy)
			return ctrl.Result{RequeueAfter: 10 * time.Second}, nil
		}
	}

	// Create a deprovisioner
	logger.Info("Creating deprovisioner", "deployment", deploy.Name)

	installConfigYAML, err := r.readInstallConfig(ctx, deploy)
	if err != nil {
		installConfigYAML = ""
	}

	cloudProvider := extractCloudProvider(installConfigYAML)
	if cloudProvider == "" {
		cloudProvider = detectProviderFromResources(deploy.Status.Resources)
	}
	if cloudProvider == "" {
		logger.Info("Cannot determine cloud provider, removing finalizer")
		controllerutil.RemoveFinalizer(deploy, v1alpha1.MicroShiftDeploymentFinalizer)
		return ctrl.Result{}, r.Update(ctx, deploy)
	}

	deprov := &v1alpha1.MicroShiftDeprovisioner{
		ObjectMeta: metav1.ObjectMeta{
			Name:      deprovName,
			Namespace: deploy.Namespace,
		},
		Spec: v1alpha1.MicroShiftDeprovisionerSpec{
			ClusterName:    clusterName,
			CloudProvider:  cloudProvider,
			InstallConfig:  installConfigYAML,
			Resources:      deploy.Status.Resources,
			CredentialsRef: cloneCredentialsRef(deploy.Spec.CredentialsRef),
		},
	}

	if err := r.Create(ctx, deprov); err != nil && !apierrors.IsAlreadyExists(err) {
		return ctrl.Result{}, err
	}

	deploy.Status.Phase = v1alpha1.DeploymentPhaseDeleting
	_ = r.Status().Update(ctx, deploy)
	return ctrl.Result{RequeueAfter: 10 * time.Second}, nil
}

// ── Helpers ──────────────────────────────────────────────────────────────────

func (r *MicroShiftDeploymentReconciler) readInstallConfig(ctx context.Context, deploy *v1alpha1.MicroShiftDeployment) (string, error) {
	if deploy.Spec.InstallConfigRef == nil {
		return "", fmt.Errorf("installConfigRef is not set")
	}
	var cm corev1.ConfigMap
	if err := r.Get(ctx, types.NamespacedName{
		Name:      deploy.Spec.InstallConfigRef.Name,
		Namespace: deploy.Namespace,
	}, &cm); err != nil {
		return "", fmt.Errorf("reading ConfigMap %s: %w", deploy.Spec.InstallConfigRef.Name, err)
	}
	yamlData, ok := cm.Data["install-config.yaml"]
	if !ok || yamlData == "" {
		return "", fmt.Errorf("ConfigMap %s missing key install-config.yaml", deploy.Spec.InstallConfigRef.Name)
	}
	return yamlData, nil
}

func (r *MicroShiftDeploymentReconciler) setDeploymentCondition(deploy *v1alpha1.MicroShiftDeployment, status metav1.ConditionStatus, reason, message string) {
	now := metav1.Now()
	for i, c := range deploy.Status.Conditions {
		if c.Type == "Ready" {
			deploy.Status.Conditions[i].Status = status
			deploy.Status.Conditions[i].Reason = reason
			deploy.Status.Conditions[i].Message = message
			deploy.Status.Conditions[i].LastTransitionTime = now
			return
		}
	}
	deploy.Status.Conditions = append(deploy.Status.Conditions, metav1.Condition{
		Type:               "Ready",
		Status:             status,
		LastTransitionTime: now,
		Reason:             reason,
		Message:            message,
	})
}

func getConditionMessage(conditions []metav1.Condition) string {
	for _, c := range conditions {
		if (c.Type == "Completed" || c.Type == "Ready") && c.Status == metav1.ConditionFalse {
			return c.Message
		}
	}
	return "unknown error"
}

func extractCloudProvider(yamlData string) string {
	lines := strings.Split(yamlData, "\n")
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "cloudProvider:") {
			val := strings.TrimSpace(strings.TrimPrefix(trimmed, "cloudProvider:"))
			val = strings.Trim(val, `"'`)
			if val == "aws" || val == "gcp" {
				return val
			}
		}
	}
	return ""
}

func detectProviderFromResources(resources []v1alpha1.ResourceRecord) string {
	for _, r := range resources {
		if r.Provider == "aws" || r.Provider == "gcp" {
			return r.Provider
		}
	}
	return ""
}

func cloneCredentialsRef(ref *v1alpha1.CredentialsRef) *v1alpha1.CredentialsRef {
	if ref == nil {
		return nil
	}
	return ref.DeepCopy()
}

func (r *MicroShiftDeploymentReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&v1alpha1.MicroShiftDeployment{}).
		Owns(&v1alpha1.MicroShiftProvisioner{}).
		Complete(r)
}
