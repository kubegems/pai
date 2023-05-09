package service

import (
	"context"

	schdv1 "k8s.io/api/scheduling/v1"
)

type Priority struct {
	Base   `json:",inline"`
	Region string `json:"region"`
	Weight int32  `json:"weight"`
}

func (m *CoreService) ListPriority(ctx context.Context, region string) ([]Priority, error) {
	list := []Priority{}
	// TODO: list priority from region cluster
	return list, nil
}

func (m *CoreService) ApplyPriority(ctx context.Context, region, name string, priority Priority) error {
	priority.Region = region
	// TODO: apply priority to region cluster
	return nil
}

func (m *CoreService) GetPriority(ctx context.Context, region, name string) (*Priority, error) {
	priority := &Priority{}
	// TODO: get priority from region cluster
	return priority, nil
}

func (m *CoreService) DeletePriority(ctx context.Context, region, name string) error {
	// TODO: delete priority from region cluster
	return nil
}

func (p *Priority) AsKubePriorityClass() *schdv1.PriorityClass {
	kubeP := &schdv1.PriorityClass{
		Value: p.Weight,
	}
	kubeP.SetName(p.Name)
	return kubeP
}
