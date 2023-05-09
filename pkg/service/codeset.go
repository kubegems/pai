package service

import (
	"context"

	v1 "k8s.io/api/core/v1"
	"kubegems.io/kubegems/pkg/utils/httputil/request"
	"kubegems.io/pai/pkg/storage"
)

// CodeSet 代码仓库,没有实际的存储卷，在job使用时以 init container 的方式去下载代码
type CodeSet = StorageSet[CodeSetConfig, any]

type CodeSetConfig struct {
	Repo     string `json:"repo" validate:"url"`
	Revision string `json:"revision"` // branch or tag or commit id
	Username string `json:"username"`
	Password string `json:"password"` // password or token
}

func (m *CoreService) ListCodesets(ctx context.Context, region string, tenant string,
	opts request.ListOptions,
) ([]CodeSet, int64, error) {
	return ListStorageSet[CodeSetConfig, any](ctx, m, region, tenant, StorageSetKindCodeset, storage.ListOptions{
		Page:   opts.Page,
		Size:   opts.Size,
		Order:  opts.Sort,
		Search: opts.Search,
	})
}

func (m *CoreService) CreateCodeset(ctx context.Context, region string, tenant string, codeset *CodeSet) error {
	codeset.Region, codeset.Tenant, codeset.Kind = region, tenant, StorageSetKindCodeset
	return CreateStorageSet(ctx, m, codeset, StorageSetOptions{})
}

func (m *CoreService) UpdateCodeset(ctx context.Context, region string, tenant string, codeset *CodeSet) error {
	codeset.Region, codeset.Tenant, codeset.Kind = region, tenant, StorageSetKindCodeset
	return UpdateStorageSet(ctx, m, codeset, StorageSetOptions{})
}

func (m *CoreService) GetCodeset(ctx context.Context, region string, tenant string, name string) (*CodeSet, error) {
	codeset := &CodeSet{}
	codeset.Region, codeset.Tenant, codeset.Kind, codeset.Name = region, tenant, StorageSetKindCodeset, name
	err := GetStorageSet(ctx, m, codeset)
	return codeset, err
}

func (m *CoreService) DeleteCodeset(ctx context.Context, region string, tenant string, name string) error {
	cs := &CodeSet{}
	cs.Region, cs.Tenant, cs.Kind, cs.Name = region, tenant, StorageSetKindCodeset, name
	return DeleteStorageSet(ctx, m, cs)
}

// container 获取代码仓库初始化容器spec
func (codeextra *CodeSetConfig) container() *v1.Container {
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

// // genInitDataJob 生成代码仓库初始化job
// func (cs *CodeSet) genInitDataJob() *batchv1.Job {
// 	if cs.Extra == nil {
// 		return nil
// 	}
// 	job := cs.genEmptyJob()

// 	if cs.Extra != nil {
// 		job.Spec.Template.Spec.Containers = append(job.Spec.Template.Spec.Containers, *cs.Extra.container())
// 	}
// 	if len(job.Spec.Template.Spec.Containers) == 0 {
// 		return nil
// 	}
// 	job.Spec.Template.Spec.Volumes = append(job.Spec.Template.Spec.Volumes, cs.pvcVolume())
// 	job.SetName(JobPrefixInitCodeSet + cs.pvcName())
// 	return job
// }
