package controllers

import (
	"context"
	"fmt"
	"sync"
	"time"

	"gopkg.in/yaml.v3"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	k8stypes "k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	v1alpha1 "github.com/hchenxa/microshift-installer/api/v1alpha1"
	"github.com/hchenxa/microshift-installer/pkg/platform"
	"github.com/hchenxa/microshift-installer/pkg/state"
	coretypes "github.com/hchenxa/microshift-installer/pkg/types"
)

// MicroShiftDeprovisionerReconciler reconciles MicroShiftDeprovisioner resources.
type MicroShiftDeprovisionerReconciler struct {
	client.Client
	Scheme *runtime.Scheme

	mu      sync.Mutex
	running map[k8stypes.NamespacedName]context.CancelFunc
}

// +kubebuilder:rbac:groups=cluster-install.io,resources=microshiftdeprovisioners,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=cluster-install.io,resources=microshiftdeprovisioners/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=core,resources=events,verbs=create;patch

func (r *MicroShiftDeprovisionerReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)
	logger.V(1).Info("Reconciling MicroShiftDeprovisioner", "name", req.NamespacedName)

	var deprov v1alpha1.MicroShiftDeprovisioner
	if err := r.Get(ctx, req.NamespacedName, &deprov); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	switch deprov.Status.Phase {
	case "", v1alpha1.DeprovisionerPhasePending:
		return r.startDeprovision(ctx, &deprov)
	case v1alpha1.DeprovisionerPhaseRunning:
		return r.checkDeprovision(ctx, &deprov)
	case v1alpha1.DeprovisionerPhaseSucceeded, v1alpha1.DeprovisionerPhaseFailed:
		return ctrl.Result{}, nil
	}

	return ctrl.Result{}, nil
}

func (r *MicroShiftDeprovisionerReconciler) startDeprovision(ctx context.Context, deprov *v1alpha1.MicroShiftDeprovisioner) (ctrl.Result, error) {
	logger := log.FromContext(ctx)
	logger.Info("Starting deprovision", "deprovisioner", deprov.Name, "cluster", deprov.Spec.ClusterName)

	deprov.Status.Phase = v1alpha1.DeprovisionerPhaseRunning
	r.setDeprovisionerCondition(deprov, metav1.ConditionFalse, "Running", "Deprovision in progress")
	if err := r.Status().Update(ctx, deprov); err != nil {
		return ctrl.Result{}, err
	}

	nn := k8stypes.NamespacedName{Name: deprov.Name, Namespace: deprov.Namespace}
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

	go r.runDestroy(wCtx, nn)

	return ctrl.Result{RequeueAfter: 10 * time.Second}, nil
}

func (r *MicroShiftDeprovisionerReconciler) checkDeprovision(ctx context.Context, deprov *v1alpha1.MicroShiftDeprovisioner) (ctrl.Result, error) {
	nn := k8stypes.NamespacedName{Name: deprov.Name, Namespace: deprov.Namespace}

	r.mu.Lock()
	_, running := r.running[nn]
	r.mu.Unlock()

	if running {
		return ctrl.Result{RequeueAfter: 10 * time.Second}, nil
	}

	logger := log.FromContext(ctx)
	logger.Info("No running deprovision found, restarting", "deprovisioner", deprov.Name)

	deprov.Status.Phase = v1alpha1.DeprovisionerPhasePending
	_ = r.Status().Update(ctx, deprov)
	return ctrl.Result{Requeue: true}, nil
}

func (r *MicroShiftDeprovisionerReconciler) runDestroy(ctx context.Context, nn k8stypes.NamespacedName) {
	logger := log.FromContext(ctx)
	logger.Info("Deprovision worker started", "deprovisioner", nn.Name)

	defer func() {
		r.mu.Lock()
		delete(r.running, nn)
		r.mu.Unlock()
	}()

	var deprov v1alpha1.MicroShiftDeprovisioner
	if err := r.Get(ctx, nn, &deprov); err != nil {
		logger.Error(err, "Failed to get deprovisioner")
		return
	}

	// 1. Build state from resources
	st := &state.State{}
	for _, res := range deprov.Spec.Resources {
		st.Add(state.Resource{
			Name:     res.Name,
			Type:     res.Type,
			Provider: res.Provider,
			ID:       res.ID,
		})
	}

	// 2. Build minimal install config
	cfg := &coretypes.InstallConfig{
		CloudProvider: deprov.Spec.CloudProvider,
		Metadata: coretypes.Metadata{
			Name: deprov.Spec.ClusterName,
		},
		Platform: getPlatformDefaultsForDeprov(deprov.Spec.CloudProvider),
	}

	// 3. Parse install config for cloud-specific settings
	if deprov.Spec.InstallConfig != "" {
		var parsed coretypes.InstallConfig
		if err := yaml.Unmarshal([]byte(deprov.Spec.InstallConfig), &parsed); err == nil {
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
		r.setDeprovFailed(ctx, &deprov, fmt.Sprintf("unsupported cloud provider: %s", cfg.CloudProvider))
		return
	}

	// 5. Run destruction
	if err := plat.Destroy(ctx, st); err != nil {
		r.setDeprovFailed(ctx, &deprov, fmt.Sprintf("destruction failed: %s", err))
		return
	}

	// 6. Update status
	deprov.Status.Phase = v1alpha1.DeprovisionerPhaseSucceeded
	r.setDeprovisionerCondition(&deprov, metav1.ConditionTrue, "Succeeded",
		"Cluster destruction completed")
	if err := r.Status().Update(ctx, &deprov); err != nil {
		logger.Error(err, "Failed to update deprovisioner status")
	}
	logger.Info("Deprovision completed successfully", "cluster", deprov.Spec.ClusterName)
}

func (r *MicroShiftDeprovisionerReconciler) setDeprovFailed(ctx context.Context, deprov *v1alpha1.MicroShiftDeprovisioner, msg string) {
	logger := log.FromContext(ctx)
	logger.Error(nil, "Deprovision failed", "deprovisioner", deprov.Name, "error", msg)
	deprov.Status.Phase = v1alpha1.DeprovisionerPhaseFailed
	r.setDeprovisionerCondition(deprov, metav1.ConditionFalse, "Failed", msg)
	_ = r.Status().Update(ctx, deprov)
}

func (r *MicroShiftDeprovisionerReconciler) setDeprovisionerCondition(deprov *v1alpha1.MicroShiftDeprovisioner, status metav1.ConditionStatus, reason, message string) {
	now := metav1.Now()
	for i, c := range deprov.Status.Conditions {
		if c.Type == "Completed" {
			deprov.Status.Conditions[i].Status = status
			deprov.Status.Conditions[i].Reason = reason
			deprov.Status.Conditions[i].Message = message
			deprov.Status.Conditions[i].LastTransitionTime = now
			return
		}
	}
	deprov.Status.Conditions = append(deprov.Status.Conditions, metav1.Condition{
		Type: "Completed", Status: status,
		LastTransitionTime: now, Reason: reason, Message: message,
	})
}

func getPlatformDefaultsForDeprov(cloudProvider string) coretypes.Platform {
	switch cloudProvider {
	case "aws":
		return coretypes.Platform{AWS: &coretypes.AWSPlatform{Region: "us-east-2"}}
	case "gcp":
		return coretypes.Platform{GCP: &coretypes.GCPPlatform{
			Project: "default", Region: "us-central1", Zone: "us-central1-a",
		}}
	}
	return coretypes.Platform{}
}

func (r *MicroShiftDeprovisionerReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&v1alpha1.MicroShiftDeprovisioner{}).
		Complete(r)
}
