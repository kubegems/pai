package service

import "context"

type Modelset struct {
	Base   `json:",inline"`
	Region string `json:"region"`
	Tenant string `json:"tenant"`
}

func (m *CoreService) ListModelsets(ctx context.Context, region string, tenant string) ([]Modelset, error) {
	list := []Modelset{}
	if err := m.onRT(region, tenant).List(ctx, &list); err != nil {
		return nil, err
	}
	return list, nil
}

func (m *CoreService) ApplyModelset(ctx context.Context, region string, tenant string, modelset *Modelset) error {
	modelset.Region = region
	modelset.Tenant = tenant
	return applyStorage(ctx, m.onRT(region, tenant), modelset.Name, modelset)
}

func (m *CoreService) GetModelset(ctx context.Context, region string, tenant string, name string) (*Modelset, error) {
	modelset := &Modelset{}
	if err := m.onRT(region, tenant).Get(ctx, name, modelset); err != nil {
		return nil, err
	}
	return modelset, nil
}

func (m *CoreService) DeleteModelset(ctx context.Context, region string, tenant string, name string) error {
	return m.onRT(region, tenant).Delete(ctx, name, &Modelset{})
}
