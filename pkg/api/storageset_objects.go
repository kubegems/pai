package api

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"kubegems.io/library/rest/request"
	"kubegems.io/pai/pkg/service"
)

func (a *API) GetDataManager(resp http.ResponseWriter, req *http.Request) {
	a.onStorageSet(resp, req, func(ctx context.Context, ss *service.StorageSet) (any, error) {
		action := &service.DataManagerAction{}
		if err := a.service.GetDataManager(req.Context(), ss, action); err != nil {
			return nil, err
		}
		return action, nil
	})
}

func (a *API) UpdateDataManager(resp http.ResponseWriter, req *http.Request) {
	a.onStorageSet(resp, req, func(ctx context.Context, ss *service.StorageSet) (any, error) {
		sd := &service.DataManagerAction{}
		if err := ReadEntityWithValidateCtx(req, sd); err != nil {
			return nil, err
		}
		if err := a.service.UpdateDataManager(req.Context(), ss, sd); err != nil {
			return nil, err
		}
		return nil, nil
	})
}

func (a *API) ListStorageSetUsageInfo(resp http.ResponseWriter, req *http.Request) {
	a.onStorageSet(resp, req, func(ctx context.Context, ss *service.StorageSet) (any, error) {
		return a.service.ListStorageSetUsage(req.Context(), ss)
	})
}

// 列举对象列表
func (a *API) ListStorageSetObjects(resp http.ResponseWriter, req *http.Request) {
	a.onStorageSet(resp, req, func(ctx context.Context, ss *service.StorageSet) (any, error) {
		prefix := request.Query(req, "prefix", "")
		if err := a.service.GetStorageSet(ctx, ss, service.GetStorageSetOptions{}); err != nil {
			return nil, err
		}
		return a.service.ListStorageSetObjects(ctx, ss, prefix)
	})
}

// 预览部分对象

func (a *API) GetPartStorageSetObject(resp http.ResponseWriter, req *http.Request) {
	a.onStorageSet(resp, req, func(ctx context.Context, ss *service.StorageSet) (any, error) {
		object := request.Path(req, "object", "")
		rangeList := strings.SplitN(strings.TrimPrefix(request.Header(req, "Range", ""), "bytes="), "-", 2)
		if len(rangeList) != 2 {
			return nil, errors.New("invalid range header")
		}
		data, err := a.service.PreviewStorageSetObject(req.Context(), ss, object, rangeList[0], rangeList[1])
		if err != nil {
			return nil, err
		}
		defer data.Close()
		resp.WriteHeader(http.StatusPartialContent)
		resp.Header().Set("Content-Disposition", "attachment; filename="+filepath.Base(object))
		_, err = io.Copy(resp, data)
		if err != nil {
			return nil, err
		}
		return nil, nil
	})
}

// 预览对象
func (a *API) PreviewStorageSetObject(resp http.ResponseWriter, req *http.Request) {
	a.onStorageSet(resp, req, func(ctx context.Context, ss *service.StorageSet) (any, error) {
		object := request.Path(req, "object", "")
		start := request.Query(req, "start", "0")
		offset := request.Query(req, "offset", "0")
		data, err := a.service.PreviewStorageSetObject(req.Context(), ss, object, start, offset)
		if err != nil {
			return nil, err
		}
		defer data.Close()
		// it's a  hack to make streaming work with json wrap.
		resp.Header().Set("Content-Type", "application/json")
		resp.WriteHeader(http.StatusOK)
		resp.Write([]byte(`{"data":"`))
		b64enc := base64.NewEncoder(base64.StdEncoding, resp)
		io.Copy(b64enc, data)
		b64enc.Close()
		resp.Write([]byte(`"}`))
		return nil, nil
	})
}

// 移动对象

func (a *API) MoveStorageSetObject(resp http.ResponseWriter, req *http.Request) {
	a.onStorageSet(resp, req, func(ctx context.Context, ss *service.StorageSet) (any, error) {
		mo := &service.MoveObjectInfo{}
		if err := ReadEntityWithValidateCtx(req, mo); err != nil {
			return nil, err
		}

		err := a.service.MoveStorageSetObject(ctx, ss, mo)
		if err != nil {
			return nil, err
		}
		return nil, nil
	})
}

// 下载对象
func (a *API) DownloadStorageSetObject(resp http.ResponseWriter, req *http.Request) {
	a.onStorageSet(resp, req, func(ctx context.Context, ss *service.StorageSet) (any, error) {
		object := request.Path(req, "object", "")
		err := a.service.DownloadStorageSetObject(ctx, ss, object, resp)
		if err != nil {
			return nil, err
		}
		return nil, nil
	})
}

// 上传对象
func (a *API) PutStorageSetObject(resp http.ResponseWriter, req *http.Request) {
	a.onStorageSet(resp, req, func(ctx context.Context, ss *service.StorageSet) (any, error) {
		if err := a.service.UploadStorageSetObject(ctx, ss, req); err != nil {
			return nil, err
		}
		return "ok", nil
	})
}

// 删除对象
func (a *API) DeleteStorageSetObject(resp http.ResponseWriter, req *http.Request) {
	a.onStorageSet(resp, req, func(ctx context.Context, ss *service.StorageSet) (any, error) {
		deletes := []service.DeleteStorageSetObjects{
			{
				Path:      request.Query(req, "path", ""),
				Recursive: request.Query(req, "recursive", false),
			},
		}
		if err := a.service.DeleteStorageSetObject(req.Context(), ss, deletes); err != nil {
			return nil, err
		}
		return "ok", nil
	})
}
