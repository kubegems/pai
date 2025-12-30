// Copyright (C) 2023 The Kubegems Authors
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published
// by the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

package service

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"

	"golang.org/x/exp/maps"

	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/selection"
	"k8s.io/apimachinery/pkg/types"
	"kubegems.io/pai/pkg/apis/pai"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	"kubegems.io/pai/pkg/controller"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

const RawSKUName = "pai.kubegems.io/sku-raw-name"

const TopologyKeyNode = "kubernetes.io/hostname"

const MountOutPutPath = "/mnt/output"

type Job struct {
	Base   `json:",inline"`
	Region string          `json:"region"  validate:"required"`
	Tenant string          `json:"tenant"  validate:"required"`
	Config JobConfig       `json:"config"`
	Raw    *paiv1beta1.Job `json:"raw"`
	Status JobStatus       `json:"status"`
}

func (j Job) ObjectName() string {
	return fmt.Sprintf("%s-%s", j.Tenant, j.Name)
}

// nolint funlen
func (j Job) To(paijob *paiv1beta1.Job, namespace string, region *Region) {
	j.Base.To(paijob)
	paijob.Name = j.ObjectName()
	paijob.Namespace = namespace
	if paijob.Labels == nil {
		paijob.Labels = map[string]string{}
	}
	var (
		rdmaSpec              *paiv1beta1.JobDistributionSpec
		networkAttachmentName string
		resources             = v1.ResourceRequirements{
			Limits:   v1.ResourceList{},
			Requests: v1.ResourceList{},
		}
	)
	if j.Config.RDMAEabaled {
		// 根据 RDMAMode 选择不同的配置方式
		switch j.Config.RDMAMode {
		case RDMAModeMultus:
			// Multus CNI 模式：配置第二张网卡 + 设备资源 + DistributionSpec
			rdmaSpec = &paiv1beta1.JobDistributionSpec{
				Enabled: true,
			}
			if region.RDMANetworkAttachmentName != "" {
				networkAttachmentName = region.RDMANetworkAttachmentName
			}
			if region.RDMANetworkCIDR != "" {
				rdmaSpec.Env = []v1.EnvVar{
					{
						Name:  "TARGET_CIDR",
						Value: region.RDMANetworkCIDR,
					},
				}
			}
			if region.RDMANetworkDeviceName != "" {
				resources.Limits[v1.ResourceName(region.RDMANetworkDeviceName)] = resource.MustParse("1")
				resources.Requests[v1.ResourceName(region.RDMANetworkDeviceName)] = resource.MustParse("1")
			}
		case RDMAModeShared:
			fallthrough
		default:
			// Shared 模式（默认）：只申请设备资源，不注入 DistributionSpec
			if region.RDMANetworkDeviceName != "" {
				resources.Limits[v1.ResourceName(region.RDMANetworkDeviceName)] = resource.MustParse("1")
				resources.Requests[v1.ResourceName(region.RDMANetworkDeviceName)] = resource.MustParse("1")
			}
		}
	}

	paijob.Labels[pai.LabelTenant] = j.Tenant
	paijob.Labels[pai.LabelJobKind] = string(j.Config.Kind)
	if j.Config.Deschedule {
		paijob.Labels[pai.LabelDescheduler] = "true"
	}
	// 存储 RDMA 模式到 Annotation
	if j.Config.RDMAEabaled {
		if paijob.Annotations == nil {
			paijob.Annotations = map[string]string{}
		}
		if j.Config.RDMAMode == "" {
			j.Config.RDMAMode = RDMAModeShared // 默认 shared 模式
		}
		paijob.Annotations[pai.AnnotationRDMAMode] = string(j.Config.RDMAMode)
	}
	paijob.Spec = paiv1beta1.JobSpec{
		PriorityName: func() string {
			if j.Config.Preempt {
				return controller.PreemptPriorityClassName
			}
			return j.Config.Priority
		}(),
		NetworkRequirement: func() *paiv1beta1.NetworkRequirement {
			switch j.Config.NetworkRequirement {
			case NetworkRequirementPolicySameZone:
				paijob.Spec.NetworkRequirement = &paiv1beta1.NetworkRequirement{
					Policy:                 paiv1beta1.NetworkRequirementPolicyRequired,
					AllowCrossNetworkLevel: 0, // allow cross one network level
				}
			case NetworkRequirementPolicyCrossOne:
				return &paiv1beta1.NetworkRequirement{
					Policy:                 paiv1beta1.NetworkRequirementPolicyRequired,
					AllowCrossNetworkLevel: 1, // allow cross one network level
				}
			}
			return nil // no network requirement
		}(),
		QueueName:             j.Config.Queue,
		NetworkAttachmentName: networkAttachmentName,
		DistributionSpec:      rdmaSpec,
		TTL:                   j.Config.TTL,
		Paused:                j.Config.Paused,
		Roles: func() []paiv1beta1.JobRole {
			// Propagate RDMA IPC_LOCK flag onto each job role when RDMA is enabled
			// This block modifies the annotations for each role based on RDMA configuration

			roles := []paiv1beta1.JobRole{}
			for _, r := range j.Config.Roles {
				roles = append(roles, paiv1beta1.JobRole{
					Name:                 r.Name,
					Replicas:             r.Replicas,
					StockKeepingUnitName: EncodeToK8sName(r.SKU),
					Image:                r.Image,
					Command:              r.Command,
					Args:                 r.Args,
					NodeSelector:         r.NodeSelector,
					WorkingDir: func() string {
						if r.WorkingDir != "" {
							return r.WorkingDir
						}
						// if workspace mount found use it as working dir
						for _, v := range r.VolumeMountSets {
							if v.Kind != StorageSetKindWorkspace {
								continue
							}
							return v.TargetPath
						}
						return ""
					}(),
					Annotations: func() map[string]string {
						ret := maps.Clone(r.Annotations)
						if ret == nil {
							ret = map[string]string{}
						}
						if j.Config.RDMAEabaled {
							ret[pai.AnnotationRDMAIPCLock] = "true"
						}
						ret[RawSKUName] = r.SKU
						return ret
					}(),
					Labels:        r.Labels,
					SHMSize:       r.SHMSize,
					Env:           r.Env,
					Affinity:      r.SimpleAffinities.ApplyAffinity(j.Tenant, j.Name, r.Affinity.DeepCopy()),
					Resources:     resources,
					Ports:         r.Ports,
					Configs:       r.Configs,
					RestartPolicy: r.RestartPolicy,
					HostNetwork:   r.HostNetwork,
					Privileged:    r.Privileged,
					Mounts: func() []paiv1beta1.StorageSetMount {
						mounts := []paiv1beta1.StorageSetMount{}
						for _, v := range r.VolumeMountSets {
							if v.Name == "" || v.TargetPath == "" {
								continue
							}
							if v.Source == "" {
								v.Source = j.Tenant
							}
							mounts = append(mounts, paiv1beta1.StorageSetMount{
								Annotations: map[string]string{
									pai.LabelMountSource:       string(v.Source),
									pai.LabelStorageSetKind:    string(v.Kind),
									pai.AnnotationOriginalName: v.Name,
								},
								Name: GenerateStorageSetName(string(v.Kind), v.Source, v.Name),
								Path: v.TargetPath,
							})
						}
						return mounts
					}(),
					Lifecycle: r.Lifecycle,
					User:      r.User,
				})
			}
			return roles
		}(),
	}
}

