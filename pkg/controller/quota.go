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
	"net/http"

	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/labels"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/webhook"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"
)

type QuotaReconciler struct {
	Client        client.Client
	AdminssionDec *admission.Decoder
}

func (r *QuotaReconciler) SetupWebhook(mgr ctrl.Manager) error {
	mgr.GetWebhookServer().Register("/validate-quota", &webhook.Admission{Handler: r})
	return nil
}

func (r *QuotaReconciler) SetupController(_ context.Context, mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&paiv1beta1.Quota{}).
		Complete(
			NewBetterReconciler[*paiv1beta1.Quota](r, mgr),
		)
}

func (r *QuotaReconciler) Sync(ctx context.Context, quota *paiv1beta1.Quota) error {
	limitstatus := make([]paiv1beta1.LimitStatus, len(quota.Spec.Limits))
	for i := range quota.Spec.Limits {
		limit := &quota.Spec.Limits[i]
		used, err := r.checkLimit(ctx, quota, limit)
		if err != nil {
			return err
		}
		status := &paiv1beta1.LimitStatus{
			Limit: *limit,
			Used:  *used,
		}
		limitstatus[i] = *status
	}
	return nil
}

func (r *QuotaReconciler) Remove(ctx context.Context, quota *paiv1beta1.Quota) error {
	return nil
}

func (r *QuotaReconciler) Handle(ctx context.Context, req admission.Request) admission.Response {
	uns := &unstructured.Unstructured{}
	if err := r.AdminssionDec.Decode(req, uns); err != nil {
		return admission.Errored(http.StatusBadRequest, err)
	}
	// filter matched quota
	quotas := &paiv1beta1.QuotaList{}
	if err := r.Client.List(ctx, quotas, client.InNamespace(req.Namespace)); err != nil {
		return admission.Errored(http.StatusInternalServerError, err)
	}
	for i := range quotas.Items {
		quota := &quotas.Items[i]
		if err := r.validateLimit(ctx, quota, uns); err != nil {
			return admission.Denied(fmt.Sprintf("quota %s/%s: %s", quota.Namespace, quota.Name, err.Error()))
		}
	}
	return admission.Allowed("")
}

func (r *QuotaReconciler) validateLimit(
	ctx context.Context, quota *paiv1beta1.Quota, obj *unstructured.Unstructured,
) error {
	for i := range quota.Spec.Limits {
		limit := &quota.Spec.Limits[i]
		if limit.APIVersion != obj.GetAPIVersion() || limit.Kind != obj.GetKind() {
			continue
		}
		selector, err := metav1.LabelSelectorAsSelector(&limit.Selector)
		if err != nil {
			continue
		}
		if !selector.Matches(labels.Set(obj.GetLabels())) {
			continue
		}
		if _, err := r.checkLimit(ctx, quota, limit); err != nil {
			return err
		}
	}
	return nil
}

func (r *QuotaReconciler) checkLimit(
	ctx context.Context, quota *paiv1beta1.Quota, limit *paiv1beta1.Limit,
) (*resource.Quantity, error) {
	targets := &unstructured.UnstructuredList{}
	targets.SetAPIVersion(limit.APIVersion)
	targets.SetKind(limit.Kind)

	selector, err := metav1.LabelSelectorAsSelector(&limit.Selector)
	if err != nil {
		return nil, err
	}
	if err := r.Client.List(ctx, targets,
		client.InNamespace(quota.Namespace),
		&client.ListOptions{LabelSelector: selector},
	); err != nil {
		return nil, err
	}
	one := resource.MustParse("1")
	used := resource.Quantity{Format: resource.BinarySI}
	for _, item := range targets.Items {
		if limit.FieldPath == "" {
			used.Add(one)
			continue
		}
		_ = item
	}
	if used.Cmp(limit.Limit) > 0 {
		return &used, fmt.Errorf("exceeded on %s/%s: limit %s, used %s", limit.APIVersion, limit.Kind,
			limit.Limit.String(), used.String())
	}
	return &used, nil
}
