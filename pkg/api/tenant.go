package api

import (
	"github.com/emicklei/go-restful/v3"
)

type Tenant struct {
	Base `json:",inline"`
}

func (a *API) ListTenants(req *restful.Request, resp *restful.Response) {
}

func (a *API) CreateTenant(req *restful.Request, resp *restful.Response) {
}

func (a *API) GetTenant(req *restful.Request, resp *restful.Response) {
}

func (a *API) DeleteTenant(req *restful.Request, resp *restful.Response) {
}
