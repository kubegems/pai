package api

import (
	"net/http"

	"kubegems.io/library/rest/request"
	"kubegems.io/library/rest/response"
	"kubegems.io/pai/pkg/service"
)

type Priority = service.Priority

func (a *API) ListPriority(resp http.ResponseWriter, req *http.Request) {
	region := request.Path(req, "region", "")
	prioritys, err := a.service.ListPriority(req.Context(), region)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, SortBase(req, prioritys))
}

func (a *API) CreateUpdatePriority(resp http.ResponseWriter, req *http.Request) {
	region, name := request.Path(req, "region", ""), request.Path(req, "priority", "")
	priority := &Priority{}
	if err := ReadEntityWithValidateCtx(req, priority); err != nil {
		response.Error(resp, err)
		return
	}
	if name != "" {
		priority.Name = name
	}
	if err := a.service.ApplyPriority(req.Context(), region, priority); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, priority)
}

func (a *API) GetRegionPriority(resp http.ResponseWriter, req *http.Request) {
	region, name := request.Path(req, "region", ""), request.Path(req, "priority", "")
	priority, err := a.service.GetPriority(req.Context(), region, name)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, priority)
}

func (a *API) DeleteRegionPriority(resp http.ResponseWriter, req *http.Request) {
	region, name := request.Path(req, "region", ""), request.Path(req, "priority", "")
	if err := a.service.DeletePriority(req.Context(), region, name); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, "ok")
}
