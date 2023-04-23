package service

import (
	"context"
)

type Codeset struct {
	Base     `json:",inline"`
	Region   string `json:"region"`
	Tenant   string `json:"tenant"`
	Repo     string `json:"repo"`
	Revision string `json:"revision"` // branch or tag or commit id
	Username string `json:"username"`
	Password string `json:"password"` // password or token
}

func (m *CoreService) ListCodesets(ctx context.Context, region string, tenant string) ([]Codeset, error) {
	list := []Codeset{}
	err := m.onRT(region, tenant).List(ctx, &list)
	return list, err
}

func (m *CoreService) ApplyCodeset(ctx context.Context, region string, tenant string, codeset *Codeset) error {
	// validate codeset config
	codeset.Region = region
	codeset.Tenant = tenant
	return applyStorage(ctx, m.onRT(region, tenant), codeset.Name, codeset)
}

func (m *CoreService) GetCodeset(ctx context.Context, region string, tenant string, name string) (*Codeset, error) {
	codeset := &Codeset{}
	err := m.onRT(region, tenant).Get(ctx, name, codeset)
	return codeset, err
}

func (m *CoreService) DeleteCodeset(ctx context.Context, region string, tenant string, name string) error {
	return m.onRT(region, tenant).Delete(ctx, name, &Codeset{})
}
