package api

import "github.com/emicklei/go-restful/v3"

type Queue struct {
	Base `json:",inline"`
}

func (a *API) ListRegionQueues(req *restful.Request, resp *restful.Response) {}

func (a *API) CreateRegionQueue(req *restful.Request, resp *restful.Response) {}

func (a *API) GetRegionQueue(req *restful.Request, resp *restful.Response) {}

func (a *API) DeleteRegionQueue(req *restful.Request, resp *restful.Response) {}

func (a *API) UpdateRegionQueue(req *restful.Request, resp *restful.Response) {}
