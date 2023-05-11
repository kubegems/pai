package service

import (
	"context"
	"fmt"
	"strings"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"kubegems.io/pai/pkg/apis/pai"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

/*
NOTICE:
VolcanoJob 和 VolumeSet 等资源都放在同一个namespace下，因为公共数据集存放在PVC下，
如果跨namespace，pvc不支持跨namespace访问的。
由于我们的资源都在一个namespace下, VolumeSet 就可能出现同名的情况，不同租户的数据需要加上租户前缀
*/

type Job struct {
	Base     `json:",inline"`
	Region   string    `json:"region"  validate:"required"`
	Tenant   string    `json:"tenant"  validate:"required"`
	Priotiry string    `json:"priority"  validate:"required"`
	Queue    string    `json:"queue"  validate:"required"`
	Config   JobConfig `json:"config"`
	Status   JobStatus `json:"status"`
}

func (j Job) To(paijob *paiv1beta1.Job, tenant, namespace string) {
	j.Base.To(paijob)
	paijob.Name = GenerateJobName(j.Tenant, j.Name)
	paijob.Namespace = namespace
	if paijob.Labels == nil {
		paijob.Labels = map[string]string{}
	}
	paijob.Labels[pai.LabelTenant] = tenant
	paijob.Spec = paiv1beta1.JobSpec{
		Priotiry:  j.Priotiry,
		QueueName: j.Queue,
		Roles: func() []paiv1beta1.JobRole {
			roles := []paiv1beta1.JobRole{}
			for _, r := range j.Config.Roles {
				roles = append(roles, paiv1beta1.JobRole{
					Name:                 r.Name,
					Replicas:             r.Replicas,
					StockKeepingUnitName: r.SKU,
					Image:                r.Image,
					Command:              r.Command,
					Mounts: func() []paiv1beta1.StorageSetMount {
						mounts := []paiv1beta1.StorageSetMount{}
						for _, v := range r.VolumeMountSets {
							mounts = append(mounts, paiv1beta1.StorageSetMount{
								Name:     GenerateStorageSetName(tenant, string(v.Kind), v.Name),
								Path:     v.TargetPath,
								Readonly: v.Kind == StorageSetKindCodeset,
							})
						}
						return mounts
					}(),
				})
			}
			return roles
		}(),
	}
}

func (j *Job) From(paijob *paiv1beta1.Job, tenant, region string) {
	j.Base.From(paijob)
	j.Name = strings.TrimPrefix(j.Name, fmt.Sprintf("%s-", tenant))
	j.Region, j.Tenant = region, tenant
	j.Priotiry, j.Queue = paijob.Spec.Priotiry, paijob.Spec.QueueName
	j.Status = JobStatus(paijob.Status)
	j.Config.Roles = []JobRole{}

	for _, r := range paijob.Spec.Roles {
		role := JobRole{
			Name:     r.Name,
			Image:    r.Image,
			Replicas: r.Replicas,
			SKU:      r.StockKeepingUnitName,
			Command:  r.Command,
			VolumeMountSets: func() []VolumeMountSet {
				sets := []VolumeMountSet{}
				for _, ss := range r.Mounts {
					sets = append(sets, VolumeMountSet{
						Name:       ss.Name,
						TargetPath: ss.Path,
					})
				}
				return sets
			}(),
		}
		j.Config.Roles = append(j.Config.Roles, role)
	}
}

type JobConfig struct {
	Roles []JobRole `json:"roles,omitempty"`
}

type JobStatus paiv1beta1.JobStatus

type JobRole struct {
	Name            string            `json:"name,omitempty"  validate:"required"`
	Image           string            `json:"image,omitempty"  validate:"required"`
	Replicas        int64             `json:"replicas,omitempty"  validate:"required"`
	SKU             string            `json:"sku,omitempty"  validate:"required"`
	Command         []string          `json:"command,omitempty"  validate:"required"`
	NodeSelector    map[string]string `json:"nodeSelector,omitempty" `
	VolumeMountSets []VolumeMountSet  `json:"volumeMountSets,omitempty"`
}

type VolumeMountSet struct {
	// 数据卷类型 codeset dataset modeset
	Kind       StorageSetKind `json:"kind,omitempty" validate:"required,oneof='codeset dataset modelset workspace'"`
	Name       string         `json:"name,omitempty" validate:"required,gt=3,lt=20"`    // 数据卷名字
	TargetPath string         `json:"targetPath,omitempty" validate:"required,dirpath"` // 挂载路径
}

func (m *CoreService) ListJobs(ctx context.Context, region string, tenant string, search string) ([]Job, error) {
	joblist := &paiv1beta1.JobList{}
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return nil, err
	}
	if err = cli.List(ctx, joblist,
		client.InNamespace(m.options.Namespace),
		client.MatchingLabels{
			pai.LabelTenant: tenant,
		},
	); err != nil {
		return nil, err
	}
	list := []Job{}
	for _, item := range joblist.Items {
		job := Job{}
		job.From(&item, tenant, region)
		list = append(list, job)
	}
	return list, nil
}

func GenerateJobName(tenant, name string) string {
	return fmt.Sprintf("%s-%s", tenant, name)
}

func GenerateStorageSetName(tenant, kind, name string) string {
	return fmt.Sprintf("%s-%s-%s", tenant, kind, name)
}

func (m *CoreService) CreateJob(ctx context.Context, region string, tenant string, job *Job) error {
	job.Region, job.Tenant = region, tenant

	paijob := &paiv1beta1.Job{}
	job.To(paijob, tenant, m.options.Namespace)

	cli, err := m.c.ClientOf(region)
	if err != nil {
		return err
	}
	if err := cli.Create(ctx, paijob); err != nil {
		return err
	}
	return nil
}

func (m *CoreService) GetJob(ctx context.Context, region string, tenant string, name string) (*Job, error) {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return nil, err
	}
	paijob := &paiv1beta1.Job{
		ObjectMeta: metav1.ObjectMeta{Name: GenerateJobName(tenant, name), Namespace: m.options.Namespace},
	}
	if err := cli.Get(ctx, client.ObjectKeyFromObject(paijob), paijob); err != nil {
		return nil, err
	}
	job := &Job{}
	job.Base.From(paijob)
	job.Name = strings.TrimPrefix(job.Name, fmt.Sprintf("%s-", tenant))
	job.Region, job.Tenant = region, tenant
	job.Priotiry = paijob.Spec.Priotiry
	job.Queue = paijob.Spec.QueueName
	return job, nil
}

func (m *CoreService) DeleteJob(ctx context.Context, region string, tenant string, name string) error {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return err
	}
	paijob := &paiv1beta1.Job{
		ObjectMeta: metav1.ObjectMeta{Name: GenerateJobName(tenant, name), Namespace: m.options.Namespace},
	}
	return client.IgnoreNotFound(cli.Delete(ctx, paijob))
}
