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
	"strconv"
	"strings"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"kubegems.io/pai/pkg/apis/pai"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

const (
	TenantFinalizer = "tenant.finalizers.pai.kubegems.io"
)

type TenantReconciler struct {
	provider StorageProvider
	Client   client.Client
}

func (r *TenantReconciler) SetupController(_ context.Context, mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&paiv1beta1.Tenant{}).
		Complete(
			NewBetterReconciler[*paiv1beta1.Tenant](r, mgr,
				WithFinalizer(TenantFinalizer),
			),
		)
}

func (r *TenantReconciler) Sync(ctx context.Context, tenant *paiv1beta1.Tenant) error {
	if err := r.provider.SyncTenant(ctx, tenant); err != nil {
		return err
	}
	if isVirtual, _ := strconv.ParseBool(tenant.Annotations[pai.AnnotationTenanIsVirtual]); isVirtual {
		// remove qeueu
		if err := r.removeQueue(ctx, tenant); err != nil {
			return err
		}
	} else {
		if err := r.syncQueue(ctx, tenant); err != nil {
			return err
		}
	}
	return nil
}

func (r *TenantReconciler) removeQueue(ctx context.Context, tenant *paiv1beta1.Tenant) error {
	queue := &paiv1beta1.Queue{ObjectMeta: metav1.ObjectMeta{Name: tenant.Name, Namespace: tenant.Namespace}}
	return client.IgnoreNotFound(r.Client.Delete(ctx, queue))
}

func (r *TenantReconciler) syncQueue(ctx context.Context, tenant *paiv1beta1.Tenant) error {
	queue := &paiv1beta1.Queue{
		ObjectMeta: metav1.ObjectMeta{
			Name:      tenant.Name,
			Namespace: tenant.Namespace,
		},
	}
	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, queue, func() error {
		queue.Annotations = tenant.Annotations
		queue.Labels = tenant.Labels

		if queue.Spec.Request == nil {
			queue.Spec.Request = make(map[corev1.ResourceName]resource.Quantity)
		}
		if queue.Spec.Limit == nil {
			queue.Spec.Limit = make(map[corev1.ResourceName]resource.Quantity)
		}
		for name, quality := range tenant.Spec.Resources.Requests {
			// skip sku
			if strings.HasPrefix(string(name), "sku/") {
				continue
			}
			queue.Spec.Request[name] = quality
		}
		for name, quality := range tenant.Spec.Resources.Limits {
			// skip sku
			if strings.HasPrefix(string(name), "sku/") {
				continue
			}
			queue.Spec.Limit[name] = quality
		}
		return controllerutil.SetControllerReference(tenant, queue, r.Client.Scheme())
	})
	if err != nil {
		return err
	}
	return nil
}

func (r *TenantReconciler) Remove(ctx context.Context, tenant *paiv1beta1.Tenant) error {
	return r.provider.RemoveTenant(ctx, tenant)
}
