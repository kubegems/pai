package controller

import (
	"context"

	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	QueueFinalizer = "queue.finalizers.pai.kubegems.io"
)

type QueueReconciler struct {
	Client client.Client
}

func (r *QueueReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&paiv1beta1.Queue{}).
		Complete(
			NewBetterReconciler[*paiv1beta1.Queue](r, QueueFinalizer, mgr),
		)
}

func (r *QueueReconciler) Sync(ctx context.Context, obj *paiv1beta1.Queue) error {
	return nil
}

func (r *QueueReconciler) Remove(ctx context.Context, obj *paiv1beta1.Queue) error {
	return nil
}
