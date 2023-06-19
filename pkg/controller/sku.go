package controller

import (
	"context"

	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/labels"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
	"sigs.k8s.io/controller-runtime/pkg/source"
)

type SkuReconciler struct {
	Client client.Client
}

func (r *SkuReconciler) SetupController(_ context.Context, mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&paiv1beta1.StockKeepingUnit{}).
		Watches(&source.Kind{Type: &paiv1beta1.Node{}}, r.TriggerByNodeMatchedChange()).
		Complete(
			NewBetterReconciler[*paiv1beta1.StockKeepingUnit](r, mgr),
		)
}

func (r *SkuReconciler) TriggerByNodeMatchedChange() handler.EventHandler {
	return handler.EnqueueRequestsFromMapFunc(func(o client.Object) []reconcile.Request {
		node, ok := o.(*paiv1beta1.Node)
		if !ok {
			return nil
		}
		skuList := &paiv1beta1.StockKeepingUnitList{}
		if err := r.Client.List(context.Background(), skuList); err != nil {
			return nil
		}
		var ret []reconcile.Request
		for _, sku := range skuList.Items {
			if SKUMatchNodeLabels(sku, node) {
				ret = append(ret, reconcile.Request{NamespacedName: client.ObjectKeyFromObject(&sku)})
			}
		}
		return ret
	})
}

func (r *SkuReconciler) Sync(ctx context.Context, obj *paiv1beta1.StockKeepingUnit) error {
	// check sold out
	if err := r.checkSoldOut(ctx, obj); err != nil {
		return err
	}
	return nil
}

func SKUMatchNodeLabels(sku paiv1beta1.StockKeepingUnit, node *paiv1beta1.Node) bool {
	for _, item := range sku.Spec.Resources {
		if !labels.Set(item.Labels).AsSelector().Matches(labels.Set(node.Status.Labels)) {
			return false
		}
	}
	return true
}

func SKUMatch(sku *paiv1beta1.StockKeepingUnit, node paiv1beta1.Node) bool {
	for _, item := range sku.Spec.Resources {
		if !labels.Set(item.Labels).AsSelector().Matches(labels.Set(node.Status.Labels)) {
			return false
		}
		capacity, requests := node.Status.Resource.Capacity, node.Status.Resource.Requests
		free := capacity.Name(item.Name, resource.DecimalSI)
		free.Sub(*requests.Name(item.Name, resource.DecimalSI))
		if free.Cmp(item.Quantity) < 0 {
			return false
		}
	}
	return true
}

func (r *SkuReconciler) checkSoldOut(ctx context.Context, obj *paiv1beta1.StockKeepingUnit) error {
	nodelist := &paiv1beta1.NodeList{}
	if err := r.Client.List(ctx, nodelist); err != nil {
		return err
	}
	for _, node := range nodelist.Items {
		if SKUMatch(obj, node) {
			obj.Status.SoldOut = false
			return nil
		}
	}
	obj.Status.SoldOut = true
	return nil
}

func (r *SkuReconciler) Remove(ctx context.Context, obj *paiv1beta1.StockKeepingUnit) error {
	return nil
}