func (j *Job) From(paijob *paiv1beta1.Job) {
	j.Raw = paijob.DeepCopy()
	j.Base.From(paijob)
	if paijob.Labels != nil {
		if tenant := paijob.Labels[pai.LabelTenant]; tenant != "" {
			j.Tenant = tenant
		}
		if kind := paijob.Labels[pai.LabelJobKind]; kind != "" {
			j.Config.Kind = kind
		}
		j.Config.Deschedule = paijob.Labels[pai.LabelDescheduler] == "true"
	}
	j.Name = strings.TrimPrefix(paijob.Name, fmt.Sprintf("%s-", j.Tenant))
	j.DisplayName = strings.TrimPrefix(j.DisplayName, fmt.Sprintf("%s-", j.Tenant))
	j.Config.Paused = paijob.Spec.Paused
	j.Config.Priority, j.Config.Queue = paijob.Spec.PriorityName, paijob.Spec.QueueName
	j.Config.Preempt = paijob.Spec.PriorityName == controller.PreemptPriorityClassName
	j.Config.TTL = paijob.Spec.TTL
	// 从 Annotation 读取 RDMA 配置
	if paijob.Annotations != nil {
		if rdmaMode := paijob.Annotations[pai.AnnotationRDMAMode]; rdmaMode != "" {
			j.Config.RDMAMode = RDMAMode(rdmaMode)
			j.Config.RDMAEabaled = true
		}
	}

	// network requirement
	j.Config.NetworkRequirement = NetworkRequirementPolicyNone
	if paijob.Spec.NetworkRequirement != nil {
		switch paijob.Spec.NetworkRequirement.AllowCrossNetworkLevel {
		case 0:
			j.Config.NetworkRequirement = NetworkRequirementPolicySameZone
		case 1:
			j.Config.NetworkRequirement = NetworkRequirementPolicyCrossOne
		default:
			j.Config.NetworkRequirement = NetworkRequirementPolicyNone
		}
	}

	j.Status = JobStatus(paijob.Status)
	j.Config.Roles = []JobRole{}
	for _, r := range paijob.Spec.Roles {
		role := JobRole{
			Name:             r.Name,
			Image:            r.Image,
			Replicas:         r.Replicas,
			SKU:              r.StockKeepingUnitName,
			Command:          r.Command,
			Args:             r.Args,
			Env:              r.Env,
			WorkingDir:       r.WorkingDir,
			Affinity:         r.Affinity,
			Labels:           r.Labels,
			Annotations:      r.Annotations,
			SHMSize:          r.SHMSize,
			Ports:            r.Ports,
			Configs:          r.Configs,
			NodeSelector:     r.NodeSelector,
			HostNetwork:      r.HostNetwork,
			Privileged:       r.Privileged,
			SimpleAffinities: SimpleAffinitiesFromAffinity(r.Affinity, j.Tenant, j.Name),
			RestartPolicy:    r.RestartPolicy,
			VolumeMountSets: func() []VolumeMountSet {
				sets := []VolumeMountSet{}
				for _, ss := range r.Mounts {
					set := VolumeMountSet{}
					set.From(ss, j.Tenant)
					sets = append(sets, set)
				}
				return sets
			}(),
			Lifecycle: r.Lifecycle,
			User:      r.User,
		}
		if ano := r.Annotations; ano != nil {
			if skuraw := r.Annotations[RawSKUName]; skuraw != "" {
				role.SKU = skuraw
			}
		}
		j.Config.Roles = append(j.Config.Roles, role)
	}
}

