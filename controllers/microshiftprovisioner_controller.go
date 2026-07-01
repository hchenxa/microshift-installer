package controllers

import (
	"context"
	"fmt"
	"sync"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	k8stypes "k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"gopkg.in/yaml.v3"

	v1alpha1 "github.com/hchenxa/microshift-installer/api/v1alpha1"
	"github.com/hchenxa/microshift-installer/pkg/platform"
	"github.com/hchenxa/microshift-installer/pkg/state"
	coretypes "github.com/hchenxa/microshift-installer/pkg/types"
)

// MicroShiftProvisionerReconciler reconciles MicroShiftProvisioner resources.
type MicroShiftProvisionerReconciler struct {
	client.Client
	Scheme *runtime.Scheme

	// running tracks in-flight operations so we know if a Running-phase CR
	// has a goroutine working on it or if it was left dangling after a restart.
	mu      sync.Mutex
	running map[k8stypes.NamespacedName]context.CancelFunc
}

// +kubebuilder:rbac:groups=cluster-install.io,resources=microshiftprovisioners,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=cluster-install.io,resources=microshiftprovisioners/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=core,resources=events,verbs=create;patch

func (r *MicroShiftProvisionerReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)
	logger.V(1).Info("Reconciling MicroShiftProvisioner", "name", req.NamespacedName)

	var prov v1alpha1.MicroShiftProvisioner
	if err := r.Get(ctx, req.NamespacedName, &prov); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	switch prov.Status.Phase {
	case "", v1alpha1.ProvisionerPhasePending:
		return r.startOperation(ctx, &prov)

	case v1alpha1.ProvisionerPhaseRunning:
		return r.checkOperation(ctx, &prov)

	case v1alpha1.ProvisionerPhaseSucceeded, v1alpha1.ProvisionerPhaseFailed:
		return ctrl.Result{}, nil
	}

	return ctrl.Result{}, nil
}

// startOperation sets the phase to Running and launches an async goroutine.
func (r *MicroShiftProvisionerReconciler) startOperation(ctx context.Context, prov *v1alpha1.MicroShiftProvisioner) (ctrl.Result, error) {
	logger := log.FromContext(ctx)
	logger.Info("Starting provisioner operation", "provisioner", prov.Name, "operation", prov.Spec.Operation)

	prov.Status.Phase = v1alpha1.ProvisionerPhaseRunning
	prov.Status.ObservedGeneration = prov.Generation

	r.setProvisionerCondition(prov, metav1.ConditionFalse, "Running", "Operation in progress")
	if err := r.Status().Update(ctx, prov); err != nil {
		return ctrl.Result{}, err
	}

	// Launch async worker
	nn := k8stypes.NamespacedName{Name: prov.Name, Namespace: prov.Namespace}
	wCtx, cancel := context.WithCancel(context.Background())

	r.mu.Lock()
	if oldCancel, ok := r.running[nn]; ok {
		oldCancel()
	}
	if r.running == nil {
		r.running = make(map[k8stypes.NamespacedName]context.CancelFunc)
	}
	r.running[nn] = cancel
	r.mu.Unlock()

	go r.runOperation(wCtx, nn, prov.Spec.CloudProvider)

	return ctrl.Result{RequeueAfter: 10 * time.Second}, nil
}

// checkOperation verifies whether the running goroutine has completed.
func (r *MicroShiftProvisionerReconciler) checkOperation(ctx context.Context, prov *v1alpha1.MicroShiftProvisioner) (ctrl.Result, error) {
	nn := k8stypes.NamespacedName{Name: prov.Name, Namespace: prov.Namespace}

	r.mu.Lock()
	_, running := r.running[nn]
	r.mu.Unlock()

	if running {
		return ctrl.Result{RequeueAfter: 10 * time.Second}, nil
	}

	// No goroutine found — either completed or lost after restart.
	logger := log.FromContext(ctx)
	logger.Info("No running operation found, restarting", "provisioner", prov.Name)

	prov.Status.Phase = v1alpha1.ProvisionerPhasePending
	_ = r.Status().Update(ctx, prov)

	return ctrl.Result{Requeue: true}, nil
}

