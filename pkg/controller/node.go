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
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/util/workqueue"
	nodeutil "k8s.io/component-helpers/node/util"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
)

type NodeReconciler struct {
	Client client.Client
}

func (r *NodeReconciler) SetupController(ctx context.Context, mgr ctrl.Manager) error {
	mgr.GetCache().IndexField(ctx, &corev1.Pod{}, "spec.nodeName", func(obj client.Object) []string {
		if pod, ok := obj.(*corev1.Pod); ok {
			return []string{pod.Spec.NodeName}
		}
		return []string{}
	})
	return ctrl.NewControllerManagedBy(mgr).
		For(&paiv1beta1.Node{}).
		Watches(&corev1.Node{}, &handler.EnqueueRequestForObject{}).
		Watches(&corev1.Pod{}, r.TriggerByPodChange()).
		Complete(r)
}

func (r *NodeReconciler) TriggerByPodChange() handler.EventHandler {
	return &handler.Funcs{
		UpdateFunc: func(ctx context.Context, ue event.UpdateEvent, rli workqueue.TypedRateLimitingInterface[reconcile.Request]) {
			pod, ok := ue.ObjectOld.(*corev1.Pod)
			newPod, okn := ue.ObjectNew.(*corev1.Pod)
			if !ok || !okn {
				return
			}
			// only trigger when pod phase change
			if newPod.Spec.NodeName == "" || newPod.Status.Phase == pod.Status.Phase {
				return
			}
			rli.Add(ctrl.Request{NamespacedName: client.ObjectKey{Name: newPod.Spec.NodeName}})
		},
		DeleteFunc: func(ctx context.Context, de event.DeleteEvent, rli workqueue.TypedRateLimitingInterface[reconcile.Request]) {
			pod, ok := de.Object.(*corev1.Pod)
			if !ok {
				return
			}
			if pod.Spec.NodeName == "" {
				return
			}
			rli.Add(ctrl.Request{NamespacedName: client.ObjectKey{Name: pod.Spec.NodeName}})
		},
	}
}

func (r *NodeReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	node := &paiv1beta1.Node{
		ObjectMeta: metav1.ObjectMeta{
			Name:      req.Name,
			Namespace: req.Namespace,
		},
	}
	// nolint nestif
	if err := r.Client.Get(ctx, req.NamespacedName, node); err != nil {
		if apierrors.IsNotFound(err) {
			// check corev1.Node exists
			corenode := &corev1.Node{}
			if err := r.Client.Get(ctx, req.NamespacedName, corenode); err != nil {
				if apierrors.IsNotFound(err) {
					// corev1.Node is deleted
					return ctrl.Result{}, nil
				}
				return ctrl.Result{}, err
			}
			return ctrl.Result{}, client.IgnoreAlreadyExists(r.Client.Create(ctx, node))
		}
	}
	if node.DeletionTimestamp != nil {
		return ctrl.Result{}, r.Remove(ctx, node)
	}
	corenode := &corev1.Node{}
	if err := r.Client.Get(ctx, client.ObjectKey{Name: node.Name}, corenode); err != nil {
		if apierrors.IsNotFound(err) {
			// node is deleted
			return ctrl.Result{}, client.IgnoreNotFound(r.Client.Delete(ctx, node))
		}
		return ctrl.Result{}, err
	}
	if err := r.calcUsage(ctx, node, corenode); err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{}, r.Client.Status().Update(ctx, node)
}

