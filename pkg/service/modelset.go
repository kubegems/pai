package service

import (
	"context"

	batchv1 "k8s.io/api/batch/v1"
	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
)

type ModelSet struct {
	StorageSet        `json:",inline"`
	ModelSetExtraInfo *ModelSetExtraInfo `json:"extra"`
	Status            string             `json:"status"`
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
	Format string `json:"format" validate:"oneof='raw tgz zip tar'"`
}

func (m *CoreService) ListModelsets(ctx context.Context, region string, tenant string) ([]ModelSet, error) {
	list := []ModelSet{}
	if err := m.onRT(region, tenant).List(ctx, &list); err != nil {
		return nil, err
	}
	return list, nil
}

func (m *CoreService) CreateModelset(ctx context.Context, region string, tenant string, modelset *ModelSet) error {
	modelset.Region = region
	modelset.Tenant = tenant
	return m.onRT(region, tenant).Create(ctx, modelset.Name, modelset)
}

func (m *CoreService) ApplyModelset(ctx context.Context, region string, tenant string, modelset *ModelSet) error {
	modelset.Region = region
	modelset.Tenant = tenant
	if err := applyStorage(ctx, m.onRT(region, tenant), modelset.Name, modelset); err != nil {
		return err
	}
	return m.RunInitDataJob(ctx, modelset)
}

func (m *CoreService) GetModelset(ctx context.Context, region string, tenant string, name string) (*ModelSet, error) {
	modelset := &ModelSet{}
	if err := m.onRT(region, tenant).Get(ctx, name, modelset); err != nil {
		return nil, err
	}
	return modelset, nil
}

func (m *CoreService) DeleteModelset(ctx context.Context, region string, tenant string, name string) error {
	return m.onRT(region, tenant).Delete(ctx, name, &ModelSet{})
}

func (hg *FromHuggingface) container() *v1.Container {
	return &v1.Container{
		Name:  "init-huggingface",
		Image: InitDataFromHuggingfaceImage,
		Resources: v1.ResourceRequirements{
			Limits: v1.ResourceList{
				v1.ResourceCPU:    resource.MustParse("500m"),
				v1.ResourceMemory: resource.MustParse("500Mi"),
			},
			Requests: v1.ResourceList{
				v1.ResourceCPU:    resource.MustParse("500m"),
				v1.ResourceMemory: resource.MustParse("500Mi"),
			},
		},
		Env: []v1.EnvVar{
			{
				Name:  "DATA-KIND",
				Value: hg.Kind,
			},
			{
				Name:  "DATA-MODEL",
				Value: hg.Name,
			},
			{
				Name:  "DATA-TOKEN",
				Value: hg.AccessToken,
			},
		},
		VolumeMounts: []v1.VolumeMount{
			{
				Name:      "datas",
				MountPath: "/datas",
			},
		},
	}
}

func (furl *FromURL) container() *v1.Container {
	return &v1.Container{
		Name:  "init-url",
		Image: InitDataFromURLImage,
		Resources: v1.ResourceRequirements{
			Limits: v1.ResourceList{
				v1.ResourceCPU:    resource.MustParse("500m"),
				v1.ResourceMemory: resource.MustParse("500Mi"),
			},
			Requests: v1.ResourceList{
				v1.ResourceCPU:    resource.MustParse("500m"),
				v1.ResourceMemory: resource.MustParse("500Mi"),
			},
		},
		Env: []v1.EnvVar{
			{
				Name:  "DATA-FORMAT",
				Value: furl.Format,
			},
			{
				Name:  "DATA-URL",
				Value: furl.URL,
			},
		},
		VolumeMounts: []v1.VolumeMount{
			{
				Name:      "datas",
				MountPath: "/datas",
			},
		},
	}
}

func (ms *ModelSet) genInitDataJob() *batchv1.Job {
	if ms.ModelSetExtraInfo == nil {
		return nil
	}
	job := ms.genEmptyJob()
	if ms.ModelSetExtraInfo.FromHuggingface != nil {
		job.Spec.Template.Spec.Containers = append(job.Spec.Template.Spec.Containers, *ms.ModelSetExtraInfo.FromHuggingface.container())
	}
	if ms.ModelSetExtraInfo.FromURL != nil {
		job.Spec.Template.Spec.Containers = append(job.Spec.Template.Spec.Containers, *ms.ModelSetExtraInfo.FromURL.container())
	}
	if len(job.Spec.Template.Spec.Containers) == 0 {
		return nil
	}
	job.Spec.Template.Spec.Volumes = append(job.Spec.Template.Spec.Volumes, ms.pvcVolume())
	job.SetName("init-data-" + ms.pvcName())
	return job
}
