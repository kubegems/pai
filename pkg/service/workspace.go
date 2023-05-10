package service

import (
	"context"

	v1 "k8s.io/api/core/v1"
	"kubegems.io/kubegems/pkg/utils/httputil/request"
	"kubegems.io/pai/pkg/storage"
)

type Workspace = StorageSet[WorkspaceConfig, any]

type WorkspaceConfig struct {
	Addr     string `json:"addr"` // workspace web ui address
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
}

func (m *CoreService) ListWorkspaces(ctx context.Context,
	region, tenant string, opts request.ListOptions,
) ([]Workspace, int64, error) {
	return ListStorageSet[WorkspaceConfig, any](ctx, m, region, tenant, StorageSetKindWorkspace, storage.ListOptions{
		Page:   opts.Page,
		Size:   opts.Size,
		Order:  opts.Sort,
		Search: opts.Search,
	})
}

func (m *CoreService) CreateWorkspace(ctx context.Context, region, tenant string, workspace *Workspace) error {
	workspace.Region, workspace.Tenant, workspace.Kind = region, tenant, StorageSetKindWorkspace
	return CreateStorageSet(ctx, m, workspace, StorageSetOptions{CreatePvc: true})
}

func (m *CoreService) GetWorkspace(ctx context.Context, region, tenant, name string) (*Workspace, error) {
	workspace := &Workspace{}
	workspace.Region, workspace.Tenant, workspace.Kind, workspace.Name = region, tenant, StorageSetKindWorkspace, name
	err := GetStorageSet(ctx, m, workspace)
	return workspace, err
}

func (m *CoreService) DeleteWorkspace(ctx context.Context, region, tenant, name string) error {
	workspace := &Workspace{}
	workspace.Region, workspace.Tenant, workspace.Kind, workspace.Name = region, tenant, StorageSetKindWorkspace, name
	return DeleteStorageSet(ctx, m, workspace)
}

func (m *CoreService) UpdateWorkspace(ctx context.Context, region, tenant string, workspace *Workspace) error {
	workspace.Region, workspace.Tenant, workspace.Kind = region, tenant, StorageSetKindWorkspace
	return UpdateStorageSet(ctx, m, workspace, StorageSetOptions{CreatePvc: true})
}

func (extra WorkspaceConfig) InitDataContainerSpec() *v1.Container {
	return nil
}
