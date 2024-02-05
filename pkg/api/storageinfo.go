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
	result, err := a.service.ListStorageSetObjects(req.Context(), region, tenant, bucket)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, result)
}

// 预览对象
func (a *API) CatStorageSetObject(resp http.ResponseWriter, req *http.Request) {

}

// 上传对象
func (a *API) PutStorageSetObject(resp http.ResponseWriter, req *http.Request) {

}

// 删除对象
func (a *API) DeleteStorageSetObject(resp http.ResponseWriter, req *http.Request) {

}
