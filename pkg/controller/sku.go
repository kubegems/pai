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
	"strings"

	"golang.org/x/exp/slices"
	"gopkg.in/inf.v0"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
	"sigs.k8s.io/controller-runtime/pkg/source"
)

type SkuReconciler struct {
	Client            client.Client
	RequestPercentage int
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
		for i := range skuList.Items {
			sku := &skuList.Items[i]
			if SKUMatchNodeLabels(*sku, node) {
				ret = append(ret, reconcile.Request{NamespacedName: client.ObjectKeyFromObject(sku)})
			}
		}
		return ret
	})
}

func (r *SkuReconciler) Sync(ctx context.Context, obj *paiv1beta1.StockKeepingUnit) error {
	if changed, err := r.defaultSpec(ctx, obj); err != nil || changed {
		return err
	}
	// check available
	if err := r.checkAvailable(ctx, obj); err != nil {
		return err
	}
	return nil
}

func (r *SkuReconciler) defaultSpec(ctx context.Context, obj *paiv1beta1.StockKeepingUnit) (bool, error) {
	original := obj.DeepCopy()
	for i := range obj.Spec.Resources {
		item := &obj.Spec.Resources[i]
		// back compatible
		if item.Limit.IsZero() && !item.Quantity.IsZero() {
			item.Limit = item.Quantity.DeepCopy()
		}
		if item.Request.IsZero() {
			item.Request = item.Limit.DeepCopy()
		}
		// if request percentage is set use it to calculate request
		if item.Name == corev1.ResourceCPU || item.Name == corev1.ResourceMemory {
			if mult := r.RequestPercentage; mult > 0 {
				item.Request = calcRequest(item.Limit, mult)
			}
		}
	}
	if equality.Semantic.DeepEqual(original, obj) {
		return false, nil
	}
	return true, r.Client.Update(ctx, obj)
}

// calcRequest returns the request = limit * percentage / 100 in quantity format
func calcRequest(limit resource.Quantity, percentage int) resource.Quantity {
	request := limit.DeepCopy()
	// z = x * (y / 100)
	request.AsDec().Mul(request.AsDec(), inf.NewDec(int64(percentage), 2))
	if limit.Format == resource.BinarySI {
		mval := request.Value()
		for n := 0; true; n++ {
			if mval > 1<<20 {
				mval = mval / (1 << 10)
			} else {
				mval = mval * (1 << (10 * n))
				break
			}
		}
		request.Set(mval)
	}
	// round up to 1m
	request.RoundUp(resource.Milli) // remove string cache
	return request
}

func SKUMatchNodeLabels(sku paiv1beta1.StockKeepingUnit, node *paiv1beta1.Node) bool {
	for _, item := range sku.Spec.Resources {
		if !labels.Set(item.Labels).AsSelector().Matches(labels.Set(node.Status.Labels)) {
			return false
		}
	}
	return true
}

func SKUMatch(sku *paiv1beta1.StockKeepingUnit, node paiv1beta1.Node) (*paiv1beta1.SkuMatchDetail, bool) {
	for _, item := range sku.Spec.Resources {
		labelsel := labels.Set(item.Labels).AsSelector()
		if !labelsel.Matches(labels.Set(node.Status.Labels)) {
			return &paiv1beta1.SkuMatchDetail{
				NodeName: node.Name,
				Reason:   paiv1beta1.ReasonLabelNotMatch,
				Value:    fmt.Sprintf("dose't match [%s]", labelsel.String()),
			}, false
		}
		resourceName, require := corev1.ResourceName(item.Name), item.Limit
		free := node.Status.Resource.Capacity.Name(resourceName, resource.DecimalSI)
		if free.IsZero() {
			continue
		}
		free.Sub(*node.Status.Resource.Requests.Name(resourceName, resource.DecimalSI))
		if free.Cmp(require) < 0 {
			return &paiv1beta1.SkuMatchDetail{
				NodeName: node.Name,
				Reason:   paiv1beta1.ReasonInsufficientResource,
				Value:    fmt.Sprintf("%s required %s but available %s", resourceName, require.String(), free.String()),
			}, false
		}
	}
	return nil, true
}

func (r *SkuReconciler) checkAvailable(ctx context.Context, obj *paiv1beta1.StockKeepingUnit) error {
	nodelist := &paiv1beta1.NodeList{}
	if err := r.Client.List(ctx, nodelist); err != nil {
		return err
	}
	// sort by node name
	slices.SortFunc(nodelist.Items, func(i, j paiv1beta1.Node) int {
		return strings.Compare(i.Name, j.Name)
	})
	details := []paiv1beta1.SkuMatchDetail{}
	for _, node := range nodelist.Items {
		detail, ok := SKUMatch(obj, node)
		if ok {
			UpdateSKUCondition(obj, paiv1beta1.StockKeepingUnitCondition{
				Type:    paiv1beta1.StockKeepingUnitConditionTypeAvailable,
				Status:  corev1.ConditionTrue,
				Reason:  "",
				Details: nil,
			})
			obj.Status.Available = true
			return nil
		}
		details = append(details, *detail)
	}
	obj.Status.Available = false
	UpdateSKUCondition(obj, paiv1beta1.StockKeepingUnitCondition{
		Type:   paiv1beta1.StockKeepingUnitConditionTypeAvailable,
		Status: corev1.ConditionFalse,
		Reason: func() string {
			kindcount := map[paiv1beta1.SkuMatchReason]int{}
			for _, detail := range details {
				if count, ok := kindcount[detail.Reason]; ok {
					kindcount[detail.Reason] = count + 1
				} else {
					kindcount[detail.Reason] = 1
				}
			}
			msgs := []string{}
			for kind, count := range kindcount {
				msgs = append(msgs, fmt.Sprintf("%d node(s) has %s", count, kind))
			}
			return strings.Join(msgs, ",")
		}(),
		Details: details,
	})
	return nil
}

func (r *SkuReconciler) Remove(ctx context.Context, obj *paiv1beta1.StockKeepingUnit) error {
	return nil
}

func GetSKUCondition(
	status *paiv1beta1.StockKeepingUnitStatus, conditionType paiv1beta1.StockKeepingUnitConditionType,
) (int, *paiv1beta1.StockKeepingUnitCondition) {
	if status == nil {
		return -1, nil
	}
	for i, condition := range status.Conditions {
		if condition.Type == conditionType {
			return i, &condition
		}
	}
	return -1, nil
}

func UpdateSKUCondition(task *paiv1beta1.StockKeepingUnit, condition paiv1beta1.StockKeepingUnitCondition) {
	status := &task.Status
	index, oldcond := GetSKUCondition(status, condition.Type)
	now := metav1.Now()
	if oldcond == nil {
		condition.LastTransitionTime = now
		status.Conditions = append(status.Conditions, condition)
	} else {
		if oldcond.Status != condition.Status {
			condition.LastTransitionTime = now
		} else {
			condition.LastTransitionTime = oldcond.LastTransitionTime
		}
		status.Conditions[index] = condition
	}
}