type RDMAMode string

const (
	// RDMAModeShared 共享模式：只申请设备资源，Pod 使用主网卡
	RDMAModeShared RDMAMode = "shared"
	// RDMAModeMultus Multus 模式：挂载第二张网卡，独立 RDMA 网络平面
	RDMAModeMultus RDMAMode = "multus"
)

type JobConfig struct {
	Kind               string                   `json:"kind"`
	Preempt            bool                     `json:"preempt"`
	Priority           string                   `json:"priority"`
	Deschedule         bool                     `json:"deschedule"` // allow deschedule
	Queue              string                   `json:"queue"`
	Paused             bool                     `json:"paused"`
	TTL                *metav1.Duration         `json:"ttl"`
	RDMAEabaled        bool                     `json:"rdmaEnabled"`
	RDMAMode           RDMAMode                 `json:"rdmaMode"` // shared 或 multus
	Roles              []JobRole                `json:"roles"`
	NetworkRequirement NetworkRequirementPolicy `json:"networkRequirement"` // 网络要求
}

type JobStatus paiv1beta1.JobStatus

type JobRole struct {
	Name            string                   `json:"name"  validate:"required"`
	Labels          map[string]string        `json:"labels"`
	Annotations     map[string]string        `json:"annotations"`
	Image           string                   `json:"image"  validate:"required"`
	Replicas        int64                    `json:"replicas"  validate:"required"`
	SKU             string                   `json:"sku"  validate:"required"`
	SKUDtails       *SKU                     `json:"skuDetails"` // 用于展示
	Env             []v1.EnvVar              `json:"env"`
	Command         []string                 `json:"command"`
	Args            []string                 `json:"args"`
	Configs         []paiv1beta1.ConfigFile  `json:"configs"`
	NodeSelector    map[string]string        `json:"nodeSelector" `
	VolumeMountSets []VolumeMountSet         `json:"volumeMountSets"`
	SHMSize         resource.Quantity        `json:"shmSize"`
	Ports           []paiv1beta1.JobSpecPort `json:"ports"`
	HostNetwork     bool                     `json:"hostNetwork"`
	Privileged      bool                     `json:"privileged"`
	WorkingDir      string                   `json:"workingDir"`
	Affinity        *v1.Affinity             `json:"affinity"`
	Lifecycle       *v1.Lifecycle            `json:"lifecycle"`
	RestartPolicy   v1.RestartPolicy         `json:"restartPolicy"`

	SimpleAffinities SimpleAffinities `json:"simpleAffinities,omitempty"` // 简单的亲和性调度策略

	User *paiv1beta1.JobRoleUser `json:"user"`
}

const (
	NetworkRequirementPolicyNone     NetworkRequirementPolicy = "None"     // 无网络要求
	NetworkRequirementPolicySameZone NetworkRequirementPolicy = "SameZone" // 同一可用区
	NetworkRequirementPolicyCrossOne NetworkRequirementPolicy = "CrossOne" // 跨一个可用区
)

type NetworkRequirementPolicy string

