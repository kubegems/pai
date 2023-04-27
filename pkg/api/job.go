package api

import (
	"github.com/emicklei/go-restful/v3"
	"kubegems.io/kubegems/pkg/utils/httputil/response"
	"kubegems.io/pai/pkg/service"
)

type Job = service.Job

func (a *API) ListRegionTenantJobs(req *restful.Request, resp *restful.Response) {
	region, tenant := req.PathParameter("region"), req.PathParameter("tenant")
	jobtype := req.QueryParameter("type")

	jobs, err := a.service.ListJobs(req.Request.Context(), region, tenant, jobtype)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, jobs)
}

func (a *API) CreateRegionTenantJob(req *restful.Request, resp *restful.Response) {
	region, tenant := req.PathParameter("region"), req.PathParameter("tenant")
	job := &Job{}
	if err := ReadEntityWithValidate(req, job); err != nil {
		response.Error(resp, err)
		return
	}
	if err := a.service.CreateJob(req.Request.Context(), region, tenant, job); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, job)
}

func (a *API) GetRegionTenantJob(req *restful.Request, resp *restful.Response) {
	region, tenant, job := req.PathParameter("region"), req.PathParameter("tenant"), req.PathParameter("job")
	_, _, _ = region, tenant, job
}

func (a *API) DeleteRegionTenantJob(req *restful.Request, resp *restful.Response) {
	region, tenant, job := req.PathParameter("region"), req.PathParameter("tenant"), req.PathParameter("job")
	_, _, _ = region, tenant, job
}

func (a *API) StartRegionTenantJob(req *restful.Request, resp *restful.Response) {
	region, tenant, job := req.PathParameter("region"), req.PathParameter("tenant"), req.PathParameter("job")
	_, _, _ = region, tenant, job
}

// jobs pods
func (a *API) ListRegionTenantJobPods(req *restful.Request, resp *restful.Response) {}
