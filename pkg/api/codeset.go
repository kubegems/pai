package api

import (
	"time"

	"github.com/emicklei/go-restful/v3"
	"k8s.io/apimachinery/pkg/labels"
	"kubegems.io/kubegems/pkg/utils/httputil/request"
	"kubegems.io/kubegems/pkg/utils/httputil/response"
	"kubegems.io/pai/pkg/service"
)

type CodeSet = service.CodeSet

func (a *API) ListReginTenantCodeSets(req *restful.Request, resp *restful.Response) {
	region, tentant := req.PathParameter("region"), req.PathParameter("tenant")
	labelSelector := request.Query(req.Request, "label-selector", labels.Everything().String())
	labelssel, err := labels.Parse(labelSelector)
	if err != nil {
		response.Error(resp, err)
		return
	}

	list, err := a.service.ListCodesets(req.Request.Context(), region, tentant, labelssel)
	if err != nil {
		response.Error(resp, err)
		return
	}
	paged := response.PageFromRequest(req.Request, list,
		func(item CodeSet) string { return item.Name },
		func(item CodeSet) time.Time { return item.UpdatedAt })
	response.OK(resp, paged)
}

func (a *API) CreateRegionTenantCodeSet(req *restful.Request, resp *restful.Response) {
	region, tentant := req.PathParameter("region"), req.PathParameter("tenant")
	codeset := &CodeSet{}
	if err := req.ReadEntity(codeset); err != nil {
		response.Error(resp, err)
		return
	}
	SetCreatorFromContext(req.Request.Context(), codeset)
	if err := a.service.CreateCodeset(req.Request.Context(), region, tentant, codeset); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, codeset)
}

func (a *API) UpdateRegionTenantCodeSet(req *restful.Request, resp *restful.Response) {
	region, tentant := req.PathParameter("region"), req.PathParameter("tenant")
	codeset := &CodeSet{}
	if err := ReadEntityWithValidateCtx(req, codeset); err != nil {
		response.Error(resp, err)
		return
	}
	if err := a.service.UpdateCodeset(req.Request.Context(), region, tentant, codeset); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, codeset)
}

func (a *API) GetRegionTenantCodeSet(req *restful.Request, resp *restful.Response) {
	region, tentant, name := req.PathParameter("region"), req.PathParameter("tenant"), req.PathParameter("codeset")
	codeset, err := a.service.GetCodeset(req.Request.Context(), region, tentant, name)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, codeset)
}

func (a *API) DeleteRegionTenantCodeSet(req *restful.Request, resp *restful.Response) {
	regin, tenant, name := req.PathParameter("region"), req.PathParameter("tenant"), req.PathParameter("codeset")
	if err := a.service.DeleteCodeset(req.Request.Context(), regin, tenant, name); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, nil)
}
