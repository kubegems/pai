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

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	"kubegems.io/pai/pkg/controller"
)

const (
	ResourceNameJob = corev1.ResourceName("job")
)

type ResourcesSummary map[corev1.ResourceName]ResourceUsage

type ResourceUsage struct {
	Total    resource.Quantity `json:"total"`
	Used     resource.Quantity `json:"used"`
	Declared resource.Quantity `json:"declared"` // declared by may not be used
}

// nolint funlen
func (m *CoreService) Summary(ctx context.Context, region string, tenant string) (*ResourcesSummary, error) {
	jobs, err := m.ListJobs(ctx, region, tenant, ListJobOptions{})
	if err != nil {
		return nil, err
	}
	// total is hard limit of tenant
	total := corev1.ResourceRequirements{Limits: corev1.ResourceList{}, Requests: corev1.ResourceList{}}
	// declared is the resource declared by jobs but may not be in use
	declared := corev1.ResourceRequirements{Limits: corev1.ResourceList{}, Requests: corev1.ResourceList{}}
	// inuse is the resource used by running jobs
	inuse := corev1.ResourceRequirements{Limits: corev1.ResourceList{}, Requests: corev1.ResourceList{}}

	for _, job := range jobs {
		jobkindresoruce := corev1.ResourceName("job." + job.Config.Kind)
		controller.AddResourceList(declared.Limits, corev1.ResourceList{
			jobkindresoruce: *resource.NewQuantity(1, resource.DecimalSI),
			ResourceNameJob: *resource.NewQuantity(1, resource.DecimalSI),
		})
		// tenant hard limit is not set, so total is same as declared
		controller.AddResourceList(total.Limits, corev1.ResourceList{
			jobkindresoruce: *resource.NewQuantity(1, resource.DecimalSI),
			ResourceNameJob: *resource.NewQuantity(1, resource.DecimalSI),
		})
		if job.Status.State.Phase == paiv1beta1.JobPhaseRunning {
			controller.AddResourceList(inuse.Limits, corev1.ResourceList{
				jobkindresoruce: *resource.NewQuantity(1, resource.DecimalSI),
				ResourceNameJob: *resource.NewQuantity(1, resource.DecimalSI),
			})
		}
		for _, role := range job.Status.Roles {
			controller.AddResourceList(declared.Limits, role.Resources.Limits)
			controller.AddResourceList(declared.Requests, role.Resources.Requests)
			if job.Status.State.Phase == paiv1beta1.JobPhaseRunning {
				controller.AddResourceList(inuse.Limits, role.Resources.Limits)
				controller.AddResourceList(inuse.Requests, role.Resources.Requests)
			}
		}
	}

	// job limit currently is not configurable, so total is same as declared
	total.Limits[ResourceNameJob] = declared.Limits[ResourceNameJob]
	// get tenant queue resource, ignore error
	if queue, _ := m.GetQueue(ctx, region, tenant); queue != nil {
		controller.AddResourceList(total.Limits, queue.Request)
		// controller.AddResourceList(total.Limits, queue.Capability)
	}
	ret := ResourcesSummary{}

	for resname, res := range total.Limits {
		val := ret[resname]
		val.Total = res
		ret[resname] = val
	}
	for resname, res := range declared.Limits {
		val := ret[resname]
		val.Declared = res
		ret[resname] = val
	}
	for resname, res := range inuse.Limits {
		val := ret[resname]
		val.Used = res
		ret[resname] = val
	}
	return &ret, nil
}

type ResourceSummary struct {
	Jobs []JobDetail `json:"jobs"`
}
type JobDetail struct {
	Base     `json:",inline"`    // job name
	Kind     JobKind             `json:"kind"`
	Priority string              `json:"priority"`
	Queue    string              `json:"queue"`
	Phase    string              `json:"phase"`
	Resource ResourceRequirement `json:"resource"`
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
			controller.AddResourceList(requirements.Limits, role.Resources.Limits)
			controller.AddResourceList(requirements.Requests, role.Resources.Requests)
		}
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
			Base:     job.Base,
			Kind:     job.Config.Kind,
			Priority: job.Config.Priority,
			Queue:    job.Config.Queue,
			Phase:    string(job.Status.State.Phase),
			Resource: ResourceRequirement{Limit: limit, Request: request},
		})
	}
	return &ResourceSummary{Jobs: jobdetails}, nil
}
