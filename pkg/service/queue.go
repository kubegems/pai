package service

import (
	"context"

	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	vschd "volcano.sh/apis/pkg/apis/scheduling/v1beta1"
)

type Queue struct {
	Base        `json:",inline"`
	Weight      int32  `json:"weight"`
	Region      string `json:"region"`
	Reclaimable bool   `json:"reclaimable"`
}

func (s *CoreService) ListQueues(ctx context.Context, region string) ([]*Queue, error) {
	cli, err := s.c.ClientOf(region)
	if err != nil {
		return nil, err
	}
	var vqList vschd.QueueList
	if err := cli.List(ctx, &vqList); err != nil {
		return nil, err
	}
	return queueListKube2Service(vqList, region), nil
}

func (s *CoreService) ApplyQueue(ctx context.Context, region string, name string, queue *Queue) error {
	queue.Region = region
	if err := s.beforeCreateQueueChecks(ctx, queue); err != nil {
		return err
	}
	cli, err := s.c.ClientOf(region)
	if err != nil {
		return err
	}
	var exist vschd.Queue
	exist.SetName(name)
	if err := cli.Get(ctx, types.NamespacedName{Name: name}, &exist); err != nil {
		if errors.IsNotFound(err) {
			if err := cli.Create(ctx, queue.AsVolcanoQueue()); err != nil {
				return err
			}
		} else {
			return err
		}
	} else {
		exist.Spec.Weight = queue.Weight
		exist.Spec.Reclaimable = &queue.Reclaimable
		if err := cli.Update(ctx, &exist); err != nil {
			return err
		}
	}
	return nil
}

func (s *CoreService) GetQueue(ctx context.Context, region, name string) (*Queue, error) {
	cli, err := s.c.ClientOf(region)
	if err != nil {
		return nil, err
	}
	vq, err := s.getVQueue(ctx, cli, types.NamespacedName{Name: name})
	if err != nil {
		return nil, err
	}
	return queueKube2Service(*vq, region), nil
}

func (s *CoreService) DeleteQueue(ctx context.Context, region, name string) error {
	cli, err := s.c.ClientOf(region)
	if err != nil {
		return err
	}
	vq, err := s.getVQueue(ctx, cli, types.NamespacedName{Name: name})
	if err != nil {
		return err
	}
	return cli.Delete(ctx, vq)
}

// beforeCreateQueueChecks
func (m *CoreService) beforeCreateQueueChecks(ctx context.Context, q *Queue) error {
	cli, err := m.c.ClientOf(q.Region)
	if err != nil {
		return err
	}
	_, err = m.getVQueue(ctx, cli, types.NamespacedName{Namespace: q.Name})
	if err != nil {
		if !errors.IsNotFound(err) {
			return err
		}
	}
	return nil
}

func (q *Queue) AsVolcanoQueue() *vschd.Queue {
	vq := &vschd.Queue{
		Spec: vschd.QueueSpec{
			Weight:      q.Weight,
			Reclaimable: &q.Reclaimable,
		},
	}
	vq.SetName(q.Name)
	return vq
}

func queueListKube2Service(list vschd.QueueList, region string) []*Queue {
	result := make([]*Queue, len(list.Items))
	for idx, item := range list.Items {
		result[idx] = queueKube2Service(item, region)
	}
	return result
}

func queueKube2Service(item vschd.Queue, region string) *Queue {
	q := Queue{}
	q.CreatedAt = item.CreationTimestamp.Time
	q.UpdatedAt = item.CreationTimestamp.Time
	q.Name = item.Name
	q.Region = region
	q.Weight = item.Spec.Weight
	return &q
}
