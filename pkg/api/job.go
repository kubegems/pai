package api

import (
	"time"

	"github.com/emicklei/go-restful/v3"
	"kubegems.io/kubegems/pkg/utils/httputil/response"
	"kubegems.io/pai/pkg/service"
)

type Job = service.Job

func (a *API) ListJobs(req *restful.Request, resp *restful.Response) {
	region, tenant := req.PathParameter("region"), req.PathParameter("tenant")
	jobtype := req.QueryParameter("type")

	jobs, err := a.service.ListJobs(req.Request.Context(), region, tenant, jobtype)
	if err != nil {
		response.Error(resp, err)
		return
	}
	page := response.PageFromRequest(req.Request, jobs,
		func(job Job) string { return job.Name },
		func(job Job) time.Time { return job.CreatedAt })
	response.OK(resp, page)
}

func (a *API) CreateJob(req *restful.Request, resp *restful.Response) {
	region, tenant := req.PathParameter("region"), req.PathParameter("tenant")
	job := &Job{}
	if err := ReadEntityWithValidate(req, job); err != nil {
		response.Error(resp, err)
		return
	}
	SetCreatorFromContext(req.Request.Context(), job)
	if err := a.service.ApplyJob(req.Request.Context(), region, tenant, job); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, job)
}

func (a *API) UpdateJob(req *restful.Request, resp *restful.Response) {
	region, tenant, jobname := req.PathParameter("region"), req.PathParameter("tenant"), req.PathParameter("job")
	job := &Job{}
	if err := ReadEntityWithValidate(req, job); err != nil {
		response.Error(resp, err)
		return
	}
	job.Name = jobname
	SetCreatorFromContext(req.Request.Context(), job)
	if err := a.service.ApplyJob(req.Request.Context(), region, tenant, job); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, job)
}

func (a *API) GetJob(req *restful.Request, resp *restful.Response) {
	region, tenant, job := req.PathParameter("region"), req.PathParameter("tenant"), req.PathParameter("job")
	jobobj, err := a.service.GetJob(req.Request.Context(), region, tenant, job)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, jobobj)
}

func (a *API) DeleteJob(req *restful.Request, resp *restful.Response) {
	region, tenant, job := req.PathParameter("region"), req.PathParameter("tenant"), req.PathParameter("job")
	if err := a.service.DeleteJob(req.Request.Context(), region, tenant, job); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, "ok")
}

func (a *API) StartJob(req *restful.Request, resp *restful.Response) {
	region, tenant, job := req.PathParameter("region"), req.PathParameter("tenant"), req.PathParameter("job")
	if err := a.service.SetJobPause(req.Request.Context(), region, tenant, job, false); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, "ok")
}

func (a *API) StopJob(req *restful.Request, resp *restful.Response) {
	region, tenant, job := req.PathParameter("region"), req.PathParameter("tenant"), req.PathParameter("job")
	if err := a.service.SetJobPause(req.Request.Context(), region, tenant, job, true); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, "ok")
}

type JobVersions = []service.JobVersion

func (a *API) ListJobVersions(req *restful.Request, resp *restful.Response) {
	region, tenant, job := req.PathParameter("region"), req.PathParameter("tenant"), req.PathParameter("job")
	ctx := req.Request.Context()
	versions, err := a.service.ListJobVersions(ctx, region, tenant, job)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, versions)
}

// jobs pods
type JobPods = service.JobPods

func (a *API) ListJobVersionPods(req *restful.Request, resp *restful.Response) {
	region, tenant, job, version := req.PathParameter("region"),
		req.PathParameter("tenant"), req.PathParameter("job"), req.PathParameter("version")
	ctx := req.Request.Context()
	pods, err := a.service.ListJobVersionPods(ctx, region, tenant, job, version)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, pods)
}
