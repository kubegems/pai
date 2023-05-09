package service

import (
	"context"

	"kubegems.io/kubegems/pkg/utils/httputil/request"
	"kubegems.io/pai/pkg/storage"
)

type Workspace struct {
	Base
	Region string          `json:"region" validate:"required"`
	Tenant string          `json:"tenant" validate:"required"`
	Config WorkspaceConfig `json:"config" validate:"required"`
}

type WorkspaceConfig struct {
	Addr     string `json:"addr"` // workspace web ui address
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
}

func (m *CoreService) ListWorkspaces(ctx context.Context,
	region, tenant string, opts request.ListOptions,
) ([]Workspace, int64, error) {
	list, total := []Workspace{}, int64(0)
	if err := m.onRT(region, tenant).ListWithTotal(ctx, &list, &total, storage.WithListOptions(opts)...); err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

func (m *CoreService) CreateWorkspace(ctx context.Context, region, tenant string, workspace *Workspace) error {
	return m.onRT(region, tenant).Create(ctx, workspace.Name, workspace)
}

func (m *CoreService) GetWorkspace(ctx context.Context, region, tenant, name string) (*Workspace, error) {
	workspace := &Workspace{}
	if err := m.onRT(region, tenant).Get(ctx, name, workspace); err != nil {
		return nil, err
	}
	return workspace, nil
}

func (m *CoreService) DeleteWorkspace(ctx context.Context, region, tenant, name string) error {
	return m.onRT(region, tenant).Delete(ctx, name, &Workspace{})
}

func (m *CoreService) UpdateWorkspace(ctx context.Context, workspace *Workspace) error {
	return m.onRT(workspace.Region, workspace.Tenant).Update(ctx, workspace.Name, workspace)
}
