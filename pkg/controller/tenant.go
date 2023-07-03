package controller

import (
	"context"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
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

func (r *TenantReconciler) SetupController(_ context.Context, mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&paiv1beta1.Tenant{}).
		Complete(
			NewBetterReconciler[*paiv1beta1.Tenant](r, mgr,
				WithFinalizer(TenantFinalizer),
			),
		)
}

func (r *TenantReconciler) Sync(ctx context.Context, tenant *paiv1beta1.Tenant) error {
	if err := r.provider.SyncTenant(ctx, tenant); err != nil {
		return err
	}
	if err := r.applyTenantQueue(ctx, tenant); err != nil {
		return err
	}
	return nil
}

func (r *TenantReconciler) applyTenantQueue(ctx context.Context, tenant *paiv1beta1.Tenant) error {
	queue := &paiv1beta1.Queue{
		ObjectMeta: metav1.ObjectMeta{
			Name:      tenant.Name,
			Namespace: tenant.Namespace,
		},
	}
	if err := r.Client.Get(ctx, client.ObjectKey{Name: queue.Name, Namespace: queue.Namespace}, queue); err != nil {
		if !apierrors.IsNotFound(err) {
			return err
		}
		// create queue
		queue.Spec = paiv1beta1.QueueSpec{
			Weight:        1,
			ReclaimPolicy: paiv1beta1.ReclaimPolicyDeny,
		}
		if err := ctrl.SetControllerReference(tenant, queue, r.Client.Scheme()); err != nil {
			return err
		}
		return r.Client.Create(ctx, queue)
	}
	return nil
}

func (r *TenantReconciler) Remove(ctx context.Context, tenant *paiv1beta1.Tenant) error {
	return r.provider.RemoveTenant(ctx, tenant)
}
