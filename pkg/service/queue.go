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

package service

import (
	"context"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

type Queue struct {
	Base        `json:",inline"`
	Weight      int32                  `json:"weight"`
	Region      string                 `json:"region"`
	Request     corev1.ResourceList    `json:"request"`
	Capability  corev1.ResourceList    `json:"capability"` // like resources limit
	Reclaimable bool                   `json:"reclaimable"`
	Status      paiv1beta1.QueueStatus `json:"status"`
}

func (q *Queue) From(paiqueue *paiv1beta1.Queue, region string) {
	q.Base.From(paiqueue)
	q.Region = region
	q.Weight = paiqueue.Spec.Weight
	q.Reclaimable = paiqueue.Spec.ReclaimPolicy == paiv1beta1.ReclaimPolicyAllow
	q.Capability = paiqueue.Spec.Limit
	if len(q.Capability) == 0 { // for backward compatibility
		q.Capability = paiqueue.Spec.Capability
	}
	q.Request = paiqueue.Spec.Request
	q.Status = paiqueue.Status
}

func (q Queue) To(paiqueue *paiv1beta1.Queue, ns string) {
	q.Base.To(paiqueue)
	paiqueue.Namespace = ns
	paiqueue.Spec = paiv1beta1.QueueSpec{
		Weight: q.Weight,
		ReclaimPolicy: func() paiv1beta1.ReclaimPolicy {
			if q.Reclaimable {
				return paiv1beta1.ReclaimPolicyAllow
			}
			return paiv1beta1.ReclaimPolicyDeny
		}(),
		Request: q.Request,
		Limit:   q.Capability,
	}
}

func (s *CoreService) ListQueues(ctx context.Context, region string) ([]Queue, error) {
	cli, err := s.c.ClientOf(region)
	if err != nil {
		return nil, err
	}
	paiqueuelist := &paiv1beta1.QueueList{}
	if err := cli.List(ctx, paiqueuelist, client.InNamespace(s.options.Namespace)); err != nil {
		return nil, err
	}
	list := []Queue{}
	for _, paiqueue := range paiqueuelist.Items {
		q := Queue{}
		q.From(&paiqueue, region)
		list = append(list, q)
	}
	return list, nil
}

func (s *CoreService) ApplyQueue(ctx context.Context, region string, queue *Queue) error {
	queue.Region = region
	cli, err := s.c.ClientOf(region)
	if err != nil {
		return err
	}

	// when a tenant queue is created, we need to check if the tenant region is synced
	if err := s.CheckSyncTenantRegion(ctx, region, queue.Name); err != nil {
		return err
	}

	paiqueue := &paiv1beta1.Queue{
		ObjectMeta: v1.ObjectMeta{
			Name:      queue.ObjectName(),
			Namespace: s.options.Namespace,
		},
	}
	if _, err := controllerutil.CreateOrUpdate(ctx, cli, paiqueue, func() error {
		queue.To(paiqueue, s.options.Namespace)
		return nil
	}); err != nil {
		return err
	}
	return nil
}

func (s *CoreService) GetQueue(ctx context.Context, region, name string) (*Queue, error) {
	cli, err := s.c.ClientOf(region)
	if err != nil {
		return nil, err
	}
	paiqueue := &paiv1beta1.Queue{}
	if err := cli.Get(ctx, types.NamespacedName{Namespace: s.options.Namespace, Name: name}, paiqueue); err != nil {
		return nil, err
	}
	queue := &Queue{}
	queue.From(paiqueue, region)
	return queue, nil
}

func (s *CoreService) DeleteQueue(ctx context.Context, region, name string) error {
	cli, err := s.c.ClientOf(region)
	if err != nil {
		return err
	}
	paiqueue := &paiv1beta1.Queue{ObjectMeta: v1.ObjectMeta{
		Namespace: s.options.Namespace,
		Name:      Queue{Base: Base{Name: name}, Region: region}.ObjectName(),
	}}
	return client.IgnoreNotFound(cli.Delete(ctx, paiqueue))
}

func (s *CoreService) HasQueue(ctx context.Context, region, name string) (bool, error) {
	cli, err := s.c.ClientOf(region)
	if err != nil {
		return false, err
	}
	paiqueue := &paiv1beta1.Queue{}
	if err := cli.Get(ctx, types.NamespacedName{Namespace: s.options.Namespace, Name: name}, paiqueue); err != nil {
		if apierrors.IsNotFound(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}
