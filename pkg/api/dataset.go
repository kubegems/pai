package api

import (
	"time"

	"github.com/emicklei/go-restful/v3"
	"k8s.io/apimachinery/pkg/labels"
	"kubegems.io/kubegems/pkg/utils/httputil/request"
	"kubegems.io/kubegems/pkg/utils/httputil/response"
	"kubegems.io/pai/pkg/service"
)

type DataSet = service.DataSet

func (a *API) ListRegionTenantDataSets(req *restful.Request, resp *restful.Response) {
	region, tenant := req.PathParameter("region"), req.PathParameter("tenant")
	labelSelector := request.Query(req.Request, "label-selector", labels.Everything().String())
	labelssel, err := labels.Parse(labelSelector)
	if err != nil {
		response.Error(resp, err)
		return
	}

	list, err := a.service.ListDatasets(req.Request.Context(), region, tenant,labelssel)
	if err != nil {
		response.Error(resp, err)
		return
	}
	paged := response.PageFromRequest(req.Request, list,
		func(item DataSet) string { return item.Name },
		func(item DataSet) time.Time { return item.UpdatedAt })
	response.OK(resp, paged)
}

func (a *API) CreateRegionTenantDataSet(req *restful.Request, resp *restful.Response) {
	region, tenant := req.PathParameter("region"), req.PathParameter("tenant")
	dataset := &DataSet{}
	if err := ReadEntityWithValidateCtx(req, dataset); err != nil {
		response.Error(resp, err)
		return
	}
	SetCreatorFromContext(req.Request.Context(), dataset)
	if err := a.service.CreateDataset(req.Request.Context(), region, tenant, dataset); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, dataset)
}

func (a *API) UpdateRegionTenantDataSet(req *restful.Request, resp *restful.Response) {
	region, tenant := req.PathParameter("region"), req.PathParameter("tenant")
	dataset := &DataSet{}
	if err := ReadEntityWithValidateCtx(req, dataset); err != nil {
		response.Error(resp, err)
		return
	}
	SetCreatorFromContext(req.Request.Context(), dataset)
	if err := a.service.UpdateDataset(req.Request.Context(), region, tenant, dataset); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, dataset)
}

func (a *API) GetRegionTenantDataSet(req *restful.Request, resp *restful.Response) {
	region, tenant, name := req.PathParameter("region"), req.PathParameter("tenant"), req.PathParameter("dataset")
	dataset, err := a.service.GetDataset(req.Request.Context(), region, tenant, name)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, dataset)
}

func (a *API) DeleteRegionTenantDataSet(req *restful.Request, resp *restful.Response) {
	region, tenant, name := req.PathParameter("region"), req.PathParameter("tenant"), req.PathParameter("dataset")
	if err := a.service.DeleteDataset(req.Request.Context(), region, tenant, name); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, nil)
}
