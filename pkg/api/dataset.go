package api

import "github.com/emicklei/go-restful/v3"

type DataSet struct {
	Base `json:",inline"`
	Name string `json:"name"`
}

func (a *API) ListRegionTenantDataSets(req *restful.Request, resp *restful.Response) {}

func (a *API) CreateUpdateRegionTenantDataSet(req *restful.Request, resp *restful.Response) {}

func (a *API) GetRegionTenantDataSet(req *restful.Request, resp *restful.Response) {}

func (a *API) DeleteRegionTenantDataSet(req *restful.Request, resp *restful.Response) {}
