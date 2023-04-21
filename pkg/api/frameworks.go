package api

import "github.com/emicklei/go-restful/v3"

type Framework struct {
	Base  `json:",inline"`
	Image string   `json:"image,omitempty"`
	Desc  string   `json:"desc,omitempty"`
	Tags  []string `json:"tags,omitempty"`
}

// global images
func (a *API) ListGlobalFrameworks(req *restful.Request, resp *restful.Response) {
}

func (a *API) CreateUpdateGlobalFramework(req *restful.Request, resp *restful.Response) {
}

func (a *API) DeleteGlobalFramework(req *restful.Request, resp *restful.Response) {
}

// tenant images
func (a *API) ListTenantFrameworks(req *restful.Request, resp *restful.Response) {
}

func (a *API) CreateUpdateTenantFramework(req *restful.Request, resp *restful.Response) {
}

func (a *API) DeleteTenantFramework(req *restful.Request, resp *restful.Response) {
}
