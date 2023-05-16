package api

import (
	"github.com/emicklei/go-restful/v3"
	"kubegems.io/kubegems/pkg/utils/httputil/response"
	"kubegems.io/pai/pkg/service"
)

type (
	Region           = service.Region
	RegionWithDetail = service.RegionWithDetail
)

func (a *API) ListRegions(req *restful.Request, resp *restful.Response) {
	regions, err := a.service.ListRegions(req.Request.Context())
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, regions)
}

func (a *API) CreateRegion(req *restful.Request, resp *restful.Response) {
	region := &Region{}
	if err := ReadEntityWithValidate(req, region); err != nil {
		response.Error(resp, err)
		return
	}
	SetCreatorFromContext(req.Request.Context(), region)
	if err := a.service.CreateRegion(req.Request.Context(), region); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, region)
}

func (a *API) GetRegion(req *restful.Request, resp *restful.Response) {
	name := req.PathParameter("region")
	region, err := a.service.GetRegionWithDetails(req.Request.Context(), name)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, region)
}
