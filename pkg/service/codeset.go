package service

import (
	"context"

	batchv1 "k8s.io/api/batch/v1"
	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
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

func (m *CoreService) CreateCodeset(ctx context.Context, region string, tenant string, codeset *CodeSet) error {
	// validate codeset config
	codeset.Region = region
	codeset.Tenant = tenant
	return m.onRT(region, tenant).Create(ctx, codeset.Name, codeset)
}

func (m *CoreService) ApplyCodeset(ctx context.Context, region string, tenant string, codeset *CodeSet) error {
	// validate codeset config
	codeset.Region = region
	codeset.Tenant = tenant
	err := applyStorage(ctx, m.onRT(region, tenant), codeset.Name, codeset)
	if err != nil {
		return err
	}
	return m.RunInitDataJob(ctx, codeset)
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

func (codeextra *CodeSetExtraInfo) container() *v1.Container {
	return &v1.Container{
		Name:  "init-repo",
		Image: InitCodeRepoImage,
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
				Name:  "DATA-REPO",
				Value: codeextra.Repo,
			},
			{
				Name:  "DATA-REV",
				Value: codeextra.Revision,
			},
			{
				Name:  "DATA-USERNAME",
				Value: codeextra.Username,
			},
			{
				Name:  "DATA-PASSWORD",
				Value: codeextra.Password,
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

func (cs *CodeSet) genInitDataJob() *batchv1.Job {
	if cs.CodeSetExtraInfo == nil {
		return nil
	}
	job := cs.genEmptyJob()

	if cs.CodeSetExtraInfo != nil {
		job.Spec.Template.Spec.Containers = append(job.Spec.Template.Spec.Containers, *cs.CodeSetExtraInfo.container())
	}
	if len(job.Spec.Template.Spec.Containers) == 0 {
		return nil
	}
	job.Spec.Template.Spec.Volumes = append(job.Spec.Template.Spec.Volumes, cs.pvcVolume())
	job.SetName("init-repo-" + cs.pvcName())
	return job
}
