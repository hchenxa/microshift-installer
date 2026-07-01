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

// MicroShiftProvisionerReconciler reconciles MicroShiftProvisioner resources.
type MicroShiftProvisionerReconciler struct {
	client.Client
	Scheme *runtime.Scheme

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
		return r.startProvision(ctx, &prov)
	case v1alpha1.ProvisionerPhaseRunning:
		return r.checkProvision(ctx, &prov)
	case v1alpha1.ProvisionerPhaseSucceeded, v1alpha1.ProvisionerPhaseFailed:
		return ctrl.Result{}, nil
	}

	return ctrl.Result{}, nil
}

func (r *MicroShiftProvisionerReconciler) startProvision(ctx context.Context, prov *v1alpha1.MicroShiftProvisioner) (ctrl.Result, error) {
	logger := log.FromContext(ctx)
	logger.Info("Starting provision", "provisioner", prov.Name, "cluster", prov.Spec.ClusterName)

	prov.Status.Phase = v1alpha1.ProvisionerPhaseRunning
	prov.Status.ObservedGeneration = prov.Generation
	r.setProvisionerCondition(prov, metav1.ConditionFalse, "Running", "Provision in progress")
	if err := r.Status().Update(ctx, prov); err != nil {
		return ctrl.Result{}, err
	}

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

	go r.runCreate(wCtx, nn)

	return ctrl.Result{RequeueAfter: 10 * time.Second}, nil
}

func (r *MicroShiftProvisionerReconciler) checkProvision(ctx context.Context, prov *v1alpha1.MicroShiftProvisioner) (ctrl.Result, error) {
	nn := k8stypes.NamespacedName{Name: prov.Name, Namespace: prov.Namespace}

	r.mu.Lock()
	_, running := r.running[nn]
	r.mu.Unlock()

	if running {
		return ctrl.Result{RequeueAfter: 10 * time.Second}, nil
	}

	logger := log.FromContext(ctx)
	logger.Info("No running provision found, restarting", "provisioner", prov.Name)
	prov.Status.Phase = v1alpha1.ProvisionerPhasePending
	_ = r.Status().Update(ctx, prov)
	return ctrl.Result{Requeue: true}, nil
}

func (r *MicroShiftProvisionerReconciler) runCreate(ctx context.Context, nn k8stypes.NamespacedName) {
	logger := log.FromContext(ctx)
	logger.Info("Provision worker started", "provisioner", nn.Name)

	defer func() {
		r.mu.Lock()
		delete(r.running, nn)
		r.mu.Unlock()
	}()

	var prov v1alpha1.MicroShiftProvisioner
	if err := r.Get(ctx, nn, &prov); err != nil {
		logger.Error(err, "Failed to get provisioner")
		return
	}

	// 1. Parse install config
	cfg := &coretypes.InstallConfig{}
	if err := yaml.Unmarshal([]byte(prov.Spec.InstallConfig), cfg); err != nil {
		r.setProvisionFailed(ctx, &prov, fmt.Sprintf("parsing install config: %s", err))
		return
	}
	if cfg.Metadata.Name == "" {
		cfg.Metadata.Name = prov.Spec.ClusterName
	}
	if err := cfg.Validate(); err != nil {
		r.setProvisionFailed(ctx, &prov, fmt.Sprintf("invalid install config: %s", err))
		return
	}

	// 2. Create platform and run provisioning
	plat := platform.New(cfg)
	if plat == nil {
		r.setProvisionFailed(ctx, &prov, fmt.Sprintf("unsupported cloud provider: %s", cfg.CloudProvider))
		return
	}

	st := &state.State{}
	info, err := plat.Create(ctx, cfg, st)
	if err != nil {
		r.setProvisionFailed(ctx, &prov, fmt.Sprintf("provisioning failed: %s", err))
		return
	}

	// 3. Update status
	prov.Status.Phase = v1alpha1.ProvisionerPhaseSucceeded
	prov.Status.ClusterInfo = &v1alpha1.ClusterInfo{
		NodePublicIP:      info.NodePublicIP,
		SSHCommand:        info.SSHCommand,
		KubeconfigCommand: info.KubeconfigCmd,
		DNSFQDN:           info.DNSFQDN,
	}
	prov.Status.Resources = convertResources(st.All())
	r.setProvisionerCondition(&prov, metav1.ConditionTrue, "Succeeded",
		"Cluster provisioning completed")
	if err := r.Status().Update(ctx, &prov); err != nil {
		logger.Error(err, "Failed to update provisioner status")
	}
	logger.Info("Provision completed successfully", "cluster", prov.Spec.ClusterName)
}

func (r *MicroShiftProvisionerReconciler) setProvisionFailed(ctx context.Context, prov *v1alpha1.MicroShiftProvisioner, msg string) {
	logger := log.FromContext(ctx)
	logger.Error(nil, "Provision failed", "provisioner", prov.Name, "error", msg)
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
		Type: "Completed", Status: status,
		LastTransitionTime: now, Reason: reason, Message: message,
	})
}

func convertResources(stResources []state.Resource) []v1alpha1.ResourceRecord {
	out := make([]v1alpha1.ResourceRecord, len(stResources))
	for i, r := range stResources {
		out[i] = v1alpha1.ResourceRecord{
			Name: r.Name, Type: r.Type, Provider: r.Provider, ID: r.ID,
		}
	}
	return out
}

func (r *MicroShiftProvisionerReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&v1alpha1.MicroShiftProvisioner{}).
		Complete(r)
}
