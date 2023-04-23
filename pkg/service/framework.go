package service

import (
	"context"
)

type Framework struct {
	Base      `json:",inline"`
	Tenant    string   `json:"tenant,omitempty"` // tenant name, empty means public
	Image     string   `json:"image,omitempty"`
	Public    bool     `json:"public,omitempty"` // public framework to all tenants
	Framework string   `json:"framework,omitempty"`
	Tags      []string `json:"tags,omitempty"`
}

func (m *CoreService) ListPublicFrameworks(ctx context.Context) ([]Framework, error) {
	list := []Framework{}
	if err := m.s.On(CondEqual("public", true)).List(ctx, &list); err != nil {
		return nil, err
	}
	return list, nil
}

func (m *CoreService) ListFrameworks(ctx context.Context, tenant string) ([]Framework, error) {
	list := []Framework{}
	if err := m.s.On(CondEqual("tenant", tenant)).List(ctx, &list); err != nil {
		return nil, err
	}
	return list, nil
}

func (m *CoreService) ApplyFramework(ctx context.Context, tenant string, framework Framework) error {
	framework.Tenant = tenant
	return applyStorage(ctx, m.s.On(CondEqual("tenant", tenant)), framework.Name, &framework)
}

func (m *CoreService) DeleteFramework(ctx context.Context, tenant, name string) error {
	return m.s.On(CondEqual("tenant", tenant)).Delete(ctx, name, &Framework{})
}
