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

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/pointer"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
	"sigs.k8s.io/controller-runtime/pkg/source"
	schedulingv1beta1 "volcano.sh/apis/pkg/apis/scheduling/v1beta1"
)

type QueueReconciler struct {
	PaiNamespace string
	Client       client.Client
}

const (
	QueueFinalizer = "queue.finalizers.pai.kubegems.io"
)

const GPUResourceName = corev1.ResourceName("nvidia.com/gpu")

func (r *QueueReconciler) SetupController(_ context.Context, mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&paiv1beta1.Queue{}).
		Watches(&source.Kind{Type: &schedulingv1beta1.Queue{}}, handler.EnqueueRequestsFromMapFunc(r.mapQueueTofunc)).
		Complete(
			NewBetterReconciler[*paiv1beta1.Queue](r, mgr, WithFinalizer(QueueFinalizer)),
		)
}

func (r *QueueReconciler) mapQueueTofunc(obj client.Object) []reconcile.Request {
	queue, ok := obj.(*schedulingv1beta1.Queue)
	if !ok {
		return nil
	}
	return []reconcile.Request{{NamespacedName: client.ObjectKey{Name: queue.Name, Namespace: r.PaiNamespace}}}
}

func (r *QueueReconciler) Sync(ctx context.Context, obj *paiv1beta1.Queue) error {
	volcanoQueue := &schedulingv1beta1.Queue{ObjectMeta: metav1.ObjectMeta{Name: obj.Name}}
	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, volcanoQueue, func() error {
		// 按照 GPU 设置权重
		limitGPU := obj.Spec.Limit.Name(GPUResourceName, resource.BinarySI).Value()
		if limitGPU > 0 {
			volcanoQueue.Spec.Weight = int32(limitGPU)
		}
		if limitGPU == 0 {
			volcanoQueue.Spec.Weight = 1
		}
		volcanoQueue.Spec.Reclaimable = pointer.Bool(obj.Spec.ReclaimPolicy == paiv1beta1.ReclaimPolicyAllow)
		volcanoQueue.Spec.Capability = obj.Spec.Limit
		return nil
	})
	obj.Status.Allocated = volcanoQueue.Status.Allocated
	return err
}

func (r *QueueReconciler) Remove(ctx context.Context, obj *paiv1beta1.Queue) error {
	volcanoQueue := &schedulingv1beta1.Queue{ObjectMeta: metav1.ObjectMeta{Name: obj.Name}}
	return client.IgnoreNotFound(r.Client.Delete(ctx, volcanoQueue))
}