// runOperation executes the provisioning operation in the background.
func (r *MicroShiftProvisionerReconciler) runOperation(ctx context.Context, nn k8stypes.NamespacedName, cloudProvider string) {
	logger := log.FromContext(ctx)
	logger.Info("Operation worker started", "provisioner", nn.Name)

	defer func() {
		r.mu.Lock()
		delete(r.running, nn)
		r.mu.Unlock()
	}()

	var prov v1alpha1.MicroShiftProvisioner
	if err := r.Get(ctx, nn, &prov); err != nil {
		logger.Error(err, "Failed to get provisioner for operation")
		return
	}

	switch prov.Spec.Operation {
	case v1alpha1.OperationCreate:
		r.runCreate(ctx, &prov)
	case v1alpha1.OperationDestroy:
		r.runDestroy(ctx, &prov)
	default:
		r.setFailed(ctx, &prov, fmt.Sprintf("unknown operation: %s", prov.Spec.Operation))
	}
}

// runCreate executes the cluster creation workflow.
func (r *MicroShiftProvisionerReconciler) runCreate(ctx context.Context, prov *v1alpha1.MicroShiftProvisioner) {
	logger := log.FromContext(ctx)
	logger.Info("Running Create operation", "cluster", prov.Spec.ClusterName)

	// 1. Parse install config
	cfg := &coretypes.InstallConfig{}
	if err := yaml.Unmarshal([]byte(prov.Spec.InstallConfig), cfg); err != nil {
		r.setFailed(ctx, prov, fmt.Sprintf("parsing install config: %s", err))
		return
	}

	// Default values not in the YAML
	if cfg.Metadata.Name == "" {
		cfg.Metadata.Name = prov.Spec.ClusterName
	}

	// 2. Validate config
	if err := cfg.Validate(); err != nil {
		r.setFailed(ctx, prov, fmt.Sprintf("invalid install config: %s", err))
		return
	}

	// 3. Create platform
	plat := platform.New(cfg)
	if plat == nil {
		r.setFailed(ctx, prov, fmt.Sprintf("unsupported cloud provider: %s", cfg.CloudProvider))
		return
	}

	// 4. Run provisioning
	st := &state.State{}
	info, err := plat.Create(ctx, cfg, st)
	if err != nil {
		r.setFailed(ctx, prov, fmt.Sprintf("provisioning failed: %s", err))
		return
	}

	// 5. Convert state resources to our CRD type
	resources := convertResources(st.All())

	// 6. Update status
	prov.Status.Phase = v1alpha1.ProvisionerPhaseSucceeded
	prov.Status.ClusterInfo = &v1alpha1.ClusterInfo{
		NodePublicIP:      info.NodePublicIP,
		SSHCommand:        info.SSHCommand,
		KubeconfigCommand: info.KubeconfigCmd,
		DNSFQDN:           info.DNSFQDN,
	}
	prov.Status.Resources = resources
	r.setProvisionerCondition(prov, metav1.ConditionTrue, "Succeeded",
		"Cluster provisioning completed")

	if err := r.Status().Update(ctx, prov); err != nil {
		logger.Error(err, "Failed to update provisioner status after Create")
	}
	logger.Info("Create operation completed successfully", "cluster", prov.Spec.ClusterName)
}

