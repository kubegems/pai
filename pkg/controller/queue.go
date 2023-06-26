package controller

import (
	"context"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/pointer"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	schedulingv1beta1 "volcano.sh/apis/pkg/apis/scheduling/v1beta1"
)

type QueueReconciler struct {
	Client client.Client
}

func (r *QueueReconciler) SetupController(_ context.Context, mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&paiv1beta1.Queue{}).
		Owns(&schedulingv1beta1.Queue{}).
		Complete(
			NewBetterReconciler[*paiv1beta1.Queue](r, mgr),
		)
}

func (r *QueueReconciler) Sync(ctx context.Context, obj *paiv1beta1.Queue) error {
	volcanoQueue := &schedulingv1beta1.Queue{ObjectMeta: metav1.ObjectMeta{Name: obj.Name}}

	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, volcanoQueue, func() error {
		// set owner reference
		if err := controllerutil.SetControllerReference(obj, volcanoQueue, r.Client.Scheme()); err != nil {
			return err
		}

		if obj.Spec.Weight <= 0 {
			obj.Spec.Weight = 1 // default weight
		}
		volcanoQueue.Spec.Weight = obj.Spec.Weight
		volcanoQueue.Spec.Reclaimable = func() *bool {
			if obj.Spec.ReclaimPolicy == nil {
				return nil
			}
			return pointer.Bool(*obj.Spec.ReclaimPolicy == paiv1beta1.ReclaimPolicyAllowEviction)
		}()
		volcanoQueue.Spec.Capability = obj.Spec.Capability
		return nil
	})

	obj.Status.Allocated = volcanoQueue.Status.Allocated
	return err
}

func (r *QueueReconciler) Remove(ctx context.Context, obj *paiv1beta1.Queue) error {
	return nil
}
