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
	"maps"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"kubegems.io/pai/pkg/apis/pai"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	"kubegems.io/pai/pkg/controller"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	ResourceNameJob = corev1.ResourceName("job")
)

type ResourcesSummary map[corev1.ResourceName]ResourceUsage

type ResourceUsage struct {
	Total    resource.Quantity `json:"total"`
	Used     resource.Quantity `json:"used"`
	Declared resource.Quantity `json:"declared"` // preallocated but not in use
}

// nolint funlen
func (m *CoreService) Summary(ctx context.Context, region string, tenant string) (ResourcesSummary, error) {
	jobs, err := m.ListJobs(ctx, region, tenant, ListJobOptions{})
	if err != nil {
		return nil, err
	}
	// total is hard limit of tenant
	total := corev1.ResourceRequirements{Limits: corev1.ResourceList{}}
	// declared is the resource declared by jobs but may not be in use
	declared := corev1.ResourceRequirements{Limits: corev1.ResourceList{}, Requests: corev1.ResourceList{}}
	// inuse is the resource used by running jobs
	inuse := corev1.ResourceRequirements{Limits: corev1.ResourceList{}, Requests: corev1.ResourceList{}}

	for _, job := range jobs {
		jobkindresoruce := corev1.ResourceName("job." + job.Config.Kind)
		AddResourceList(declared.Limits, corev1.ResourceList{
			jobkindresoruce: *resource.NewQuantity(1, resource.DecimalSI),
			ResourceNameJob: *resource.NewQuantity(1, resource.DecimalSI),
		})
		// tenant hard limit is not set, so total is same as declared
		AddResourceList(total.Limits, corev1.ResourceList{
			jobkindresoruce: *resource.NewQuantity(1, resource.DecimalSI),
			ResourceNameJob: *resource.NewQuantity(1, resource.DecimalSI),
		})
		if job.Status.State.Phase == paiv1beta1.JobPhaseRunning {
			AddResourceList(inuse.Limits, corev1.ResourceList{
				jobkindresoruce: *resource.NewQuantity(1, resource.DecimalSI),
				ResourceNameJob: *resource.NewQuantity(1, resource.DecimalSI),
			})
		}
		for _, role := range job.Status.Roles {
			AddResourceList(declared.Limits, role.Resources.Limits)
			AddResourceList(declared.Requests, role.Resources.Requests)
			if job.Status.State.Phase == paiv1beta1.JobPhaseRunning {
				AddResourceList(inuse.Limits, role.Resources.Limits)
				AddResourceList(inuse.Requests, role.Resources.Requests)
			}
		}
	}

	// job limit currently is not configurable, so total is same as declared
	total.Limits[ResourceNameJob] = declared.Limits[ResourceNameJob]
	// get tenant queue resource, ignore error
	if tenant != "" {
		if queue, _ := m.GetQueue(ctx, region, tenant); queue != nil {
			AddResourceList(total.Limits, queue.Capability)
		}
	} else {
		queues, _ := m.ListQueues(ctx, region)
		for _, queue := range queues {
			AddResourceList(total.Limits, queue.Capability)
		}
	}
	AddResourceAsGpu(total.Limits)
	AddResourceAsGpu(declared.Limits)

	// convert special resources to gpu
	AddResourceAsGpu(inuse.Limits)
	AddVGPUAsGpu(inuse.Limits)
	return ResourcesSummaryFrom(total.Limits, declared.Limits, inuse.Limits), nil
}

type ResourceSummary struct {
	Jobs []JobDetail `json:"jobs"`
}
type JobDetail struct {
	Base      `json:",inline"`            // job name
	Kind      string                      `json:"kind"`
	Priority  string                      `json:"priority"`
	Queue     string                      `json:"queue"`
	Phase     string                      `json:"phase"`
	Tenant    string                      `json:"tenant"`
	Resource  ResourceRequirement         `json:"resource"`
	Resources corev1.ResourceRequirements `json:"resources,omitempty"`
}

type ResourceRequirement struct {
	Limit   resource.Quantity `json:"limit"`
	Request resource.Quantity `json:"request"`
}

func (m *CoreService) SummaryResource(
	ctx context.Context, region string, tenant string, resourceName string,
) (*ResourceSummary, error) {
	jobs, err := m.ListJobs(ctx, region, tenant, ListJobOptions{})
	if err != nil {
		return nil, err
	}
	jobdetails := []JobDetail{}
	for _, job := range jobs {
		requirements := corev1.ResourceRequirements{Limits: corev1.ResourceList{}, Requests: corev1.ResourceList{}}
		for _, role := range job.Status.Roles {
			AddResourceList(requirements.Limits, role.Resources.Limits)
			AddResourceList(requirements.Requests, role.Resources.Requests)
		}

		// convert special resources to gpu
		AddResourceAsGpu(requirements.Requests)
		AddResourceAsGpu(requirements.Limits)
		AddVGPUAsGpu(requirements.Requests)
		AddVGPUAsGpu(requirements.Limits)

		requirements.Limits[ResourceNameJob] = *resource.NewQuantity(int64(1), resource.DecimalSI)
		if job.Status.State.Phase == paiv1beta1.JobPhaseRunning {
			requirements.Requests[ResourceNameJob] = *resource.NewQuantity(int64(1), resource.DecimalSI)
		}
		limit := requirements.Limits[corev1.ResourceName(resourceName)]
		request := requirements.Requests[corev1.ResourceName(resourceName)]
		if limit.IsZero() && request.IsZero() {
			continue
		}
		jobdetails = append(jobdetails, JobDetail{
			Base:      job.Base,
			Tenant:    job.Tenant,
			Kind:      job.Config.Kind,
			Priority:  job.Config.Priority,
			Queue:     job.Config.Queue,
			Phase:     string(job.Status.State.Phase),
			Resource:  ResourceRequirement{Limit: limit, Request: request},
			Resources: requirements,
		})
	}
	return &ResourceSummary{Jobs: jobdetails}, nil
}

