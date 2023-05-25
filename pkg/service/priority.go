package service

import (
	"context"

	schedulingv1 "k8s.io/api/scheduling/v1"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

type Priority struct {
	Base   `json:",inline"`
	Region string `json:"region"`
	Weight int32  `json:"weight" validate:"lt=2000000000,gt=0"`
}

func (p *Priority) From(pc *schedulingv1.PriorityClass, region string) {
	p.Base.From(pc)
	p.Weight = pc.Value
	p.Region = region
}

func (p Priority) To(pc *schedulingv1.PriorityClass) {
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
		if pc.Name == "system-cluster-critical" || pc.Name == "system-node-critical" {
			continue
		}
		priority := Priority{}
		priority.From(&pc, region)
		list = append(list, priority)
	}
	return list, nil
}

func (m *CoreService) ApplyPriority(ctx context.Context, region string, priority *Priority) error {
	priority.Region = region
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return err
	}
	pc := &schedulingv1.PriorityClass{
		ObjectMeta: v1.ObjectMeta{
			Name:      priority.ObjectName(),
			Namespace: m.options.Namespace,
		},
	}
	if _, err := controllerutil.CreateOrUpdate(ctx, cli, pc, func() error {
		priority.To(pc)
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
	priority.From(pc, region)
	return priority, nil
}

func (m *CoreService) DeletePriority(ctx context.Context, region, name string) error {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return err
	}
	pc := &schedulingv1.PriorityClass{}
	Priority{Base: Base{Name: name}, Region: region}.To(pc)
	return client.IgnoreNotFound(cli.Delete(ctx, pc))
}
