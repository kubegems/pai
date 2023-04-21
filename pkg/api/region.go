package api

import (
	"github.com/emicklei/go-restful/v3"
)

type Region struct {
	Name     string `json:"name"`
	GPUCount int    `json:"gpuCount"`
	Nodes    []Node `json:"nodes"`
}

type Node struct {
	HostName string  `json:"hostName"`
	Phase    string  `json:"phase"`
	Usgae    []Usage `json:"usage"`
}

type Usage struct {
	Base   `json:",inline"`
	Total  int    `json:"total"`
	Used   int    `json:"used"`
	Status string `json:"status"`
}

func (a *API) ListRegions(req *restful.Request, resp *restful.Response) {
}

func (a *API) CreateRegion(req *restful.Request, resp *restful.Response) {
}

// region enabled for tenant
func (a *API) ListRegionTenants(req *restful.Request, resp *restful.Response) {}

func (a *API) CreateRegionTenant(req *restful.Request, resp *restful.Response) {}

func (a *API) GetRegionTenant(req *restful.Request, resp *restful.Response) {}

func (a *API) DeleteRegionTenant(req *restful.Request, resp *restful.Response) {}
