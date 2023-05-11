package controller

import (
	"context"

	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	StorageSetFinalizer = "storageset.finalizers.pai.kubegems.io"
)

type StorageSetReconciler struct {
	provider     StorageProvider
	paiNamespace string
	Client       client.Client
}

func (r *StorageSetReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&paiv1beta1.StorageSet{}).
		Complete(
			NewBetterReconciler[*paiv1beta1.StorageSet](r, StorageSetFinalizer, mgr),
		)
}

func (r *StorageSetReconciler) Sync(ctx context.Context, storageSet *paiv1beta1.StorageSet) error {
	if storageSet.Generation == storageSet.Status.ObservedGeneration {
		return nil
	}
	if !storageSet.Spec.IsVirtual {
		if err := r.applyStorageSetPvc(ctx, storageSet); err != nil {
			return err
		}
	}
	storageSet.Status.ObservedGeneration = storageSet.Generation
	return nil
}

func (r *StorageSetReconciler) Remove(ctx context.Context, storageSet *paiv1beta1.StorageSet) error {
	if !storageSet.Spec.IsVirtual {
		if err := r.removeStorageSetPvc(ctx, storageSet); err != nil {
			return err
		}
	}
	return nil
}

func (r *StorageSetReconciler) applyStorageSetPvc(ctx context.Context, storageSet *paiv1beta1.StorageSet) error {
	return r.provider.SyncStorageSet(ctx, storageSet)
}

func (r *StorageSetReconciler) removeStorageSetPvc(ctx context.Context, storageSet *paiv1beta1.StorageSet) error {
	return r.provider.RemoveStorageSet(ctx, storageSet)
}
