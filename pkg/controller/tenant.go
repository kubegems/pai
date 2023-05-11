package controller

import (
	"context"

	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	TenantFinalizer = "tenant.finalizers.pai.kubegems.io"
)

type TenantReconciler struct {
	provider StorageProvider
	Client   client.Client
}

func (r *TenantReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&paiv1beta1.Tenant{}).
		Complete(
			NewBetterReconciler[*paiv1beta1.Tenant](r, StorageSetFinalizer, mgr),
		)
}

func (r *TenantReconciler) Sync(ctx context.Context, tenant *paiv1beta1.Tenant) error {
	if tenant.Generation == tenant.Status.ObservedGeneration {
		return nil
	}
	if err := r.provider.SyncTenant(ctx, tenant); err != nil {
		return err
	}
	tenant.Status.ObservedGeneration = tenant.Generation
	return nil
}

func (r *TenantReconciler) Remove(ctx context.Context, tenant *paiv1beta1.Tenant) error {
	return r.provider.RemoveTenant(ctx, tenant)
}
