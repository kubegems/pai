package api

import (
	"net/http"

	"kubegems.io/library/rest/request"
	"kubegems.io/library/rest/response"
	"kubegems.io/pai/pkg/service"
)

type Queue = service.Queue

func (a *API) ListQueues(resp http.ResponseWriter, req *http.Request) {
	region := request.Path(req, "region", "")
	queues, err := a.service.ListQueues(req.Context(), region)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, SortBase(req, queues))
}

func (a *API) CreateUpdateQueue(resp http.ResponseWriter, req *http.Request) {
	region, name := request.Path(req, "region", ""), request.Path(req, "queue", "")
	queue := &Queue{}
	if err := ReadEntityWithValidateCtx(req, queue); err != nil {
		response.Error(resp, err)
		return
	}
	SetCreatorFromContext(req.Context(), queue)
	if name != "" {
		queue.Name = name
	}
	if err := a.service.ApplyQueue(req.Context(), region, queue); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, queue)
}

func (a *API) GetRegionQueue(resp http.ResponseWriter, req *http.Request) {
	region, name := request.Path(req, "region", ""), request.Path(req, "queue", "")
	queue, err := a.service.GetQueue(req.Context(), region, name)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, queue)
}

func (a *API) DeleteRegionQueue(resp http.ResponseWriter, req *http.Request) {
	region, name := request.Path(req, "region", ""), request.Path(req, "queue", "")
	if err := a.service.DeleteQueue(req.Context(), region, name); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, "ok")
}
