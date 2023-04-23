package service

import "context"

type Queue struct {
	Base   `json:",inline"`
	Region string `json:"region"`
}

func (s *CoreService) ListQueues(ctx context.Context, region string) ([]Queue, error) {
	list := []Queue{}
	return list, nil
}

func (s *CoreService) ApplyQueue(ctx context.Context, region string, name string, queue *Queue) error {
	queue.Region = region
	return nil
}

func (s *CoreService) GetQueue(ctx context.Context, region, name string) (*Queue, error) {
	queue := &Queue{Base: Base{Name: name}}
	return queue, nil
}

func (s *CoreService) DeleteQueue(ctx context.Context, region, name string) error {
	return nil
}
