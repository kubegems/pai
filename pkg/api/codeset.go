package api

import "github.com/emicklei/go-restful/v3"

type CodeSet struct {
	Base     `json:",inline"`
	Repo     string `json:"repo"`
	Revision string `json:"revision"` // branch or tag or commit id
	Username string `json:"username"`
	Password string `json:"password"` // password or token
}

func (a *API) ListReginTenantCodeSets(req *restful.Request, resp *restful.Response) {
}

func (a *API) CreateUpdateRegionTenantCodeSet(req *restful.Request, resp *restful.Response) {
}

func (a *API) GetRegionTenantCodeSet(req *restful.Request, resp *restful.Response) {
}

func (a *API) DeleteRegionTenantCodeSet(req *restful.Request, resp *restful.Response) {
}
