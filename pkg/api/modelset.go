package api

import "github.com/emicklei/go-restful/v3"

type ModelSet struct {
	Base `json:",inline"`
}

func (a *API) ListRegionTenantModelSets(req *restful.Request, resp *restful.Response) {}

func (a *API) CreateUpdateRegionTenantModelSet(req *restful.Request, resp *restful.Response) {}

func (a *API) GetRegionTenantModelSet(req *restful.Request, resp *restful.Response) {}

func (a *API) DeleteRegionTenantModelSet(req *restful.Request, resp *restful.Response) {}
