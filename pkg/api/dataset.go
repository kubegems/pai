package api

import (
	"github.com/emicklei/go-restful/v3"
	"kubegems.io/kubegems/pkg/utils/httputil/request"
	"kubegems.io/kubegems/pkg/utils/httputil/response"
	"kubegems.io/pai/pkg/service"
)

type DataSet = service.DataSet

func (a *API) ListRegionTenantDataSets(req *restful.Request, resp *restful.Response) {
	region, tenant := req.PathParameter("region"), req.PathParameter("tenant")
	opts := request.GetListOptions(req.Request)
	list, total, err := a.service.ListDatasets(req.Request.Context(), region, tenant, opts)
	if err != nil {
		response.Error(resp, err)
		return
	}
	v := response.Page[DataSet]{
		Total: int64(total),
		List:  list,
		Page:  int64(opts.Page),
		Size:  int64(opts.Size),
	}
	response.OK(resp, v)
}

func (a *API) CreateRegionTenantDataSet(req *restful.Request, resp *restful.Response) {
	region, tenant := req.PathParameter("region"), req.PathParameter("tenant")
	dataset := &DataSet{}
	if err := ReadEntityWithValidateCtx(req, dataset); err != nil {
		response.Error(resp, err)
		return
	}
	if err := a.service.CreateDataset(req.Request.Context(), region, tenant, dataset); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, dataset)
}

func (a *API) CreateUpdateRegionTenantDataSet(req *restful.Request, resp *restful.Response) {
	region, tenant := req.PathParameter("region"), req.PathParameter("tenant")
	dataset := &DataSet{}
	if err := ReadEntityWithValidateCtx(req, dataset); err != nil {
		response.Error(resp, err)
		return
	}
	if err := a.service.ApplyDataset(req.Request.Context(), region, tenant, dataset); err != nil {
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
