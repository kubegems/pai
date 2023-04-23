package api

import "github.com/emicklei/go-restful/v3"

func (a *API) ListRegionTenantJobs(req *restful.Request, resp *restful.Response) {}

func (a *API) CreateRegionTenantJob(req *restful.Request, resp *restful.Response) {}

func (a *API) GetRegionTenantJob(req *restful.Request, resp *restful.Response) {}

func (a *API) DeleteRegionTenantJob(req *restful.Request, resp *restful.Response) {}

// jobs pods
func (a *API) ListRegionTenantJobPods(req *restful.Request, resp *restful.Response) {}

type Job struct {
	Name   string    `json:"name,omitempty"`
	Roles  []JobRole `json:"roles,omitempty"`
	Status string    `json:"status,omitempty"`
}

type DataSet struct {
	Kind       string `json:"kind,omitempty"`       // 数据卷类型， 输入/输出/code
	Name       string `json:"name,omitempty"`       // 数据卷名字
	TargetPath string `json:"targetPath,omitempty"` // 挂载路径
}

type JobRole struct {
	Name         string            `json:"name,omitempty"`
	Image        string            `json:"image,omitempty"`
	SKU          map[string]string `json:"sku,omitempty"`
	Command      []string          `json:"command,omitempty"`
	NodeSelector map[string]string `json:"nodeSelector,omitempty"`
	DataSets     []DataSet         `json:"datasets,omitempty"`
}