const (
	SimpleAffinityPolicySameNode      SimpleAffinityPolicy = "SameNode"      // 同一节点
	SimpleAffinityPolicyDifferentNode SimpleAffinityPolicy = "DifferentNode" // 不同节点
)

type SimpleAffinityPolicy string

type SimpleAffinities []SimpleAffinity

func (apps SimpleAffinities) ApplyAffinity(tenant string, selfname string, affinity *v1.Affinity) *v1.Affinity {
	if affinity == nil {
		affinity = &v1.Affinity{}
	}
	if len(apps) == 0 {
		affinity.PodAffinity = nil
		return affinity
	}
	var podAffinity *v1.PodAffinity
	var podAntiAffinity *v1.PodAntiAffinity
	for _, app := range apps {
		if app.Workload == "" {
			app.Workload = selfname // if workload is empty, it means self
		}
		podAffinityTerm := v1.PodAffinityTerm{
			LabelSelector: &metav1.LabelSelector{
				MatchLabels: map[string]string{
					pai.LabelJobName: fmt.Sprintf("%s-%s", tenant, app.Workload),
				},
			},
			TopologyKey: TopologyKeyNode,
		}
		switch app.Policy {
		case SimpleAffinityPolicySameNode:
			if app.Required {
				if podAffinity == nil {
					podAffinity = &v1.PodAffinity{}
				}
				podAffinity.RequiredDuringSchedulingIgnoredDuringExecution = append(
					podAffinity.RequiredDuringSchedulingIgnoredDuringExecution,
					podAffinityTerm)
			} else {
				if podAffinity == nil {
					podAffinity = &v1.PodAffinity{}
				}
				podAffinity.PreferredDuringSchedulingIgnoredDuringExecution = append(
					podAffinity.PreferredDuringSchedulingIgnoredDuringExecution,
					v1.WeightedPodAffinityTerm{
						Weight:          100,
						PodAffinityTerm: podAffinityTerm,
					})
			}
		case SimpleAffinityPolicyDifferentNode:
			if app.Required {
				if podAntiAffinity == nil {
					podAntiAffinity = &v1.PodAntiAffinity{}
				}
				podAntiAffinity.RequiredDuringSchedulingIgnoredDuringExecution = append(
					podAntiAffinity.RequiredDuringSchedulingIgnoredDuringExecution,
					podAffinityTerm)
			} else {
				if podAntiAffinity == nil {
					podAntiAffinity = &v1.PodAntiAffinity{}
				}
				podAntiAffinity.PreferredDuringSchedulingIgnoredDuringExecution = append(
					podAntiAffinity.PreferredDuringSchedulingIgnoredDuringExecution,
					v1.WeightedPodAffinityTerm{Weight: 100, PodAffinityTerm: podAffinityTerm})
			}
		}
	}
	affinity.PodAffinity = podAffinity
	affinity.PodAntiAffinity = podAntiAffinity
	return affinity
}

func SimpleAffinitiesFromAffinity(affinity *v1.Affinity, tenant string, selfname string) SimpleAffinities {
	if affinity == nil {
		return nil
	}
	simpleAffinityFrom := func(podAffinityTerm *v1.PodAffinityTerm, policy SimpleAffinityPolicy, required bool, tenant, selfname string) *SimpleAffinity {
		if podAffinityTerm == nil || podAffinityTerm.LabelSelector == nil || len(podAffinityTerm.LabelSelector.MatchLabels) == 0 {
			return nil
		}
		if podAffinityTerm.TopologyKey != TopologyKeyNode {
			return nil // only support node affinity
		}
		workload := podAffinityTerm.LabelSelector.MatchLabels[pai.LabelJobName]
		if workload == "" {
			return nil // only support job affinity
		}
		workload = strings.TrimPrefix(workload, fmt.Sprintf("%s-", tenant))
		if workload == selfname {
			workload = "" // if self, set to empty
		}
		return &SimpleAffinity{Required: required, Policy: policy, Workload: workload}
	}
	var apps SimpleAffinities
	if affinity.PodAffinity != nil {
		for _, term := range affinity.PodAffinity.RequiredDuringSchedulingIgnoredDuringExecution {
			if app := simpleAffinityFrom(&term, SimpleAffinityPolicySameNode, true, tenant, selfname); app != nil {
				apps = append(apps, *app)
			}
		}
		for _, term := range affinity.PodAffinity.PreferredDuringSchedulingIgnoredDuringExecution {
			if app := simpleAffinityFrom(&term.PodAffinityTerm, SimpleAffinityPolicySameNode, false, tenant, selfname); app != nil {
				apps = append(apps, *app)
			}
		}
	}
	if affinity.PodAntiAffinity != nil {
		for _, term := range affinity.PodAntiAffinity.RequiredDuringSchedulingIgnoredDuringExecution {
			if app := simpleAffinityFrom(&term, SimpleAffinityPolicyDifferentNode, true, tenant, selfname); app != nil {
				apps = append(apps, *app)
			}
		}
		for _, term := range affinity.PodAntiAffinity.PreferredDuringSchedulingIgnoredDuringExecution {
			if app := simpleAffinityFrom(&term.PodAffinityTerm, SimpleAffinityPolicyDifferentNode, false, tenant, selfname); app != nil {
				apps = append(apps, *app)
			}
		}
	}
	return apps
}

