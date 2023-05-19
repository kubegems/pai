package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/types"
	"kubegems.io/pai/pkg/apis/pai"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

const RawSKUName = "pai.kubegems.io/sku-raw-name"

const MountOutPutPath = "/mnt/output"

type Job struct {
	Base     `json:",inline"`
	Region   string    `json:"region"  validate:"required"`
	Tenant   string    `json:"tenant"  validate:"required"`
	Priotiry string    `json:"priority"  validate:"required"`
	Queue    string    `json:"queue"  validate:"required"`
	Config   JobConfig `json:"config"`
	Status   JobStatus `json:"status"`
}

func (job *Job) GetName() string {
	return job.Name
}

func (job *Job) GetCreationTimestamp() time.Time {
	return job.CreatedAt
}

func (j Job) To(paijob *paiv1beta1.Job, namespace string) {
	GenerateJobName := func(tenant, name string) string {
		return fmt.Sprintf("%s-%s", tenant, name)
	}
	j.Base.To(paijob)
	paijob.Name = GenerateJobName(j.Tenant, j.Name)
	paijob.Namespace = namespace
	if paijob.Labels == nil {
		paijob.Labels = map[string]string{}
	}
	paijob.Labels[pai.LabelTenant] = j.Tenant
	priority, queue := j.Priotiry, j.Queue
	if priority == "" {
		priority = j.Config.Priotiry
	}
	if queue == "" {
		queue = j.Config.Queue
	}
	paijob.Spec = paiv1beta1.JobSpec{
		Priotiry:  priority,
		QueueName: queue,
		Paused:    j.Config.Paused,
		Roles: func() []paiv1beta1.JobRole {
			roles := []paiv1beta1.JobRole{}
			for _, r := range j.Config.Roles {
				roles = append(roles, paiv1beta1.JobRole{
					Name:                 r.Name,
					Replicas:             r.Replicas,
					StockKeepingUnitName: encodeToK8sName(r.SKU),
					Image:                r.Image,
					Command:              r.Command,
					Annotations:          map[string]string{RawSKUName: r.SKU},
					SHMSize:              r.SHMSize,
					Env:                  r.Env,
					Ports:                r.Ports,
					Mounts: func() []paiv1beta1.StorageSetMount {
						mounts := []paiv1beta1.StorageSetMount{}
						for _, v := range r.VolumeMountSets {
							if v.Name == "" || v.TargetPath == "" {
								continue
							}
							mounts = append(mounts, paiv1beta1.StorageSetMount{
								Name:     GenerateStorageSetName(string(v.Kind), j.Tenant, v.Name),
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

func (j *Job) From(paijob *paiv1beta1.Job) {
	j.Base.From(paijob)
	if paijob.Labels != nil {
		if tenant := paijob.Labels[pai.LabelTenant]; tenant != "" {
			j.Tenant = tenant
		}
	}
	j.Name = strings.TrimPrefix(paijob.Name, fmt.Sprintf("%s-", j.Tenant))
	j.Priotiry, j.Queue = paijob.Spec.Priotiry, paijob.Spec.QueueName
	j.Config.Paused = paijob.Spec.Paused
	j.Config.Priotiry, j.Config.Queue = paijob.Spec.Priotiry, paijob.Spec.QueueName
	j.Status = JobStatus(paijob.Status)
	j.Config.Roles = []JobRole{}
	for _, r := range paijob.Spec.Roles {
		role := JobRole{
			Name:         r.Name,
			Image:        r.Image,
			Replicas:     r.Replicas,
			SKU:          r.StockKeepingUnitName,
			Command:      r.Command,
			Env:          r.Env,
			SHMSize:      r.SHMSize,
			Ports:        r.Ports,
			NodeSelector: r.NodeSelector,
			VolumeMountSets: func() []VolumeMountSet {
				sets := []VolumeMountSet{}
				for _, ss := range r.Mounts {
					set := VolumeMountSet{Name: ss.Name, TargetPath: ss.Path}
					if i := strings.IndexRune(set.Name, '-'); i != -1 {
						set.Kind = StorageSetKind(set.Name[:i])
						set.Name = set.Name[i+1:]
					}
					if j.Tenant != "" {
						set.Name = strings.TrimPrefix(set.Name, j.Tenant+"-")
					}
					sets = append(sets, set)
				}
				return sets
			}(),
		}
		if ano := r.Annotations; ano != nil {
			if skuraw := r.Annotations[RawSKUName]; skuraw != "" {
				role.SKU = skuraw
			}
		}
		j.Config.Roles = append(j.Config.Roles, role)
	}
}

type JobConfig struct {
	Priotiry string    `json:"priority"`
	Queue    string    `json:"queue"`
	Paused   bool      `json:"paused"`
	Roles    []JobRole `json:"roles,omitempty"`
}

type JobStatus paiv1beta1.JobStatus

type JobRole struct {
	Name            string                   `json:"name,omitempty"  validate:"required"`
	Image           string                   `json:"image,omitempty"  validate:"required"`
	Replicas        int64                    `json:"replicas,omitempty"  validate:"required"`
	SKU             string                   `json:"sku,omitempty"  validate:"required"`
	Env             []corev1.EnvVar          `json:"env,omitempty"`
	Command         []string                 `json:"command,omitempty"  validate:"required"`
	NodeSelector    map[string]string        `json:"nodeSelector,omitempty" `
	VolumeMountSets []VolumeMountSet         `json:"volumeMountSets,omitempty"`
	SHMSize         resource.Quantity        `json:"shmSize,omitempty"`
	Ports           []paiv1beta1.JobSpecPort `json:"ports,omitempty"`
}

type VolumeMountSet struct {
	// 数据卷类型 codeset dataset modeset
	Kind       StorageSetKind `json:"kind" validate:"required,oneof='codeset dataset modelset workspace'"`
	Name       string         `json:"name" validate:"required,gt=3,lt=20"`    // 数据卷名字
	TargetPath string         `json:"targetPath" validate:"required,dirpath"` // 挂载路径
}

func (m *CoreService) ListJobs(ctx context.Context, region string, tenant string, search string) ([]*Job, error) {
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
	list := []*Job{}
	for _, item := range joblist.Items {
		job := Job{Tenant: tenant, Region: region}
		job.From(&item)
		list = append(list, &job)
	}
	return list, nil
}

func (m *CoreService) CreateJob(ctx context.Context, region string, tenant string, job *Job) error {
	job.Region, job.Tenant = region, tenant
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return err
	}
	if err := m.applyJobOutPut(ctx, cli, region, tenant, job); err != nil {
		return err
	}
	paijob := &paiv1beta1.Job{}
	job.To(paijob, m.options.Namespace)
	if _, err := controllerutil.CreateOrPatch(ctx, cli, paijob, func() error {
		job.To(paijob, m.options.Namespace)
		return nil
	}); err != nil {
		return err
	}
	return nil
}

func (m *CoreService) applyJobOutPut(
	ctx context.Context, cli client.Client, region string, tenant string, job *Job,
) error {
	ss := &StorageSet{
		Base:   Base{Name: job.Name},
		Kind:   StorageSetKindOutput,
		Region: region,
		Tenant: tenant,
	}
	// append mount
	for i := range job.Config.Roles {
		hasoutput := false
		for _, mount := range job.Config.Roles[i].VolumeMountSets {
			if mount.Kind == StorageSetKindOutput || mount.TargetPath == MountOutPutPath {
				hasoutput = true
				break
			}
		}
		if !hasoutput {
			job.Config.Roles[i].VolumeMountSets = append(job.Config.Roles[i].VolumeMountSets, VolumeMountSet{
				Kind:       ss.Kind,
				Name:       ss.Name,
				TargetPath: MountOutPutPath,
			})
		}
	}
	paiss := &paiv1beta1.StorageSet{}
	ss.To(paiss, m.options.Namespace)

	if _, err := controllerutil.CreateOrPatch(ctx, cli, paiss, func() error {
		ss.To(paiss, m.options.Namespace)
		return nil
	}); err != nil {
		return err
	}
	return nil
}

func (m *CoreService) removeJobOutPut(
	ctx context.Context, cli client.Client, region string, tenant string, job *Job,
) error {
	ss := &StorageSet{
		Base:   Base{Name: job.Name},
		Kind:   StorageSetKindOutput,
		Region: region,
		Tenant: tenant,
	}
	paiss := &paiv1beta1.StorageSet{}
	ss.To(paiss, m.options.Namespace)
	return client.IgnoreNotFound(cli.Delete(ctx, paiss))
}

func (m *CoreService) GetJob(ctx context.Context, region string, tenant string, name string) (*Job, error) {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return nil, err
	}
	job := &Job{}
	job.Region, job.Tenant, job.Name = region, tenant, name
	paijob := &paiv1beta1.Job{}
	job.To(paijob, m.options.Namespace)
	if err := cli.Get(ctx, client.ObjectKeyFromObject(paijob), paijob); err != nil {
		return nil, err
	}
	job.From(paijob)
	return job, nil
}

func (m *CoreService) DeleteJob(ctx context.Context, region string, tenant string, name string) error {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return err
	}
	job := &Job{Base: Base{Name: name}, Region: region, Tenant: tenant}
	if err := m.removeJobOutPut(ctx, cli, region, tenant, job); err != nil {
		return err
	}
	paijob := &paiv1beta1.Job{}
	job.To(paijob, m.options.Namespace)
	return client.IgnoreNotFound(cli.Delete(ctx, paijob))
}

type JobVersion struct {
	Base    `json:",inline"`
	Version string `json:"version,omitempty"`
}

func (m *CoreService) ListJobVersions(
	ctx context.Context, region string, tenant string, jobname string,
) ([]JobVersion, error) {
	paijob := &paiv1beta1.Job{}
	Job{Base: Base{Name: jobname}, Region: region, Tenant: tenant}.To(paijob, m.options.Namespace)
	paijobname := paijob.Name
	_ = paijobname
	return nil, nil
}

type JobPods []corev1.Pod

func (m *CoreService) ListJobVersionPods(
	ctx context.Context, region string, tenant string, jobname string, version string,
) (JobPods, error) {
	paijob := &paiv1beta1.Job{}
	Job{Base: Base{Name: jobname}, Region: region, Tenant: tenant}.To(paijob, m.options.Namespace)
	paijobname := paijob.Name
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return nil, err
	}
	labelsel := client.MatchingLabels{
		pai.LabelJobName: paijobname,
	}
	if version != "" {
		labelsel[pai.LabelGeneration] = version
	}
	podlist := &corev1.PodList{}
	if err := cli.List(ctx, podlist, client.InNamespace(m.options.Namespace), labelsel); err != nil {
		return nil, err
	}
	return podlist.Items, nil
}

func (m *CoreService) SetJobPause(ctx context.Context,
	region string, tenant string, jobname string, paused bool,
) error {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return err
	}
	paijob := &paiv1beta1.Job{}
	Job{Base: Base{Name: jobname}, Region: region, Tenant: tenant}.To(paijob, m.options.Namespace)
	patch := client.RawPatch(types.MergePatchType, []byte(fmt.Sprintf(`{"spec":{"paused":%t}}`, paused)))
	return cli.Patch(ctx, paijob, patch)
}
