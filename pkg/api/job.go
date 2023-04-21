package api

import "github.com/emicklei/go-restful/v3"

type Job struct {
	Base   `json:",inline"`
	Spec   JobSpec     `json:"spec"`
	Status []JobStatus `json:"status"`
}

type JobSpec struct{}

type JobStatus struct {
	Instances []JobInstance `json:"instances"`
}

type JobInstance struct {
	Name string `json:"name"`
}

func (a *API) ListRegionTenantJobs(req *restful.Request, resp *restful.Response) {}

func (a *API) CreateRegionTenantJob(req *restful.Request, resp *restful.Response) {}

func (a *API) GetRegionTenantJob(req *restful.Request, resp *restful.Response) {}

func (a *API) DeleteRegionTenantJob(req *restful.Request, resp *restful.Response) {}

// jobs pods
func (a *API) ListRegionTenantJobPods(req *restful.Request, resp *restful.Response) {}