func (r *NodeReconciler) calcUsage(ctx context.Context, node *paiv1beta1.Node, corenode *corev1.Node) error {
	noderesource := paiv1beta1.NodeResource{
		Capacity: corenode.Status.Capacity.DeepCopy(),
		Limits:   corev1.ResourceList{},
		Requests: corev1.ResourceList{},
		Metrics:  corev1.ResourceList{},
	}
	pods := &corev1.PodList{}
	if err := r.Client.List(ctx, pods, client.MatchingFields{"spec.nodeName": corenode.Name}); err != nil {
		return err
	}
	for _, pod := range pods.Items {
		if pod.Spec.NodeName != corenode.Name {
			continue
		}
		requests, limits := PodUsage(&pod)
		AddResourceList(noderesource.Requests, requests)
		AddResourceList(noderesource.Limits, limits)
		AddResourceList(noderesource.Metrics, corev1.ResourceList{"pods": resource.MustParse("1")})
	}
	node.Status.Resource = noderesource
	node.Status.Labels, node.Status.Annotations = corenode.Labels, corenode.Annotations
	node.Status.Phase = corenode.Status.Phase
	node.Status.Ready = func() corev1.ConditionStatus {
		readyIdx, nodeReady := nodeutil.GetNodeCondition(&corenode.Status, corev1.NodeReady)
		if readyIdx == -1 || nodeReady == nil || nodeReady.Status == corev1.ConditionFalse {
			return corev1.ConditionFalse
		}
		return nodeReady.Status
	}()
	return nil
}

func (r *NodeReconciler) Remove(ctx context.Context, node *paiv1beta1.Node) error {
	return nil
}

func MaxResourceList(total corev1.ResourceList, add corev1.ResourceList) {
	ResourceListCollect(total, add, func(_ corev1.ResourceName, into *resource.Quantity, val resource.Quantity) {
		if into.Cmp(val) < 0 {
			*into = val
		}
	})
}

func AddResourceList(total corev1.ResourceList, add corev1.ResourceList) {
	ResourceListCollect(total, add, func(_ corev1.ResourceName, into *resource.Quantity, val resource.Quantity) {
		into.Add(val)
	})
}

func SubResourceList(total corev1.ResourceList, sub corev1.ResourceList) {
	ResourceListCollect(total, sub, func(_ corev1.ResourceName, into *resource.Quantity, val resource.Quantity) {
		into.Sub(val)
	})
}

type ResourceListCollectFunc func(corev1.ResourceName, *resource.Quantity, resource.Quantity)

func ResourceListCollect(into, vals corev1.ResourceList, collect ResourceListCollectFunc) corev1.ResourceList {
	for resourceName, quantity := range vals {
		lastQuantity := into[resourceName].DeepCopy()
		collect(resourceName, &lastQuantity, quantity)
		into[resourceName] = lastQuantity
	}
	return into
}

func PodUsage(pod *corev1.Pod) (corev1.ResourceList, corev1.ResourceList) {
	if !QuotaV1Pod(pod) {
		return corev1.ResourceList{}, corev1.ResourceList{}
	}
	requests := corev1.ResourceList{}
	limits := corev1.ResourceList{}
	for i := range pod.Spec.Containers {
		AddResourceList(requests, pod.Spec.Containers[i].Resources.Requests)
		AddResourceList(limits, pod.Spec.Containers[i].Resources.Limits)
	}
	for i := range pod.Spec.InitContainers {
		MaxResourceList(requests, pod.Spec.InitContainers[i].Resources.Requests)
		MaxResourceList(limits, pod.Spec.InitContainers[i].Resources.Limits)
	}
	return requests, limits
}

func QuotaV1Pod(pod *corev1.Pod) bool {
	// if pod is terminal, ignore it for quota
	if corev1.PodFailed == pod.Status.Phase || corev1.PodSucceeded == pod.Status.Phase {
		return false
	}
	// if pods are stuck terminating (for example, a node is lost), we do not want
	// to charge the user for that pod in quota because it could prevent them from
	// scaling up new pods to service their application.
	if pod.DeletionTimestamp != nil && pod.DeletionGracePeriodSeconds != nil {
		now := time.Now()
		deletionTime := pod.DeletionTimestamp.Time
		gracePeriod := time.Duration(*pod.DeletionGracePeriodSeconds) * time.Second
		if now.After(deletionTime.Add(gracePeriod)) {
			return false
		}
	}
	return true
}
