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

package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/labels"
	"kubegems.io/pai/pkg/apis/pai"
	"kubegems.io/pai/pkg/service"
	"xiaoshiai.cn/common/rest/api"
	route "xiaoshiai.cn/common/rest/api"
)

type (
	Job     = service.Job
	JobKind = string
)

func (a *API) ListJobs(resp http.ResponseWriter, req *http.Request) {
	a.JobFunc(resp, req, func(ctx context.Context, region, tenant, _ string, kind JobKind) (any, error) {
		labelssel, err := labels.Parse(api.Query(req, "label-selector", labels.Everything().String()))
		if err != nil {
			return nil, err
		}
		return a.listJobs(ctx, req, region, tenant, kind, labelssel)
	})
}

func (a *API) listJobs(ctx context.Context, req *http.Request,
	region, tenant, kind string, labelssel labels.Selector,
) (*Page[Job], error) {
	phase, creator := api.Query(req, "phase", ""), api.Query(req, "creator", "")
	list, err := a.service.ListJobs(ctx, region, tenant, service.ListJobOptions{
		WithSKUDetails: true,
		Kind:           kind,
		LabelSelector:  labelssel,
	})
	if err != nil {
		return nil, err
	}
	options := api.GetListOptions(req)
	if options.Sort == "" {
		options.Sort = DefaultSort
	}
	pickfunc := func(t Job) bool {
		if phase != "" && string(t.Status.State.Phase) != phase {
			return false
		}
		if creator != "" && t.Creator != creator {
			return false
		}
		return options.Search == "" || strings.Contains(strings.ToLower(t.GetName()), strings.ToLower(options.Search))
	}
	namefunc := func(t Job) string { return t.GetName() }
	timefunc := func(t Job) time.Time { return t.GetCreatedAt() }
	paged := PageFrom(list, options.Page, options.Size, pickfunc, api.SortByFunc(options.Sort, namefunc, timefunc))
	return &paged, nil
}

func (a *API) CreateJob(resp http.ResponseWriter, req *http.Request) {
	a.JobFunc(resp, req, func(ctx context.Context, region, tenant, _ string, kind JobKind) (any, error) {
		job := &Job{}
		if err := ReadEntityWithValidateCtx(req, job); err != nil {
			return nil, err
		}
		SetCreatorFromContext(ctx, job)
		if err := a.service.CreateJob(ctx, region, tenant, job, service.CreateJobOptions{}); err != nil {
			return nil, err
		}
		return job, nil
	})
}

func (a *API) UpdateJob(resp http.ResponseWriter, req *http.Request) {
	a.JobFunc(resp, req, func(ctx context.Context, region, tenant, name string, kind JobKind) (any, error) {
		job := &Job{}
		if err := ReadEntityWithValidateCtx(req, job); err != nil {
			return nil, err
		}
		job.Name = name
		SetCreatorFromContext(ctx, job)
		if err := a.service.UpdateJob(ctx, region, tenant, job, service.CreateJobOptions{}); err != nil {
			return nil, err
		}
		return job, nil
	})
}

func (a *API) GetJob(resp http.ResponseWriter, req *http.Request) {
	a.JobFunc(resp, req, func(ctx context.Context, region, tenant, name string, kind JobKind) (any, error) {
		return a.service.GetJob(ctx, region, tenant, name)
	})
}

func (a *API) DeleteJob(resp http.ResponseWriter, req *http.Request) {
	a.JobFunc(resp, req, func(ctx context.Context, region, tenant, name string, kind JobKind) (any, error) {
		return nil, a.service.DeleteJob(ctx, region, tenant, name, service.DeleteJobOptions{})
	})
}

func (a *API) StartJob(resp http.ResponseWriter, req *http.Request) {
	a.JobFunc(resp, req, func(ctx context.Context, region, tenant, name string, kind JobKind) (any, error) {
		return nil, a.service.SetJobPause(ctx, region, tenant, name, false)
	})
}

func (a *API) StopJob(resp http.ResponseWriter, req *http.Request) {
	a.JobFunc(resp, req, func(ctx context.Context, region, tenant, name string, kind JobKind) (any, error) {
		return nil, a.service.SetJobPause(ctx, region, tenant, name, true)
	})
}

// jobs pods
type JobPods = service.JobPods

func (a *API) ListJobVersionPods(resp http.ResponseWriter, req *http.Request) {
	a.JobFunc(resp, req, func(ctx context.Context, region, tenant, job string, kind JobKind) (any, error) {
		version := api.Path(req, "version", "")
		return a.service.ListJobVersionPods(ctx, region, tenant, job, version)
	})
}

type JobProcessFunc func(ctx context.Context, region, tenant, name string, kind JobKind) (any, error)

func (a *API) JobFunc(resp http.ResponseWriter, req *http.Request, fun JobProcessFunc) {
	region, tenant := api.Path(req, "region", ""), api.Path(req, "tenant", "")
	name := api.Path(req, "job", "")
	kind := api.Query(req, "kind", "")
	obj, err := fun(req.Context(), region, tenant, name, JobKind(kind))
	if err != nil {
		api.Error(resp, err)
	} else if obj != nil {
		api.Success(resp, obj)
	}
}

type JobMounts service.JobMounts

func (a *API) ListJobMounts(resp http.ResponseWriter, req *http.Request) {
	a.JobFunc(resp, req, func(ctx context.Context, region, tenant, job string, kind JobKind) (any, error) {
		return a.service.GetJobStorageSets(ctx, region, tenant, job)
	})
}

func (a *API) routeJobs() api.Group {
	return route.NewGroup("/jobs").Tag("Tenant Job").
		Route(
			route.GET("").Doc("list jobs").
				To(a.ListJobs).
				Param(
					route.QueryParam("kind", "filter by job kind").In(
						pai.JobKindTraining, pai.JobKindModeling, pai.JobKindInference,
					),
					route.QueryParam("phase", "filter by job phase").
						In("Pending", "Running", "Completed", "Failed").Optional(),
					route.QueryParam("creator", "filter by job creator").Optional(),
				).
				Param(pagesParams...).
				Response(Job{}),
			route.POST("").Doc("create job").
				To(a.CreateJob).
				Param(
					route.QueryParam("kind", "job kind").In(
						pai.JobKindTraining, pai.JobKindModeling, pai.JobKindInference).Optional(),
				).
				Param(
					route.BodyParam("job", Job{})).
				Response(Job{}),
			route.GET("/{job}").Doc("get job").
				To(a.GetJob).
				Param(
					route.PathParam("job", "job name")).
				Response(Job{}),
			route.DELETE("/{job}").Doc("delete job").
				To(a.DeleteJob).
				Param(
					route.PathParam("job", "job name")),
			route.POST("/{job}:start").Doc("start job").
				To(a.StartJob).
				Param(
					route.PathParam("job", "job name")).
				Response(Job{}),
			route.PUT("/{job}").Doc("update job").
				To(a.UpdateJob).
				Param(
					route.PathParam("job", "job name"),
					route.BodyParam("job", Job{}),
				).
				Response(Job{}),
			route.POST("/{job}:stop").Doc("stop job").
				To(a.StopJob).
				Param(
					route.PathParam("job", "job name")).
				Response(Job{}),
			route.GET("/{job}/pods").Doc("list job  pods").
				Param(
					route.PathParam("job", "job name")).
				To(a.ListJobVersionPods).
				Response(JobPods{}),
			route.GET("/{job}/mounts").Doc("list job mounts").
				Param(
					route.PathParam("job", "job name")).
				To(a.ListJobMounts).
				Response(JobMounts{}),
		)
}
