// Copyright (C) 2023 The Kubegems Authors
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published
// by the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

package controller

import (
	"context"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/util/workqueue"
	"kubegems.io/pai/pkg/apis/pai"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
	"sigs.k8s.io/controller-runtime/pkg/source"
)

const (
	StorageSetFinalizer = "storageset.finalizers.pai.kubegems.io"
)

type StorageSetReconciler struct {
	provider     StorageProvider
	images       *ImagesOptions
	paiNamespace string
	Client       client.Client
}

func (r *StorageSetReconciler) SetupController(_ context.Context, mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		//For(&paiv1beta1.StorageSet{}).
		Watches(&source.Kind{Type: &paiv1beta1.StorageSet{}}, &handler.EnqueueRequestForObject{}).
		Watches(&source.Kind{Type: &paiv1beta1.Tenant{}}, UpdateStorageSetOnTenantUpdate(mgr.GetClient())).
		Watches(
			&source.Kind{Type: &corev1.Pod{}},
			&handler.EnqueueRequestForOwner{OwnerType: &paiv1beta1.StorageSet{}, IsController: true},
			builder.WithPredicates(r.UpdateByJobPodStatucChanges()),
		).
		Complete(
			NewBetterReconciler[*paiv1beta1.StorageSet](r, mgr,
				WithFinalizer(StorageSetFinalizer),
				// forground delete, so that we can remove pvc before storage set
				WithInjectFinalizers(metav1.FinalizerDeleteDependents),
				WithReversionCheckPolicy(ReversionCheckPolicyNotLess),
			),
		)
}

func UpdateStorageSetOnTenantUpdate(cli client.Client) handler.EventHandler {
	ctx := context.Background()
	return handler.Funcs{
		UpdateFunc: func(e event.UpdateEvent, q workqueue.RateLimitingInterface) {
			tenant, ok := e.ObjectNew.(*paiv1beta1.Tenant)
			if !ok {
				return
			}
			sslist := &paiv1beta1.StorageSetList{}
			if err := cli.List(ctx, sslist, client.InNamespace(tenant.Namespace), client.MatchingLabels{
				pai.LabelTenant: tenant.Name,
			}); err != nil {
				return
			}
			for _, ss := range sslist.Items {
				q.Add(reconcile.Request{NamespacedName: client.ObjectKeyFromObject(&ss)})
			}
		},
	}
}

func (r *StorageSetReconciler) Sync(ctx context.Context, storageSet *paiv1beta1.StorageSet) error {
	storageSet.Status.State.Kind = storageSet.Spec.Kind
	switch storageSet.Spec.Kind {
	case paiv1beta1.StorageProviderKindPersistentVolumeClaim:
		if err := r.applyStorageSetPvc(ctx, storageSet); err != nil {
			return err
		}
		if err := r.applyPvcDownloaders(ctx, storageSet); err != nil {
			return err
		}
		if err := r.applyS3Info(ctx, storageSet); err != nil {
			return err
		}
	case paiv1beta1.StorageProviderKindGit:
	default:
		return fmt.Errorf("unknown storage provider kind %s", storageSet.Spec.Kind)
	}
	return nil
}

func (r *StorageSetReconciler) Remove(ctx context.Context, storageSet *paiv1beta1.StorageSet) error {
	if err := r.removeStorageSetPvc(ctx, storageSet); err != nil {
		return err
	}
	return nil
}

func (r *StorageSetReconciler) applyStorageSetPvc(ctx context.Context, storageSet *paiv1beta1.StorageSet) error {
	return r.provider.SyncStorageSet(ctx, storageSet)
}

func (r *StorageSetReconciler) removeStorageSetPvc(ctx context.Context, storageSet *paiv1beta1.StorageSet) error {
	return r.provider.RemoveStorageSet(ctx, storageSet)
}

func (r *StorageSetReconciler) applyPvcDownloaders(ctx context.Context, storageSet *paiv1beta1.StorageSet) error {
	return r.SyncDownloaders(ctx, storageSet)
}
func (r *StorageSetReconciler) applyS3Info(ctx context.Context, storageSet *paiv1beta1.StorageSet) error {
	return r.provider.SyncS3Info(ctx, storageSet)
}