// runDestroy executes the cluster teardown workflow.
func (r *MicroShiftProvisionerReconciler) runDestroy(ctx context.Context, prov *v1alpha1.MicroShiftProvisioner) {
	logger := log.FromContext(ctx)
	logger.Info("Running Destroy operation", "cluster", prov.Spec.ClusterName)

	// 1. Build state from the resources stored on the provisioner
	st := &state.State{}
	for _, res := range prov.Spec.Resources {
		st.Add(state.Resource{
			Name:     res.Name,
			Type:     res.Type,
			Provider: res.Provider,
			ID:       res.ID,
		})
	}

	// 2. Build minimal install config
	cfg := &coretypes.InstallConfig{
		CloudProvider: prov.Spec.CloudProvider,
		Metadata: coretypes.Metadata{
			Name: prov.Spec.ClusterName,
		},
		Platform: getPlatformDefaults(prov.Spec.CloudProvider),
	}

	// 3. Parse install config for cloud-specific settings if available
	if prov.Spec.InstallConfig != "" {
		var parsed coretypes.InstallConfig
		if err := yaml.Unmarshal([]byte(prov.Spec.InstallConfig), &parsed); err == nil {
			if parsed.Platform.AWS != nil && parsed.Platform.AWS.Region != "" {
				cfg.Platform.AWS = parsed.Platform.AWS
			}
			if parsed.Platform.GCP != nil && parsed.Platform.GCP.Project != "" {
				cfg.Platform.GCP = parsed.Platform.GCP
			}
			if parsed.BaseDomain != "" {
				cfg.BaseDomain = parsed.BaseDomain
			}
		}
	}

	// 4. Create platform
	plat := platform.New(cfg)
	if plat == nil {
		r.setFailed(ctx, prov, fmt.Sprintf("unsupported cloud provider: %s", cfg.CloudProvider))
		return
	}

	// 5. Run destruction
	if err := plat.Destroy(ctx, st); err != nil {
		r.setFailed(ctx, prov, fmt.Sprintf("destruction failed: %s", err))
		return
	}

	// 6. Update status
	prov.Status.Phase = v1alpha1.ProvisionerPhaseSucceeded
	r.setProvisionerCondition(prov, metav1.ConditionTrue, "Succeeded",
		"Cluster destruction completed")

	if err := r.Status().Update(ctx, prov); err != nil {
		logger.Error(err, "Failed to update provisioner status after Destroy")
	}
	logger.Info("Destroy operation completed successfully", "cluster", prov.Spec.ClusterName)
}

// ── Helpers ──────────────────────────────────────────────────────────────────

func (r *MicroShiftProvisionerReconciler) setFailed(ctx context.Context, prov *v1alpha1.MicroShiftProvisioner, msg string) {
	logger := log.FromContext(ctx)
	logger.Error(nil, "Operation failed", "provisioner", prov.Name, "error", msg)

	prov.Status.Phase = v1alpha1.ProvisionerPhaseFailed
	r.setProvisionerCondition(prov, metav1.ConditionFalse, "Failed", msg)
	_ = r.Status().Update(ctx, prov)
}

func (r *MicroShiftProvisionerReconciler) setProvisionerCondition(prov *v1alpha1.MicroShiftProvisioner, status metav1.ConditionStatus, reason, message string) {
	now := metav1.Now()
	for i, c := range prov.Status.Conditions {
		if c.Type == "Completed" {
			prov.Status.Conditions[i].Status = status
			prov.Status.Conditions[i].Reason = reason
			prov.Status.Conditions[i].Message = message
			prov.Status.Conditions[i].LastTransitionTime = now
			return
		}
	}
	prov.Status.Conditions = append(prov.Status.Conditions, metav1.Condition{
		Type:               "Completed",
		Status:             status,
		LastTransitionTime: now,
		Reason:             reason,
		Message:            message,
	})
}

func convertResources(stResources []state.Resource) []v1alpha1.ResourceRecord {
	out := make([]v1alpha1.ResourceRecord, len(stResources))
	for i, r := range stResources {
		out[i] = v1alpha1.ResourceRecord{
			Name:     r.Name,
			Type:     r.Type,
			Provider: r.Provider,
			ID:       r.ID,
		}
	}
	return out
}

func getPlatformDefaults(cloudProvider string) coretypes.Platform {
	switch cloudProvider {
	case "aws":
		return coretypes.Platform{
			AWS: &coretypes.AWSPlatform{Region: "us-east-2"},
		}
	case "gcp":
		return coretypes.Platform{
			GCP: &coretypes.GCPPlatform{
				Project: "default",
				Region:  "us-central1",
				Zone:    "us-central1-a",
			},
		}
	}
	return coretypes.Platform{}
}

func (r *MicroShiftProvisionerReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&v1alpha1.MicroShiftProvisioner{}).
		Complete(r)
}
