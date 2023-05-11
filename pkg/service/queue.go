package service

import (
	"context"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

type Queue struct {
	Base        `json:",inline"`
	Weight      int32  `json:"weight"`
	Region      string `json:"region"`
	Reclaimable bool   `json:"reclaimable"`
}

func (q *Queue) From(paiqueue *paiv1beta1.Queue) {
	q.Base.From(paiqueue)
	q.Weight = paiqueue.Spec.Weight
	q.Reclaimable = paiqueue.Spec.ReclaimPolicy != nil &&
		*paiqueue.Spec.ReclaimPolicy == paiv1beta1.ReclaimPolicyAllowEviction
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
		q := Queue{Region: region}
		q.From(&paiqueue)
		list = append(list, q)
	}
	return list, nil
}

func (s *CoreService) ApplyQueue(ctx context.Context, region string, name string, queue *Queue) error {
	queue.Region, queue.Name = region, name

	cli, err := s.c.ClientOf(region)
	if err != nil {
		return err
	}
	paiqueue := &paiv1beta1.Queue{
		ObjectMeta: metav1.ObjectMeta{
			Name:      queue.Name,
			Namespace: s.options.Namespace,
		},
		Spec: paiv1beta1.QueueSpec{
			Weight: queue.Weight,
			ReclaimPolicy: func() *paiv1beta1.ReclaimPolicy {
				if queue.Reclaimable {
					policy := paiv1beta1.ReclaimPolicyAllowEviction
					return &policy
				}
				return nil
			}(),
		},
	}
	exists := paiqueue.DeepCopy()
	if _, err := controllerutil.CreateOrUpdate(ctx, cli, exists, func() error {
		exists.Spec = paiqueue.Spec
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
	queue := &Queue{Region: region}
	queue.From(paiqueue)
	return queue, nil
}

func (s *CoreService) DeleteQueue(ctx context.Context, region, name string) error {
	cli, err := s.c.ClientOf(region)
	if err != nil {
		return err
	}
	paiqueue := &paiv1beta1.Queue{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: s.options.Namespace,
		},
	}
	return client.IgnoreNotFound(cli.Delete(ctx, paiqueue))
}
