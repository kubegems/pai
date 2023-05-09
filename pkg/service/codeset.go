package service

import (
	"context"

	batchv1 "k8s.io/api/batch/v1"
	v1 "k8s.io/api/core/v1"
	"kubegems.io/kubegems/pkg/utils/httputil/request"
	"kubegems.io/pai/pkg/storage"
)

type CodeSet struct {
	StorageSet `json:",inline"`
	Extra      *CodeSetExtraInfo `json:"extra,omitempty" validate:"omitempty"`
}

// 如果存在，存储卷创建的时候，同时创建initjob，克隆repo

type CodeSetExtraInfo struct {
	Repo     string `json:"repo" validate:"url"`
	Revision string `json:"revision"` // branch or tag or commit id
	Username string `json:"username"`
	Password string `json:"password"` // password or token
}

func (m *CoreService) ListCodesets(ctx context.Context,
	region string, tenant string, opts request.ListOptions,
) ([]CodeSet, int64, error) {
	list := []CodeSet{}
	var total int64
	err := m.onRT(region, tenant).ListWithTotal(ctx, &list, &total, storage.WithListOptions(opts)...)
	return list, total, err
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
	cs := &CodeSet{}
	cs.SetRegionTenantName(region, tenant, name)
	return m.onRT(region, tenant).Delete(ctx, name, cs)
}

// container 获取代码仓库初始化容器spec
func (codeextra *CodeSetExtraInfo) container() *v1.Container {
	return &v1.Container{
		Name:      ContainerNameInitRepo,
		Image:     InitCodeRepoImage,
		Resources: commonResource,
		Env: []v1.EnvVar{
			{
				Name:  EnvKeyRepoURL,
				Value: codeextra.Repo,
			},
			{
				Name:  EnvKeyRepoREV,
				Value: codeextra.Revision,
			},
			{
				Name:  EnvKeyRepoUser,
				Value: codeextra.Username,
			},
			{
				Name:  EnvKeyRepoPass,
				Value: codeextra.Password,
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

// genInitDataJob 生成代码仓库初始化job
func (cs *CodeSet) genInitDataJob() *batchv1.Job {
	if cs.Extra == nil {
		return nil
	}
	job := cs.genEmptyJob()

	if cs.Extra != nil {
		job.Spec.Template.Spec.Containers = append(job.Spec.Template.Spec.Containers, *cs.Extra.container())
	}
	if len(job.Spec.Template.Spec.Containers) == 0 {
		return nil
	}
	job.Spec.Template.Spec.Volumes = append(job.Spec.Template.Spec.Volumes, cs.pvcVolume())
	job.SetName(JobPrefixInitCodeSet + cs.pvcName())
	return job
}