type SimpleAffinity struct {
	// Policy is the policy for scheduling pods.
	Policy SimpleAffinityPolicy `json:"policy"`

	// Required means the pod affinity is required.
	// If true, use RequiredDuringSchedulingIgnoredDuringExecution
	// If false, use PreferredDuringSchedulingIgnoredDuringExecution
	Required bool `json:"required,omitempty"`

	// Workload is the workload associated with the Policy.
	// if workload is empty, it means the policy applies to self.
	// If workload is set, it means the policy applies to the specified workload.
	Workload string `json:"workload"`
}

type VolumeMountSet struct {
	// 数据卷类型 codeset dataset modeset
	Kind       StorageSetKind `json:"kind" validate:"required,oneof='codeset dataset modelset workspace'"`
	Name       string         `json:"name" validate:"required,gt=3,lt=20"`    // 数据卷名字
	Source     string         `json:"source"`                                 // 数据卷来源
	TargetPath string         `json:"targetPath" validate:"required,dirpath"` // 挂载路径
}

func (v *VolumeMountSet) From(mount paiv1beta1.StorageSetMount, tenant string) {
	name, kind := "", ""
	source := tenant
	if ano := mount.Annotations; ano != nil {
		if s := ano[pai.LabelMountSource]; s != "" {
			source = s
		}
		if rawname := ano[pai.AnnotationOriginalName]; rawname != "" {
			name = rawname
		}
		if kind = ano[pai.LabelStorageSetKind]; kind != "" {
			kind = string(StorageSetKind(kind))
		}
	}
	// back compatible
	if name == "" {
		name = mount.Name
		if i := strings.IndexRune(mount.Name, '-'); i != -1 {
			kind = mount.Name[:i]
			name = strings.TrimPrefix(mount.Name, fmt.Sprintf("%s-%s-", kind, source))
		}
	}
	v.Name = name
	v.Source = source
	v.Kind = StorageSetKind(kind)
	v.TargetPath = mount.Path
}

type ListJobOptions struct {
	Kind           string
	WithSKUDetails bool
	LabelSelector  labels.Selector
}

func (m *CoreService) ListJobs(ctx context.Context, region string, tenant string, opts ListJobOptions) ([]Job, error) {
	joblist := &paiv1beta1.JobList{}
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return nil, err
	}
	selector := opts.LabelSelector
	if selector == nil {
		selector = labels.NewSelector()
	}
	matchlabels := map[string]string{}
	if tenant != "" {
		matchlabels[pai.LabelTenant] = tenant
	}
	if opts.Kind != "" {
		matchlabels[pai.LabelJobKind] = string(opts.Kind)
	}
	for k, v := range matchlabels {
		requirement, err := labels.NewRequirement(k, selection.Equals, []string{v})
		if err != nil {
			return nil, err
		}
		selector = selector.Add(*requirement)
	}
	if err = cli.List(ctx, joblist,
		client.InNamespace(m.options.Namespace),
		client.MatchingLabelsSelector{Selector: selector}); err != nil {
		return nil, err
	}
	list := make([]Job, 0, len(joblist.Items))
	for _, item := range joblist.Items {
		jobtenant := tenant
		if jobtenant == "" {
			jobtenant = item.Labels[pai.LabelTenant]
		}
		job := Job{Tenant: jobtenant, Region: region}
		job.From(&item)
		list = append(list, job)
	}
	if opts.WithSKUDetails {
		if err := m.completeSKUDetails(ctx, region, list); err != nil {
			return nil, err
		}
	}
	return list, nil
}

func (m *CoreService) completeSKUDetails(ctx context.Context, region string, list []Job) error {
	skus, err := m.ListSKUs(ctx, region, ListSKUOptions{WithDisabled: true})
	if err != nil {
		return err
	}
	skusMap := make(map[string]SKU)
	for _, sku := range skus {
		skusMap[sku.Name] = sku
	}
	for i := range list {
		job := &list[i]
		for j := range job.Config.Roles {
			role := &job.Config.Roles[j]
			if sku, ok := skusMap[role.SKU]; ok {
				role.SKUDtails = &sku
			}
		}
	}
	return nil
}

