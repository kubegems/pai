package api

import (
	"net/http"

	route "kubegems.io/library/rest/api"
	"kubegems.io/library/rest/request"
	"kubegems.io/library/rest/response"
	"kubegems.io/pai/pkg/service"
)

type StorageSetUsageInfo = service.StorageSetUsageInfo

func (a *API) routesStorageInfo() *route.Group {
	return route.NewGroup("/storage-info").Tag("StorageSets Usage").
		AddRoutes(
			route.GET("").Doc("list storageset usage").
				To(a.ListStorageSetUsageInfo).
				Response(StorageSetUsageInfo{}),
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
		response.Forbidden(resp, "readonly account can not upload")
		return
	}
	region := request.Path(req, "region", "")
	tenant := request.Path(req, "tenant", "")
	bucket := request.Path(req, "name", "")
	object := request.Path(req, "object", "")

	if err := a.service.UploadStorageSetObject(req.Context(), region, tenant, bucket, object, req); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, nil)

}

// 删除对象
func (a *API) DeleteStorageSetObject(resp http.ResponseWriter, req *http.Request) {

}
