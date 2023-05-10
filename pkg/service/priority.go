package service

import (
	"context"

	schdv1 "k8s.io/api/scheduling/v1"
	"k8s.io/apimachinery/pkg/types"
)

type Priority struct {
	Base   `json:",inline"`
	Region string `json:"region"`
	Weight int32  `json:"weight"`
}

func (m *CoreService) ListPriority(ctx context.Context, region string) ([]*Priority, error) {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return nil, err
	}
	list := schdv1.PriorityClassList{}
	if err := cli.List(ctx, &list); err != nil {
		return nil, err
	}
	return priorityListKube2Service(list, region), nil
}

func (m *CoreService) ApplyPriority(ctx context.Context, region, name string, priority *Priority) error {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return err
	}
	var exist schdv1.PriorityClass
	if err := cli.Get(ctx, types.NamespacedName{Name: name}, &exist); err != nil {
		if err := cli.Create(ctx, priority.AsKubePriorityClass()); err != nil {
			return err
		}
	} else {
		exist.Value = priority.Weight
		if err := cli.Update(ctx, &exist); err != nil {
			return err
		}
	}
	return nil
}

func (m *CoreService) GetPriority(ctx context.Context, region, name string) (*Priority, error) {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return nil, err
	}
	priority := schdv1.PriorityClass{}
	if err := cli.Get(ctx, types.NamespacedName{Name: name}, &priority); err != nil {
		return nil, err
	}
	return priorityKube2Service(priority, region), nil
}

func (m *CoreService) DeletePriority(ctx context.Context, region, name string) error {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return err
	}
	todel := schdv1.PriorityClass{}
	todel.SetName(name)
	return cli.Delete(ctx, &todel)
}

func priorityListKube2Service(list schdv1.PriorityClassList, region string) []*Priority {
	result := make([]*Priority, len(list.Items))
	for idx, item := range list.Items {
		result[idx] = priorityKube2Service(item, region)
	}
	return result
}

func priorityKube2Service(item schdv1.PriorityClass, region string) *Priority {
	p := Priority{}
	p.CreatedAt = item.CreationTimestamp.Time
	p.UpdatedAt = item.CreationTimestamp.Time
	p.Name = item.Name
	p.Region = region
	p.Weight = item.Value
	return &p
}

func (p *Priority) AsKubePriorityClass() *schdv1.PriorityClass {
	kubeP := &schdv1.PriorityClass{
		Value: p.Weight,
	}
	kubeP.SetName(p.Name)
	return kubeP
}
