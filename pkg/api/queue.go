package api

import (
	"github.com/emicklei/go-restful/v3"
	"kubegems.io/kubegems/pkg/utils/httputil/response"
	"kubegems.io/pai/pkg/service"
)

type Queue = service.Queue

func (a *API) ListQueues(req *restful.Request, resp *restful.Response) {
	region := req.PathParameter("region")
	queues, err := a.service.ListQueues(req.Request.Context(), region)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, queues)
}

func (a *API) CreateUpdateQueue(req *restful.Request, resp *restful.Response) {
	region, name := req.PathParameter("region"), req.PathParameter("queue")
	queue := &Queue{}
	if err := ReadEntityWithValidateCtx(req, queue); err != nil {
		response.Error(resp, err)
		return
	}
	SetCreatorFromContext(req.Request.Context(), queue)
	if name != "" {
		queue.Name = name
	}
	if err := a.service.ApplyQueue(req.Request.Context(), region, queue.Name, queue); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, queue)
}

func (a *API) GetRegionQueue(req *restful.Request, resp *restful.Response) {
	region, name := req.PathParameter("region"), req.PathParameter("queue")
	queue, err := a.service.GetQueue(req.Request.Context(), region, name)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, queue)
}

func (a *API) DeleteRegionQueue(req *restful.Request, resp *restful.Response) {
	region, name := req.PathParameter("region"), req.PathParameter("queue")
	if err := a.service.DeleteQueue(req.Request.Context(), region, name); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, "ok")
}
