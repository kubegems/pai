package service

import (
	"context"
)

type Image struct {
	Base      `json:",inline"`
	Tenant    string   `json:"tenant,omitempty"` // tenant name, empty means public
	Image     string   `json:"image,omitempty"`
	Public    bool     `json:"public,omitempty"` // public framework to all tenants
	Framework string   `json:"framework,omitempty"`
	Tags      []string `json:"tags,omitempty" gorm:"serializer:json"`
}

func (m *CoreService) ListPublicImages(ctx context.Context) ([]Image, error) {
	list := []Image{}
	if err := m.s.On(CondEqual("public", true)).List(ctx, &list); err != nil {
		return nil, err
	}
	return list, nil
}

func (m *CoreService) ListImages(ctx context.Context, tenant string) ([]Image, error) {
	list := []Image{}
	if err := m.s.On(CondEqual("tenant", tenant)).List(ctx, &list); err != nil {
		return nil, err
	}
	return list, nil
}

func (m *CoreService) ApplyImages(ctx context.Context, tenant string, framework Image) error {
	framework.Tenant = tenant
	return applyStorage(ctx, m.s.On(CondEqual("tenant", tenant)), framework.Name, &framework)
}

func (m *CoreService) DeleteImages(ctx context.Context, tenant, name string) error {
	return m.s.On(CondEqual("tenant", tenant)).Delete(ctx, name, &Image{})
}
