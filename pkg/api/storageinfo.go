package api

import (
	"encoding/base64"
	"io"
	"net/http"

	"kubegems.io/library/rest/request"
	"kubegems.io/library/rest/response"
	"kubegems.io/pai/pkg/service"
)

func (a *API) GetDataManager(resp http.ResponseWriter, req *http.Request) {
	region := request.Path(req, "region", "")
	tenant := request.Path(req, "tenant", "")
	kind := request.Path(req, "kind", "")
	name := request.Path(req, "name", "")
	action := &service.DataManagerAction{}
	err := a.service.GetDataManager(req.Context(), region, tenant, kind, name, action)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, *action)
}

func (a *API) UpdateDataManager(resp http.ResponseWriter, req *http.Request) {
	region := request.Path(req, "region", "")
	tenant := request.Path(req, "tenant", "")
	kind := request.Path(req, "kind", "")
	name := request.Path(req, "name", "")
	ss := &service.DataManagerAction{}
	if req.Method == http.MethodPost {
		if err := ReadEntityWithValidateCtx(req, ss); err != nil {
			response.Error(resp, err)
			return
		}
	}
	err := a.service.UpdateDataManager(req.Context(), region, tenant, kind, name, ss)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, nil)
}

func (a *API) ListStorageSetUsageInfo(resp http.ResponseWriter, req *http.Request) {
	region := request.Path(req, "region", "")
	tenant := request.Path(req, "tenant", "")
	kind := request.Path(req, "kind", "")
	name := request.Path(req, "name", "")
	result, err := a.service.ListStorageSetUsage(req.Context(), region, tenant, kind, name)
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
	prefix := request.Query(req, "prefix", "")
	kind := request.Path(req, "kind", "")
	readonly := request.Query(req, "readonly", true)
	result, err := a.service.ListStorageSetObjects(req.Context(), region, tenant, kind, bucket, prefix, readonly)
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
	kind := request.Path(req, "kind", "")
	object := request.Path(req, "object", "")
	readonly := request.Query(req, "readonly", true)
	data, err := a.service.PreviewStorageSetObject(req.Context(), region, tenant, kind, bucket, object, readonly)
	if err != nil {
		response.Error(resp, err)
		return
	}
	defer data.Close()

	// it's a  hack to make streaming work with json wrap.
	resp.Header().Set("Content-Type", "application/json")
	resp.WriteHeader(http.StatusOK)
	resp.Write([]byte(`{"data":"`))
	io.Copy(base64.NewEncoder(base64.StdEncoding, resp), data)
	resp.Write([]byte(`"}`))
}

// 下载对象
func (a *API) DownloadStorageSetObject(resp http.ResponseWriter, req *http.Request) {
	region := request.Path(req, "region", "")
	tenant := request.Path(req, "tenant", "")
	bucket := request.Path(req, "name", "")
	kind := request.Path(req, "kind", "")
	object := request.Path(req, "object", "")
	readonly := request.Query(req, "readonly", true)
	err := a.service.DownloadStorageSetObject(req.Context(), region, tenant, kind, bucket, object, readonly, resp)
	if err != nil {
		response.Error(resp, err)
		return
	}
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
	kind := request.Path(req, "kind", "")

	if err := a.service.UploadStorageSetObject(req.Context(), region, tenant, kind, bucket, req); err != nil {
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
	kind := request.Path(req, "kind", "")
	path := request.Query(req, "path", "")
	recursive := request.Query(req, "recursive", false)
	deletes := []service.DeleteStorageSetObjects{
		{
			Path:      path,
			Recursive: recursive,
		},
	}
	if err := a.service.DeleteStorageSetObject(req.Context(), region, tenant, kind, bucket, deletes); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, nil)
}
