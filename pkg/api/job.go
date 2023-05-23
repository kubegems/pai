package api

import (
	"net/http"
	"time"

	"kubegems.io/library/rest/request"
	"kubegems.io/library/rest/response"
	"kubegems.io/pai/pkg/service"
)

type Job = service.Job

func (a *API) ListJobs(resp http.ResponseWriter, req *http.Request) {
	region, tenant := request.Path(req, "region", ""), request.Path(req, "tenant", "")
	jobtype := request.Query(req, "type", "")

	jobs, err := a.service.ListJobs(req.Context(), region, tenant, jobtype)
	if err != nil {
		response.Error(resp, err)
		return
	}
	page := response.PageFromRequest(req, jobs,
		func(job Job) string { return job.Name },
		func(job Job) time.Time { return job.CreatedAt })
	response.OK(resp, page)
}

func (a *API) CreateJob(resp http.ResponseWriter, req *http.Request) {
	region, tenant := request.Path(req, "region", ""), request.Path(req, "tenant", "")

	job := &Job{}
	if err := ReadEntityWithValidateCtx(req, job); err != nil {
		response.Error(resp, err)
		return
	}
	SetCreatorFromContext(req.Context(), job)
	if err := a.service.ApplyJob(req.Context(), region, tenant, job); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, job)
}

func (a *API) UpdateJob(resp http.ResponseWriter, req *http.Request) {
	// region, tenant, jobname := req.PathParameter("region"), req.PathParameter("tenant"), req.PathParameter("job")
	region, tenant, jobname := request.Path(req, "region", ""),
		request.Path(req, "tenant", ""), request.Path(req, "job", "")
	job := &Job{}
	if err := ReadEntityWithValidateCtx(req, job); err != nil {
		response.Error(resp, err)
		return
	}
	job.Name = jobname
	SetCreatorFromContext(req.Context(), job)
	if err := a.service.ApplyJob(req.Context(), region, tenant, job); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, job)
}

func (a *API) GetJob(resp http.ResponseWriter, req *http.Request) {
	region, tenant, job := request.Path(req, "region", ""),
		request.Path(req, "tenant", ""), request.Path(req, "job", "")
	jobobj, err := a.service.GetJob(req.Context(), region, tenant, job)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, jobobj)
}

func (a *API) DeleteJob(resp http.ResponseWriter, req *http.Request) {
	region, tenant, job := request.Path(req, "region", ""),
		request.Path(req, "tenant", ""), request.Path(req, "job", "")
	if err := a.service.DeleteJob(req.Context(), region, tenant, job); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, "ok")
}

func (a *API) StartJob(resp http.ResponseWriter, req *http.Request) {
	region, tenant, job := request.Path(req, "region", ""),
		request.Path(req, "tenant", ""), request.Path(req, "job", "")
	if err := a.service.SetJobPause(req.Context(), region, tenant, job, false); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, "ok")
}

func (a *API) StopJob(resp http.ResponseWriter, req *http.Request) {
	region, tenant, job := request.Path(req, "region", ""),
		request.Path(req, "tenant", ""), request.Path(req, "job", "")
	if err := a.service.SetJobPause(req.Context(), region, tenant, job, true); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, "ok")
}

type JobVersions = []service.JobVersion

func (a *API) ListJobVersions(resp http.ResponseWriter, req *http.Request) {
	region, tenant, job := request.Path(req, "region", ""),
		request.Path(req, "tenant", ""), request.Path(req, "job", "")
	ctx := req.Context()
	versions, err := a.service.ListJobVersions(ctx, region, tenant, job)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, versions)
}

// jobs pods
type JobPods = service.JobPods

func (a *API) ListJobVersionPods(resp http.ResponseWriter, req *http.Request) {
	region, tenant, job := request.Path(req, "region", ""),
		request.Path(req, "tenant", ""), request.Path(req, "job", "")
	version := request.Path(req, "version", "")

	ctx := req.Context()
	pods, err := a.service.ListJobVersionPods(ctx, region, tenant, job, version)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, pods)
}
