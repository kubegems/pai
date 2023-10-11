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
	schedulingv1 "k8s.io/api/scheduling/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"kubegems.io/pai/pkg/apis/pai"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	DefaultModelingQueueName  = "im"
	DefaultInferenceQueueName = "inference"
)

const (
	LowPriorityClassName     = "default-im"
	DefaultPriorityClassName = "default-priority"
	PreemptPriorityClassName = "preempt-priority"
)

var (
	PreemptionPolicyNever                = corev1.PreemptNever
	PreemptionPolicyPreemptLowerPriority = corev1.PreemptLowerPriority
)

// nolint: funlen
func InitResources(ctx context.Context, cli client.Client, options *Options) error {
	objects := []client.Object{
		// default tenant
		&paiv1beta1.Tenant{
			ObjectMeta: v1.ObjectMeta{
				Name:      "default",
				Namespace: options.Namespace,
			},
			Spec: paiv1beta1.TenantSpec{},
		},
		&paiv1beta1.Queue{
			ObjectMeta: v1.ObjectMeta{
				Name:      DefaultModelingQueueName,
				Namespace: options.Namespace,
				Annotations: map[string]string{
					pai.AnnotationDescription: "PAI default interactive modeling queue.",
				},
			},
			Spec: paiv1beta1.QueueSpec{
				ReclaimPolicy: paiv1beta1.ReclaimPolicyAllow,
			},
		},
		&paiv1beta1.Queue{
			ObjectMeta: v1.ObjectMeta{
				Name:      DefaultInferenceQueueName,
				Namespace: options.Namespace,
				Annotations: map[string]string{
					pai.AnnotationDescription: "PAI default inference queue.",
				},
			},
			Spec: paiv1beta1.QueueSpec{
				ReclaimPolicy: paiv1beta1.ReclaimPolicyDeny,
			},
		},
		&schedulingv1.PriorityClass{
			ObjectMeta: metav1.ObjectMeta{
				Name: LowPriorityClassName,
				Annotations: map[string]string{
					pai.AnnotationDescription: "Interactive modeling queue for all tenant",
				},
			},
			Value:            100,
			PreemptionPolicy: &PreemptionPolicyNever,
		},
		&schedulingv1.PriorityClass{
			ObjectMeta: metav1.ObjectMeta{
				Name: DefaultPriorityClassName,
				Annotations: map[string]string{
					pai.AnnotationDescription: "Default priority for every tenant queues",
				},
			},
			PreemptionPolicy: &PreemptionPolicyNever,
			Value:            10000,
		},
		&schedulingv1.PriorityClass{
			ObjectMeta: metav1.ObjectMeta{
				Name: PreemptPriorityClassName,
				Annotations: map[string]string{
					pai.AnnotationDescription: "Preempt priority for every tenant queues",
				},
			},
			PreemptionPolicy: &PreemptionPolicyPreemptLowerPriority,
			Value:            10000000,
		},
	}
	for _, obj := range objects {
		// create if not exist
		if err := client.IgnoreAlreadyExists(cli.Create(ctx, obj)); err != nil {
			return err
		}
	}
	return nil
}
