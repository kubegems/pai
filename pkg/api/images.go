package api

import (
	"net/http"

	"kubegems.io/library/rest/request"
	"kubegems.io/library/rest/response"
	"kubegems.io/pai/pkg/service"
)

type Image = service.Image

func (a *API) ListGlobalFrameworks(resp http.ResponseWriter, req *http.Request) {
	list, err := a.service.ListPublicImages(req.Context())
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, list)
}

func (a *API) ListTenantImages(resp http.ResponseWriter, req *http.Request) {
	tenant := request.Path(req, "tenant", "")
	list, err := a.service.ListImages(req.Context(), tenant)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, list)
}

func (a *API) CreateUpdateTenantImage(resp http.ResponseWriter, req *http.Request) {
	tenant := request.Path(req, "tenant", "")
	framework := &Image{}

	if err := request.Body(req, framework); err != nil {
		response.Error(resp, err)
		return
	}
	SetCreatorFromContext(req.Context(), framework)
	if err := a.service.ApplyImages(req.Context(), tenant, framework); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, framework)
}

func (a *API) DeleteTenantImage(resp http.ResponseWriter, req *http.Request) {
	tenant, name := request.Path(req, "tenant", ""), request.Path(req, "name", "")
	if err := a.service.DeleteImages(req.Context(), tenant, name); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, "ok")
}
