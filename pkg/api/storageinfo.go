package api

import (
	"net/http"

	route "kubegems.io/library/rest/api"
	"kubegems.io/library/rest/request"
	"kubegems.io/library/rest/response"
	"kubegems.io/pai/pkg/service"
)

func (a *API) routesStorageInfo() *route.Group {
	return route.NewGroup("/storage-info").Tag("StorageSets Usage").
		AddRoutes(
			route.GET("").Doc("list storageset usage").
				To(a.ListStorageSetUsageInfo).
				Response(service.StorageSetUsageInfo{}),
			route.GET("/{name}").Doc("get storageset objects").
				To(a.ListStorageSetObjects).
				Parameters(route.QueryParameter("readonly", "operation permission").In(true, false)).
				Response([]service.StorageSetObject{}),
			route.GET("/{name}/{object}").Doc("preview storageset object").
				To(a.PreviewStorageSetObject).
				Parameters(route.QueryParameter("readonly", "operation permission").In(true, false)),
			route.PUT("/{name}").Doc("put storageset object").
				To(a.PutStorageSetObject).
				Parameters(route.QueryParameter("readonly", "operation permission").In(true, false)),
			route.DELETE("/{name}").Doc("delete storageset objects").
				To(a.DeleteStorageSetObject).
				Parameters(
					route.QueryParameter("readonly", "operation permission").In(true, false),
					route.BodyParameter("deletes", []service.DeleteStorageSetObjects{}),
				),
		)
}

func (a *API) ListStorageSetUsageInfo(resp http.ResponseWriter, req *http.Request) {
	region := request.Path(req, "region", "")
	tenant := request.Path(req, "tenant", "")
	result, err := a.service.ListStorageSetUsage(req.Context(), region, tenant)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, result)
}

// 列举对象列表
func (a *API) ListStorageSetObjects(resp http.ResponseWriter, req *http.Request) {
	region := request.Path(req, "region", "")
	tenant := request.Path(req, "tenant", "")
	bucket := request.Path(req, "name", "")
	readonly := request.Query(req, "readonly", true)
	result, err := a.service.ListStorageSetObjects(req.Context(), region, tenant, bucket, readonly)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, result)
}

// 预览对象
func (a *API) PreviewStorageSetObject(resp http.ResponseWriter, req *http.Request) {
	region := request.Path(req, "region", "")
	tenant := request.Path(req, "tenant", "")
	bucket := request.Path(req, "name", "")
	object := request.Path(req, "object", "")
	readonly := request.Query(req, "readonly", true)
	data, err := a.service.PreviewStorageSetObject(req.Context(), region, tenant, bucket, object, readonly)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, data)
}

// 上传对象
func (a *API) PutStorageSetObject(resp http.ResponseWriter, req *http.Request) {
	readonly := request.Query(req, "readonly", true)
	if readonly {
		response.Forbidden(resp, "readonly account can not upload object")
		return
	}
	region := request.Path(req, "region", "")
	tenant := request.Path(req, "tenant", "")
	bucket := request.Path(req, "name", "")

	if err := a.service.UploadStorageSetObject(req.Context(), region, tenant, bucket, req); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, nil)

}

// 删除对象
func (a *API) DeleteStorageSetObject(resp http.ResponseWriter, req *http.Request) {
	readonly := request.Query(req, "readonly", true)
	if readonly {
		response.Forbidden(resp, "readonly account can not delete object")
		return
	}
	region := request.Path(req, "region", "")
	tenant := request.Path(req, "tenant", "")
	bucket := request.Path(req, "name", "")
	deletes := make([]service.DeleteStorageSetObjects, 0)
	if err := ReadEntityWithValidateCtx(req, deletes); err != nil {
		response.Error(resp, err)
		return
	}
	if err := a.service.DeleteStorageSetObject(req.Context(), region, tenant, bucket, deletes); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, nil)
}