func (m *CoreService) SummaryCluster(ctx context.Context, region string) (ResourcesSummary, error) {
	// get cluster capacity
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return nil, err
	}
	inuse := corev1.ResourceRequirements{Limits: corev1.ResourceList{}}
	total := corev1.ResourceRequirements{Limits: corev1.ResourceList{}}
	declared := corev1.ResourceRequirements{Limits: corev1.ResourceList{}}

	// inuse
	jobsSummary, _ := m.Summary(ctx, region, "")
	for resourceName, sum := range jobsSummary {
		AddResourceList(inuse.Limits, corev1.ResourceList{resourceName: sum.Used})
		AddResourceList(total.Limits, corev1.ResourceList{resourceName: sum.Total})
	}
	inuse.Limits[corev1.ResourceStorage] = m.sumStorageSet(ctx, cli)

	// total is hard limit of tenant,override total with cluster capacity
	clustercap, _ := m.SummaryClusterCapacity(ctx, region)
	maps.Copy(total.Limits, clustercap)

	// declared is the resource declared by jobs but may not be in use
	tenantsDeclared, _ := m.SummaryTenantsDeclared(ctx, cli)
	maps.Copy(declared.Limits, tenantsDeclared.Limits)

	return ResourcesSummaryFrom(total.Limits, declared.Limits, inuse.Limits), nil
}

func (m *CoreService) SummaryTenantsDeclared(ctx context.Context, cli client.Client) (corev1.ResourceRequirements, error) {
	// declared is the resource declared by jobs but may not be in use
	tenants := &paiv1beta1.TenantList{}
	if err := cli.List(ctx, tenants, client.InNamespace(m.options.Namespace)); err != nil {
		return corev1.ResourceRequirements{}, err
	}
	tenantsDeclared := corev1.ResourceRequirements{Limits: corev1.ResourceList{}, Requests: corev1.ResourceList{}}
	for _, tenant := range tenants.Items {
		AddResourceList(tenantsDeclared.Limits, tenant.Spec.Resources.Limits)
		AddResourceList(tenantsDeclared.Requests, tenant.Spec.Resources.Requests)
	}

	AddResourceAsGpu(tenantsDeclared.Limits)
	AddResourceAsGpu(tenantsDeclared.Requests)

	return tenantsDeclared, nil
}

func (m *CoreService) sumStorageSet(ctx context.Context, cli client.Client) resource.Quantity {
	storagesetlist := &paiv1beta1.StorageSetList{}
	_ = cli.List(ctx, storagesetlist, client.InNamespace(m.options.Namespace))
	ret := resource.Quantity{}
	for _, storageset := range storagesetlist.Items {
		ret.Add(controller.GetCapacityDef(storageset.Spec.Config, resource.Quantity{}))
	}
	return ret
}

func (m *CoreService) SummaryClusterCapacity(ctx context.Context, region string) (corev1.ResourceList, error) {
	// get cluster capacity
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return nil, err
	}
	ret := corev1.ResourceList{}

	storagesecret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			// just hard code here, because we only support one storage
			Name:      "juicefs-base-secret",
			Namespace: "juicefs-system",
		},
		Data: map[string][]byte{},
	}
	// ignore error
	_ = cli.Get(ctx, client.ObjectKeyFromObject(storagesecret), storagesecret)
	storageCap, _ := resource.ParseQuantity(string(storagesecret.Data["storage.capacity"]))
	ret[corev1.ResourceStorage] = storageCap

	nodelist := &corev1.NodeList{}
	_ = cli.List(ctx, nodelist)
	for _, node := range nodelist.Items {
		// use allocatable as capacity, not capacity, k8s preserve some for system
		AddResourceList(ret, node.Status.Allocatable)
	}
	// special handle for gpu
	AddResourceAsGpu(ret)
	return ret, nil
}

func ResourcesSummaryFrom(total, declared, used corev1.ResourceList) ResourcesSummary {
	ret := ResourcesSummary{}
	for resname, res := range total {
		val := ret[resname]
		val.Total = res
		ret[resname] = val
	}
	for resname, res := range declared {
		val := ret[resname]
		val.Declared = res
		ret[resname] = val
	}
	for resname, res := range used {
		val := ret[resname]
		val.Used = res
		ret[resname] = val
	}
	return ret
}

func AddResourceList(dest corev1.ResourceList, src corev1.ResourceList) {
	controller.AddResourceList(dest, src)
}

func AddResourceAsGpu(dest corev1.ResourceList) {
	for resname, quantity := range dest {
		if resname == pai.NvdiaGPUResourceName ||
			resname == pai.HuaweiNPUResourceName310 ||
			resname == pai.HuaweiNPUResourceName910 {
			controller.AddResourceList(dest, corev1.ResourceList{"gpu": quantity})
		}
	}
}

func AddVGPUAsGpu(dest corev1.ResourceList) {
	for resname, quantity := range dest {
		if resname == pai.VolcanoVGPUCoresResourceName {
			// return quantity/100
			ret := quantity.DeepCopy()
			ret.SetScaled(quantity.Value(), -2)
			controller.AddResourceList(dest, corev1.ResourceList{"gpu": ret})
		}
	}
}
