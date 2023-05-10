package service

import (
	"context"

	v1 "k8s.io/api/core/v1"
	"kubegems.io/kubegems/pkg/utils/httputil/request"
	"kubegems.io/pai/pkg/storage"
)

type ModelSet = StorageSet[ModelSetExtraInfo, any]

// 如果存在modelextrainfo，存储卷创建的时候，同时创建initjob，去对应的地址下载文件

type ModelSetExtraInfo struct {
	FromHuggingface *FromHuggingface `json:"fromHuggingface,omitempty" validate:"omitempty"`
	FromURL         *FromURL         `json:"fromURL,omitempty" validate:"omitempty"`
}

type FromHuggingface struct {
	Name        string `json:"name" validate:"required"`
	Revision    string `json:"revision"`
	Kind        string `json:"kind" validate:"oneof='model dataset'"`
	AccessToken string `json:"accesstoken"`
}

type FromURL struct {
	URL    string `json:"url" validate:"required"`
	Format string `json:"format" validate:"oneof=raw tgz zip tar"`
}

func (m *CoreService) ListModelsets(ctx context.Context, region string, tenant string,
	opts request.ListOptions,
) ([]ModelSet, int64, error) {
	return ListStorageSet[ModelSetExtraInfo, any](ctx, m, region, tenant, StorageSetKindModelset, storage.ListOptions{
		Page:   opts.Page,
		Size:   opts.Size,
		Order:  opts.Sort,
		Search: opts.Search,
	})
}

func (m *CoreService) CreateModelset(ctx context.Context, region string, tenant string, modelset *ModelSet) error {
	modelset.Region, modelset.Tenant, modelset.Kind = region, tenant, StorageSetKindModelset
	return CreateStorageSet(ctx, m, modelset, StorageSetOptions{CreatePvc: true})
}

func (m *CoreService) UpdateModelset(ctx context.Context, region string, tenant string, modelset *ModelSet) error {
	modelset.Region, modelset.Tenant, modelset.Kind = region, tenant, StorageSetKindModelset
	return UpdateStorageSet(ctx, m, modelset, StorageSetOptions{CreatePvc: true})
}

func (m *CoreService) GetModelset(ctx context.Context, region string, tenant string, name string) (*ModelSet, error) {
	modelset := &ModelSet{}
	modelset.Region, modelset.Tenant, modelset.Kind, modelset.Name = region, tenant, StorageSetKindModelset, name
	err := GetStorageSet(ctx, m, modelset)
	return modelset, err
}

func (m *CoreService) DeleteModelset(ctx context.Context, region string, tenant string, name string) error {
	modelset := &ModelSet{}
	modelset.Region, modelset.Tenant, modelset.Kind, modelset.Name = region, tenant, StorageSetKindModelset, name
	return DeleteStorageSet(ctx, m, modelset)
}

func (extra ModelSetExtraInfo) InitDataContainerSpec() *v1.Container {
	if extra.FromHuggingface != nil {
		return extra.FromHuggingface.container()
	}
	if extra.FromURL != nil {
		return extra.FromURL.container()
	}
	return nil
}

func (hg *FromHuggingface) container() *v1.Container {
	return &v1.Container{
		Name:      ContainerNameInitHuggingface,
		Image:     InitDataFromHuggingfaceImage,
		Resources: commonResource,
		Env: []v1.EnvVar{
			{
				Name:  EnvKeyHuggingfaceKind,
				Value: hg.Kind,
			},
			{
				Name:  EnvKeyHuggingfaceName,
				Value: hg.Name,
			},
			{
				Name:  EnvKeyHuggingfaceRev,
				Value: hg.Revision,
			},
			{
				Name:  EnvKeyHuggingfaceToken,
				Value: hg.AccessToken,
			},
		},
		VolumeMounts: []v1.VolumeMount{
			{
				Name:      CommonDataVolumeName,
				MountPath: CommonDataVolumePath,
			},
		},
	}
}

// container 生成从url下载数据的容器
func (furl *FromURL) container() *v1.Container {
	return &v1.Container{
		Name:      ContainerNameInitURL,
		Image:     InitDataFromURLImage,
		Resources: commonResource,
		Env: []v1.EnvVar{
			{
				Name:  EnvKeyDataFMT,
				Value: furl.Format,
			},
			{
				Name:  EnvKeyDataURL,
				Value: furl.URL,
			},
		},
		VolumeMounts: []v1.VolumeMount{
			{
				Name:      CommonDataVolumeName,
				MountPath: CommonDataVolumePath,
			},
		},
	}
}

// // genInitDataJob 生成初始化模型的job
// func (ms *ModelSet) genInitDataJob() *batchv1.Job {
// 	if ms.ModelSetExtraInfo == nil {
// 		return nil
// 	}
// 	job := ms.genEmptyJob()
// 	if ms.ModelSetExtraInfo.FromHuggingface != nil {
// 		job.Spec.Template.Spec.Containers = append(job.Spec.Template.Spec.Containers, *ms.ModelSetExtraInfo.FromHuggingface.container())
// 	}
// 	if ms.ModelSetExtraInfo.FromURL != nil {
// 		job.Spec.Template.Spec.Containers = append(job.Spec.Template.Spec.Containers, *ms.ModelSetExtraInfo.FromURL.container())
// 	}
// 	if len(job.Spec.Template.Spec.Containers) == 0 {
// 		return nil
// 	}
// 	job.Spec.Template.Spec.Volumes = append(job.Spec.Template.Spec.Volumes, ms.pvcVolume())
// 	job.SetName(JobPrefixInitModelSet + ms.pvcName())
// 	return job
// }
