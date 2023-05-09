package service

import (
	"context"
	"fmt"

	v1 "k8s.io/api/core/v1"
	schdv1 "k8s.io/api/scheduling/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	batch "volcano.sh/apis/pkg/apis/batch/v1alpha1"
	vschd "volcano.sh/apis/pkg/apis/scheduling/v1beta1"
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
	Type     string    `json:"type"  validate:"required"` // notebook or job
	Config   JobConfig `json:"config"`
}

type JobConfig struct {
	Roles []JobRole `json:"roles,omitempty"`
}

type JobRole struct {
	Name            string            `json:"name,omitempty"  validate:"required"`
	Image           string            `json:"image,omitempty"  validate:"required"`
	Replicas        int64             `json:"replicas,omitempty"  validate:"required"`
	SKU             string            `json:"sku,omitempty"  validate:"required"`
	Command         []string          `json:"command,omitempty"  validate:"required"`
	NodeSelector    map[string]string `json:"nodeSelector,omitempty" `
	VolumeMountSets []VolumeMountSet  `json:"volumeMountSets,omitempty"`
}

type VolumeSetKind string

var (
	VolumeSetCodeSet  VolumeSetKind = "codeset"
	VolumeSetDataSet  VolumeSetKind = "dataset"
	VolumeSetModelSet VolumeSetKind = "modelset"
)

type VolumeMountSet struct {
	// 数据卷类型 codeset dataset modeset
	Kind       VolumeSetKind `json:"kind,omitempty" validate:"required,oneof='codeset dataset modelset workspace'"`
	Name       string        `json:"name,omitempty" validate:"required,gt=3,lt=20"`    // 数据卷名字
	TargetPath string        `json:"targetPath,omitempty" validate:"required,dirpath"` // 挂载路径
}

func (m *CoreService) ListJobs(ctx context.Context, region string, tenant string, jobtype string) ([]Job, error) {
	list := []Job{}

	s := m.onRT(region, tenant)
	if jobtype != "" {
		s = s.On(CondEqual("type", jobtype))
	}
	if err := s.List(ctx, &list); err != nil {
		return nil, err
	}
	return list, nil
}

func (m *CoreService) CreateJob(ctx context.Context, region string, tenant string, job *Job) error {
	job.Region = region
	job.Tenant = tenant
	if err := m.beforeCreateJobChecks(ctx, job); err != nil {
		return err
	}
	vjob, err := m.convertJob(ctx, job)
	if err != nil {
		return err
	}
	return applyStorage(ctx, m.onRT(region, tenant), job.Name, vjob)
}

func (m *CoreService) GetJob(ctx context.Context, region string, tenant string, name string) (*Job, error) {
	job := &Job{}
	if err := m.onRT(region, tenant).Get(ctx, name, job); err != nil {
		return nil, err
	}
	return job, nil
}

func (m *CoreService) DeleteJob(ctx context.Context, region string, tenant string, name string) error {
	return m.onRT(region, tenant).Delete(ctx, name, &Job{})
}

// beforeCreateJobChecks 创建job前的检查
// 0. 获取对应region的k8s客户端, 如果不存在则返回错误
// 1. 检查是否存在同名job, 如果存在则返回错误
// 2. 检查队列是否存在, 不存在则返回错误
// 3. 检查优先级是否正确, 不存在则返回错误
// 4. 检查数据卷是否存在, 不存在则返回错误
func (m *CoreService) beforeCreateJobChecks(ctx context.Context, job *Job) error {
	cli, err := m.c.ClientOf(job.Region)
	if err != nil {
		return err
	}
	if job.Queue == "" {
		job.Queue = "default"
	}
	if job.Priotiry == "" {
		job.Queue = "default"
	}
	if _, err := m.getVJob(ctx, cli, types.NamespacedName{Namespace: job.Name}); err != nil {
		if !errors.IsNotFound(err) {
			return err
		}
	}
	if _, err := m.getVQueue(ctx, cli, types.NamespacedName{Namespace: job.Queue}); err != nil {
		return err
	}
	if _, err := m.getPriorityClass(ctx, cli, types.NamespacedName{Namespace: job.Priotiry}); err != nil {
		return err
	}
	pvcList := &v1.PersistentVolumeClaimList{}
	if err := cli.List(ctx, pvcList); err != nil {
		return err
	}
	pvcDict := map[string]bool{}
	for _, pvc := range pvcList.Items {
		pvcDict[pvc.Name] = true
	}
	notExistPvcs := []string{}
	for _, role := range job.Config.Roles {
		for _, volumeSet := range role.VolumeMountSets {
			if _, exist := pvcDict[volumeSet.Name]; !exist {
				notExistPvcs = append(notExistPvcs, volumeSet.Name)
			}
		}
	}
	if len(notExistPvcs) > 0 {
		return fmt.Errorf("volumes %v not exists", notExistPvcs)
	}
	return nil
}

