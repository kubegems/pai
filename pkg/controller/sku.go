package controller

import (
	"context"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/client-go/util/workqueue"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/source"
)

const NvdiaGPUResourceName = corev1.ResourceName("nvidia.com/gpu")

const (
	LabelNvdiaGPUProductName  = "nvidia.com/gpu.product"
	StockKeepingUnitFinalizer = "sku.finalizers.pai.kubegems.io"
)

type SkuReconciler struct {
	Client client.Client
}

func (r *SkuReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&paiv1beta1.StockKeepingUnit{}).
		Watches(&source.Kind{Type: &corev1.Node{}}, r.TriggerByNodeAllocableChange()).
		Complete(
			NewBetterReconciler[*paiv1beta1.StockKeepingUnit](r, StockKeepingUnitFinalizer, mgr),
		)
}

func (r *SkuReconciler) TriggerByNodeAllocableChange() handler.EventHandler {
	return &handler.Funcs{
		UpdateFunc: func(ue event.UpdateEvent, rli workqueue.RateLimitingInterface) {
			node, ok := ue.ObjectOld.(*corev1.Node)
			newnode, okn := ue.ObjectNew.(*corev1.Node)
			if !ok || !okn {
				return
			}
			// only trigger when node gpu allocable changed
			oldcap := node.Status.Allocatable.Name(NvdiaGPUResourceName, resource.DecimalSI)
			newcap := newnode.Status.Allocatable.Name(NvdiaGPUResourceName, resource.DecimalSI)
			if oldcap.Cmp(*newcap) == 0 {
				return
			}
			skus := &paiv1beta1.StockKeepingUnitList{}
			if err := r.Client.List(context.Background(), skus); err != nil {
				return
			}
			for _, sku := range skus.Items {
				for _, resource := range sku.Spec.Resources {
					if !labels.Set(resource.Labels).AsSelector().Matches(labels.Set(newnode.Labels)) {
						continue
					}
					rli.Add(ctrl.Request{
						NamespacedName: client.ObjectKeyFromObject(&sku),
					})
				}
			}
		},
	}
}

func (r *SkuReconciler) Sync(ctx context.Context, obj *paiv1beta1.StockKeepingUnit) error {
	// check sold out
	if err := r.checkSoldOut(ctx, obj); err != nil {
		return err
	}
	return nil
}

func (r *SkuReconciler) checkSoldOut(ctx context.Context, obj *paiv1beta1.StockKeepingUnit) error {
	nodelist := &corev1.NodeList{}
	if err := r.Client.List(ctx, nodelist); err != nil {
		return err
	}
	hasAllocable := false
	for _, node := range nodelist.Items {
		nodefitall := true
		for _, item := range obj.Spec.Resources {
			if !labels.Set(item.Labels).AsSelector().Matches(labels.Set(node.Labels)) {
				nodefitall = false
				break
			}
			allocable := node.Status.Allocatable.Name(item.Name, resource.DecimalSI)
			if allocable.Cmp(item.Quantity) < 0 {
				nodefitall = false
				break
			}
		}
		if nodefitall {
			hasAllocable = true
			break
		}
	}
	obj.Status.SoldOut = !hasAllocable
	return nil
}

func (r *SkuReconciler) Remove(ctx context.Context, obj *paiv1beta1.StockKeepingUnit) error {
	return nil
}