type CreateJobOptions struct {
	// PreCreateCallback called after complete paijob from job but before submit
	// It provide a chance to modify paijob
	PreCreateCallback func(ctx context.Context, job *paiv1beta1.Job) error
}

func (m *CoreService) CreateJob(ctx context.Context,
	region string, tenant string, job *Job, options CreateJobOptions,
) error {
	return m.applyJob(ctx, region, tenant, job, false, options)
}

func (m *CoreService) UpdateJob(ctx context.Context,
	region string, tenant string, job *Job, options CreateJobOptions,
) error {
	return m.applyJob(ctx, region, tenant, job, true, options)
}

// nolint funlen
func (m *CoreService) applyJob(ctx context.Context,
	region string, tenant string, job *Job, isupdate bool, options CreateJobOptions,
) error {
	job.Region, job.Tenant = region, tenant
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return err
	}
	regionInstance := &Region{}
	if err := m.s.Get(ctx, region, regionInstance); err != nil {
		return err
	}
	// default use tenant queue
	job.Config.Queue = tenant
	switch job.Config.Kind {
	case pai.JobKindModeling:
		job.Config.Priority = controller.LowPriorityClassName
		applyJobAffinityPreferLabel(job, pai.LabelNodeRoleCompute)
		applyJobRoleRestartPolicy(job, v1.RestartPolicyAlways)
		// do not specify working dir if empty
		// some times user want to use default working dir of image
		if false {
			applyJobWorkingDir(job)
		}
	// only training job need output now
	case pai.JobKindTraining:
		if createoutputpath := job.Annotations[pai.AnnotationCreateOutPut]; createoutputpath != "" {
			if err := m.applyJobOutPut(ctx, cli, region, tenant, job, createoutputpath); err != nil {
				return err
			}
		}
		if job.Config.Priority == "" {
			job.Config.Priority = controller.DefaultPriorityClassName
		}
		applyJobAffinityPreferLabel(job, pai.LabelNodeRoleCompute)
	case pai.JobKindInference:
		if job.Config.Priority == "" {
			job.Config.Priority = controller.PreemptPriorityClassName
		}
		applyJobAffinityPreferLabel(job, pai.LabelNodeRoleApp)
		applyJobRoleRestartPolicy(job, v1.RestartPolicyAlways)
	}
	paijob := &paiv1beta1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name:      job.ObjectName(),
			Namespace: m.options.Namespace,
		},
	}
	// if create job return exist error
	if !isupdate {
		job.To(paijob, m.options.Namespace, regionInstance)
		if options.PreCreateCallback != nil {
			if err := options.PreCreateCallback(ctx, paijob); err != nil {
				return err
			}
		}
		return cli.Create(ctx, paijob)
	}
	return GetAndUpdate(ctx, cli, paijob, func() error {
		job.To(paijob, m.options.Namespace, regionInstance)
		if options.PreCreateCallback != nil {
			if err := options.PreCreateCallback(ctx, paijob); err != nil {
				return err
			}
		}
		return nil
	})
}

func GetAndUpdate(ctx context.Context, c client.Client, obj client.Object, f controllerutil.MutateFn) error {
	key := client.ObjectKeyFromObject(obj)
	if err := c.Get(ctx, key, obj); err != nil {
		return err
	}
	existing := obj.DeepCopyObject() //nolint
	if err := f(); err != nil {
		return err
	}
	if equality.Semantic.DeepEqual(existing, obj) {
		return nil
	}
	return c.Update(ctx, obj)
}

var mountsWight = map[StorageSetKind]int{
	StorageSetKindCodeset:   10,
	StorageSetKindWorkspace: 8,
	StorageSetKindModelset:  4,
	StorageSetKindDataset:   1,
}

func applyJobWorkingDir(job *Job) {
	for i := range job.Config.Roles {
		role := &job.Config.Roles[i]
		if role.WorkingDir != "" || len(role.VolumeMountSets) == 0 {
			continue
		}
		slices.SortFunc(role.VolumeMountSets, func(i, j VolumeMountSet) int {
			if mountsWight[i.Kind] < mountsWight[j.Kind] {
				return 1
			}
			if mountsWight[i.Kind] > mountsWight[j.Kind] {
				return -1
			}
			return strings.Compare(i.Name, j.Name)
		})
		role.WorkingDir = role.VolumeMountSets[0].TargetPath
	}
}