// getVJob 在指定集群get volcano job
func (m *CoreService) getVJob(ctx context.Context, cli client.Client, key types.NamespacedName) (*batch.Job, error) {
	job := &batch.Job{}
	err := cli.Get(ctx, key, job)
	return job, err
}

// getQueue 在指定集群get volcano queue
func (m *CoreService) getVQueue(ctx context.Context,
	cli client.Client, key types.NamespacedName,
) (*vschd.Queue, error) {
	q := &vschd.Queue{}
	err := cli.Get(ctx, key, q)
	return q, err
}

// getPriorityClass 在指定集群get priority class
func (m *CoreService) getPriorityClass(ctx context.Context,
	cli client.Client, key types.NamespacedName,
) (*schdv1.PriorityClass, error) {
	prio := &schdv1.PriorityClass{}
	err := cli.Get(ctx, key, prio)
	return prio, err
}

// 将pai job转换为volcano job manifest
func (m *CoreService) convertJob(ctx context.Context, job *Job) (*batch.Job, error) {
	roles := make([]batch.TaskSpec, len(job.Config.Roles))
	for idx, j := range job.Config.Roles {
		volumes, volumeMounts := []v1.Volume{}, []v1.VolumeMount{}
		for _, vol := range j.VolumeMountSets {
			volumes = append(volumes, v1.Volume{
				Name: vol.Name,
				VolumeSource: v1.VolumeSource{
					PersistentVolumeClaim: &v1.PersistentVolumeClaimVolumeSource{
						// 使用转换后的卷名字
						ClaimName: VolumeSetName(job.Tenant, vol.Name),
						// 训练数据集为只读
						ReadOnly: vol.Kind == VolumeSetDataSet,
					},
				},
			})
			volumeMounts = append(volumeMounts, v1.VolumeMount{
				Name:      vol.Name,
				MountPath: vol.TargetPath,
				// 训练数据集为只读
				ReadOnly: vol.Kind == VolumeSetCodeSet,
			})
		}
		role := batch.TaskSpec{
			Name:     j.Name,
			Replicas: int32(j.Replicas),
			Template: v1.PodTemplateSpec{
				Spec: v1.PodSpec{
					Containers: []v1.Container{
						{
							Name:         j.Name,
							Image:        j.Image,
							Command:      j.Command,
							VolumeMounts: volumeMounts,
						},
					},
					Volumes: volumes,
				},
			},
		}
		if err := m.applySku(ctx, job.Region, j.SKU, &role, j.Name); err != nil {
			return nil, err
		}
		roles[idx] = role
	}
	vjob := &batch.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name: job.Name,
		},
		Spec: batch.JobSpec{
			PriorityClassName: job.Priotiry,
			Tasks:             roles,
		},
	}
	return vjob, nil
}

func (m *CoreService) applySku(ctx context.Context,
	region string, skuname string,
	task *batch.TaskSpec, container string,
) error {
	sku, err := m.GetRegionSKU(ctx, region, skuname)
	if err != nil {
		return err
	}
	reslist, labels := sku.Resources.ToResourceList(), sku.Resources.ToNodeSelector()
	for i, c := range task.Template.Spec.Containers {
		if c.Name != container {
			continue
		}
		task.Template.Spec.Containers[i].Resources = v1.ResourceRequirements{
			Requests: reslist,
			Limits:   reslist,
		}
		task.Template.Spec.NodeSelector = labels
	}
	return nil
}

func VolumeSetName(tenant, raw string) string {
	return tenant + "-" + raw
}
