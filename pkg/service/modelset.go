package service

import "context"

type Modelset struct {
	StorageSet        `json:",inline"`
	ModelSetExtraInfo ModelSetExtraInfo `json:"extra"`
	Status            string            `json:"status"`
}

// 如果存在modelextrainfo，存储卷创建的时候，同时创建initjob，去对应的地址下载文件

type ModelSetExtraInfo struct {
	FromHuggingface *FromHuggingface `json:"fromHuggingface,omitempty"`
	FromURL         *FromURL         `json:"fromURL,omitempty"`
}

type FromHuggingface struct {
	Name        string `json:"name" validate:"required"`
	Kind        string `json:"kind" validate:"oneof='model dataset'"`
	AccessToken string `json:"accesstoken"`
}

type FromURL struct {
	URL    string `json:"url" validate:"required"`
	Format string `json:"format" validate:"oneof='tgz zip tar'"`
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