func applyJobAffinityPreferLabel(job *Job, labelName string) {
	for i := range job.Config.Roles {
		val := job.Config.Roles[i].Affinity
		if val == nil {
			val = &v1.Affinity{}
		}
		if val.NodeAffinity == nil {
			val.NodeAffinity = &v1.NodeAffinity{}
		}
		updated := []v1.PreferredSchedulingTerm{}
		for _, term := range val.NodeAffinity.PreferredDuringSchedulingIgnoredDuringExecution {
			// remove all exist label
			if len(term.Preference.MatchExpressions) == 1 &&
				term.Preference.MatchExpressions[0].Key == labelName {
				continue
			}
			updated = append(updated, term)
		}
		updated = append(updated, v1.PreferredSchedulingTerm{
			Preference: v1.NodeSelectorTerm{
				MatchExpressions: []v1.NodeSelectorRequirement{
					{Key: labelName, Operator: v1.NodeSelectorOpIn, Values: []string{"true"}},
				},
			},
			Weight: 100, // prefer this label
		})
		val.NodeAffinity.PreferredDuringSchedulingIgnoredDuringExecution = updated
		job.Config.Roles[i].Affinity = val
	}
}

func applyJobRoleRestartPolicy(job *Job, policy v1.RestartPolicy) {
	for i := range job.Config.Roles {
		if job.Config.Roles[i].RestartPolicy == "" {
			job.Config.Roles[i].RestartPolicy = policy
		}
	}
}

func (m *CoreService) applyJobOutPut(
	ctx context.Context, cli client.Client, region string, tenant string, job *Job, outputmountpath string,
) error {
	if outputmountpath == "true" {
		outputmountpath = MountOutPutPath
	}
	if !strings.HasPrefix(outputmountpath, "/") {
		return fmt.Errorf("output path must be absolute path")
	}
	// append out put if not exists
	for i := range job.Config.Roles {
		hasoutput := slices.ContainsFunc(job.Config.Roles[i].VolumeMountSets, func(mount VolumeMountSet) bool {
			return mount.Kind == StorageSetKindOutput
		})
		if !hasoutput {
			job.Config.Roles[i].VolumeMountSets = append(job.Config.Roles[i].VolumeMountSets, VolumeMountSet{
				Kind: StorageSetKindOutput, Name: job.Name, TargetPath: outputmountpath,
			})
		}
	}
	// create storage set if not exists
	tocreate := []*StorageSet{}
	for _, role := range job.Config.Roles {
		for _, mount := range role.VolumeMountSets {
			if mount.Kind != StorageSetKindOutput {
				continue
			}
			// check exists
			mountss := &StorageSet{
				Base:   Base{Name: mount.Name},
				Tenant: tenant, Kind: mount.Kind, Region: region,
				Config: StorageSetConfig{},
			}
			ok, err := m.ExistsStorageSet(ctx, mountss)
			if err != nil {
				return err
			}
			if !ok {
				tocreate = append(tocreate, mountss)
			}
		}
	}
	for _, create := range tocreate {
		paiss := &paiv1beta1.StorageSet{}
		create.To(paiss, m.options.Namespace)
		if _, err := controllerutil.CreateOrPatch(ctx, cli, paiss, func() error {
			create.Creator = job.Creator
			create.To(paiss, m.options.Namespace)
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}

func (m *CoreService) removeJobOutPut(
	ctx context.Context, cli client.Client, region string, tenant string, job *Job,
) error {
	for _, role := range job.Config.Roles {
		for _, mount := range role.VolumeMountSets {
			if mount.Kind != StorageSetKindOutput {
				continue
			}
			if mount.Name != job.Name {
				continue
			}
			paiss := &paiv1beta1.StorageSet{}
			outss := &StorageSet{
				Base:   Base{Name: mount.Name},
				Kind:   StorageSetKindOutput,
				Region: region, Tenant: tenant,
			}
			outss.To(paiss, m.options.Namespace)
			if err := client.IgnoreNotFound(cli.Delete(ctx, paiss)); err != nil {
				return err
			}
		}
	}
	return nil
}

type JobMounts struct {
	Roles []RoleMounts `json:"roles"`
}

type RoleMounts struct {
	Name   string                `json:"name"`
	Mounts []StorageSetWithMount `json:"mounts"`
}

type StorageSetWithMount struct {
	StorageSet `json:",inline"`
	Exists     bool   `json:"exists"`
	TargetPath string `json:"targetPath"`
}

func (m *CoreService) GetJobStorageSets(ctx context.Context,
	region string, tenant string, name string,
) (*JobMounts, error) {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return nil, err
	}
	job := &Job{}
	job.Region, job.Tenant, job.Name = region, tenant, name

	paijob := &paiv1beta1.Job{
		ObjectMeta: metav1.ObjectMeta{Name: job.ObjectName(), Namespace: m.options.Namespace},
	}
	if err := cli.Get(ctx, client.ObjectKeyFromObject(paijob), paijob); err != nil {
		return nil, err
	}
	jobmounts := &JobMounts{}
	for _, role := range paijob.Spec.Roles {
		rolemounts := RoleMounts{Name: role.Name}
		for _, mount := range role.Mounts {
			paiss := &paiv1beta1.StorageSet{
				ObjectMeta: metav1.ObjectMeta{
					Name:      mount.Name,
					Namespace: m.options.Namespace,
				},
			}
			ssm := StorageSetWithMount{
				StorageSet: StorageSet{Region: region, Tenant: tenant},
				TargetPath: mount.Path,
				Exists:     true,
			}
			if err := cli.Get(ctx, client.ObjectKeyFromObject(paiss), paiss); err != nil {
				if !errors.IsNotFound(err) {
					return nil, err
				}
				ssm.Exists = false
				if annotations := mount.Annotations; annotations != nil {
					ssm.Name = annotations[pai.AnnotationOriginalName]
					ssm.Kind = StorageSetKind(annotations[pai.LabelStorageSetKind])
				}
			}
			(&ssm.StorageSet).From(paiss)
			rolemounts.Mounts = append(rolemounts.Mounts, ssm)
		}
		jobmounts.Roles = append(jobmounts.Roles, rolemounts)
	}
	return jobmounts, nil
}

func (m *CoreService) GetJob(ctx context.Context, region string, tenant string, name string) (*Job, error) {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return nil, err
	}
	job := &Job{}
	job.Region, job.Tenant, job.Name = region, tenant, name

	paijob := &paiv1beta1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name:      job.ObjectName(),
			Namespace: m.options.Namespace,
		},
	}
	if err := cli.Get(ctx, client.ObjectKeyFromObject(paijob), paijob); err != nil {
		return nil, err
	}
	job.From(paijob)

	jobs := []Job{*job}
	_ = m.completeSKUDetails(ctx, region, jobs)
	job = &jobs[0]

	return job, nil
}

