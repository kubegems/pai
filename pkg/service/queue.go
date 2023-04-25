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

func (s *CoreService) ListQueues(ctx context.Context, region string) ([]Queue, error) {
	list := []Queue{}
	return list, nil
}

func (s *CoreService) ApplyQueue(ctx context.Context, region string, name string, queue *Queue) error {
	queue.Region = region
	if err := s.beforeCreateQueueChecks(ctx, queue); err != nil {
		return err
	}
	// todo: apply queue

	return nil
}

func (s *CoreService) GetQueue(ctx context.Context, region, name string) (*Queue, error) {
	queue := &Queue{Base: Base{Name: name}}
	return queue, nil
}

func (s *CoreService) DeleteQueue(ctx context.Context, region, name string) error {
	return nil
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
