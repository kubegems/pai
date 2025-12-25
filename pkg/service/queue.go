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
	"k8s.io/apimachinery/pkg/types"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
)

type Queue struct {
	Base        `json:",inline"`
	Region      string                 `json:"region"`
	Request     corev1.ResourceList    `json:"request"`
	Capability  corev1.ResourceList    `json:"capability"` // like resources limit
	Reclaimable bool                   `json:"reclaimable"`
	Status      paiv1beta1.QueueStatus `json:"status"`
}

func (q *Queue) From(paiqueue *paiv1beta1.Queue, region string) {
	q.Base.From(paiqueue)
	q.Region = region
	q.Reclaimable = paiqueue.Spec.ReclaimPolicy == paiv1beta1.ReclaimPolicyAllow
	q.Capability = paiqueue.Spec.Limit
	q.Request = paiqueue.Spec.Request
	q.Status = paiqueue.Status
}

func (q Queue) To(paiqueue *paiv1beta1.Queue, ns string) {
	q.Base.To(paiqueue)
	paiqueue.Namespace = ns
	paiqueue.Spec = paiv1beta1.QueueSpec{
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

func (s *CoreService) ListQueues(ctx context.Context, region string) ([]*Queue, error) {
	cli, err := s.c.ClientOf(region)
	if err != nil {
		return nil, err
	}
	paiqueues := &paiv1beta1.QueueList{}
	if err := cli.List(ctx, paiqueues); err != nil {
		return nil, err
	}
	queues := make([]*Queue, 0, len(paiqueues.Items))
	for i := range paiqueues.Items {
		paiqueue := &paiqueues.Items[i]
		queue := &Queue{}
		queue.From(paiqueue, region)
		queues = append(queues, queue)
	}
	return queues, nil
}
