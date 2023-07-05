package api

import (
	"net/http"

	"kubegems.io/library/rest/request"
	"kubegems.io/library/rest/response"
	"kubegems.io/pai/pkg/service"
)

type Summary = service.ResourcesSummary

type ResourceSummary = service.ResourceSummary

func (a *API) Summary(resp http.ResponseWriter, req *http.Request) {
	region, tenant := request.Path(req, "region", ""), request.Path(req, "tenant", "")
	ctx := req.Context()
	resources, err := a.service.Summary(ctx, region, tenant)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, resources)
}

func (a *API) SummaryResource(resp http.ResponseWriter, req *http.Request) {
	region, tenant, resource := request.Path(req, "region", ""),
		request.Path(req, "tenant", ""), request.Path(req, "resource", "")
	ctx := req.Context()
	if resource == "gpu" { // compatibility
		resource = "nvidia.com/gpu"
	}
	resources, err := a.service.SummaryResource(ctx, region, tenant, resource)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, resources)
}
