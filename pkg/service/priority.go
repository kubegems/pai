package service

import (
	"context"

	schedulingv1 "k8s.io/api/scheduling/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

type Priority struct {
	Base   `json:",inline"`
	Region string `json:"region"`
	Weight int32  `json:"weight"`
}

func (p *Priority) From(pc *schedulingv1.PriorityClass) {
	p.Base.From(pc)
	p.Weight = pc.Value
}

func (p *Priority) To(pc *schedulingv1.PriorityClass) {
	p.Base.To(pc)
	pc.Value = p.Weight
}

func (m *CoreService) ListPriority(ctx context.Context, region string) ([]Priority, error) {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return nil, err
	}
	priorityList := &schedulingv1.PriorityClassList{}
	if err := cli.List(ctx, priorityList); err != nil {
		return nil, err
	}
	list := []Priority{}
	for _, pc := range priorityList.Items {
		priority := Priority{}
		priority.From(&pc)
		list = append(list, priority)
	}
	return list, nil
}

func (m *CoreService) ApplyPriority(ctx context.Context, region, name string, priority *Priority) error {
	priority.Region = region
	pc := &schedulingv1.PriorityClass{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Value:      priority.Weight,
	}
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return err
	}
	exists := pc.DeepCopy()
	if _, err := controllerutil.CreateOrUpdate(ctx, cli, exists, func() error {
		exists.Value = pc.Value
		return nil
	}); err != nil {
		return err
	}
	return nil
}

func (m *CoreService) GetPriority(ctx context.Context, region, name string) (*Priority, error) {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return nil, err
	}
	pc := &schedulingv1.PriorityClass{}
	if err := cli.Get(ctx, client.ObjectKey{Name: name}, pc); err != nil {
		return nil, err
	}
	priority := &Priority{Region: region}
	priority.From(pc)
	return priority, nil
}

func (m *CoreService) DeletePriority(ctx context.Context, region, name string) error {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return err
	}
	pc := &schedulingv1.PriorityClass{ObjectMeta: metav1.ObjectMeta{Name: name}}
	return client.IgnoreNotFound(cli.Delete(ctx, pc))
}
