package service

import (
	"context"
)

type CodeSet struct {
	StorageSet       `json:",inline"`
	CodeSetExtraInfo *CodeSetExtraInfo `json:"extra"`
}

// 如果存在，存储卷创建的时候，同时创建initjob，克隆repo

type CodeSetExtraInfo struct {
	Repo     string `json:"repo" validate:"url"`
	Revision string `json:"revision"` // branch or tag or commit id
	Username string `json:"username"`
	Password string `json:"password"` // password or token
}

func (m *CoreService) ListCodesets(ctx context.Context, region string, tenant string) ([]CodeSet, error) {
	list := []CodeSet{}
	err := m.onRT(region, tenant).List(ctx, &list)
	return list, err
}

func (m *CoreService) ApplyCodeset(ctx context.Context, region string, tenant string, codeset *CodeSet) error {
	// validate codeset config
	codeset.Region = region
	codeset.Tenant = tenant
	return applyStorage(ctx, m.onRT(region, tenant), codeset.Name, codeset)
}

func (m *CoreService) GetCodeset(ctx context.Context, region string, tenant string, name string) (*CodeSet, error) {
	codeset := &CodeSet{}
	err := m.onRT(region, tenant).Get(ctx, name, codeset)
	return codeset, err
}

func (m *CoreService) DeleteCodeset(ctx context.Context, region string, tenant string, name string) error {
	return m.onRT(region, tenant).Delete(ctx, name, &CodeSet{})
}

func (cs *CodeSet) GenerateInitJob() error {
	if cs.CodeSetExtraInfo == nil {
		return nil
	}
	// todo: create a job

	return nil
}