type DeleteJobOptions struct {
	SkipDeletOutPut bool
}

func (m *CoreService) DeleteJob(ctx context.Context, region string, tenant string, name string, opt DeleteJobOptions) error {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return err
	}
	regionInstance := &Region{}
	if err := m.s.Get(ctx, region, regionInstance); err != nil {
		return err
	}
	job, err := m.GetJob(ctx, region, tenant, name)
	if err != nil {
		return err
	}
	if !opt.SkipDeletOutPut {
		if err := m.removeJobOutPut(ctx, cli, region, tenant, job); err != nil {
			return err
		}
	}
	paijob := &paiv1beta1.Job{}
	job.To(paijob, m.options.Namespace, regionInstance)
	return client.IgnoreNotFound(cli.Delete(ctx, paijob))
}

type JobVersion struct {
	Base    `json:",inline"`
	Version string `json:"version"`
}

func (m *CoreService) ListJobVersions(
	ctx context.Context, region string, tenant string, jobname string,
) ([]JobVersion, error) {
	regionInstance := &Region{}
	if err := m.s.Get(ctx, region, regionInstance); err != nil {
		return nil, err
	}
	paijob := &paiv1beta1.Job{}
	Job{Base: Base{Name: jobname}, Region: region, Tenant: tenant}.To(paijob, m.options.Namespace, regionInstance)
	paijobname := paijob.Name
	_ = paijobname
	return nil, nil
}

type JobPods []v1.Pod

func (m *CoreService) ListJobVersionPods(
	ctx context.Context, region string, tenant string, jobname string, version string,
) (JobPods, error) {
	regionInstance := &Region{}
	if err := m.s.Get(ctx, region, regionInstance); err != nil {
		return nil, err
	}
	paijob := &paiv1beta1.Job{}
	Job{Base: Base{Name: jobname}, Region: region, Tenant: tenant}.To(paijob, m.options.Namespace, regionInstance)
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
	podlist := &v1.PodList{}
	if err := cli.List(ctx, podlist, client.InNamespace(m.options.Namespace), labelsel); err != nil {
		return nil, err
	}
	sort.Slice(podlist.Items, func(i, j int) bool {
		return podlist.Items[i].Name < podlist.Items[j].Name
	})
	return podlist.Items, nil
}

func (m *CoreService) SetJobPause(ctx context.Context,
	region string, tenant string, jobname string, paused bool,
) error {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return err
	}
	regionInstance := &Region{}
	if err := m.s.Get(ctx, region, regionInstance); err != nil {
		return err
	}
	paijob := &paiv1beta1.Job{}
	Job{Base: Base{Name: jobname}, Region: region, Tenant: tenant}.To(paijob, m.options.Namespace, regionInstance)
	patch := client.RawPatch(types.MergePatchType, []byte(fmt.Sprintf(`{"spec":{"paused":%t}}`, paused)))
	return cli.Patch(ctx, paijob, patch)
}
