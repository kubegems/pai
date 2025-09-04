// Copyright 2025 The Kubegems Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package api

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"path/filepath"

	"kubegems.io/pai/pkg/service"
	"xiaoshiai.cn/common/rest/api"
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
		prefix := api.Query(req, "prefix", "")
		if err := a.service.GetStorageSet(ctx, ss, service.GetStorageSetOptions{}); err != nil {
			return nil, err
		}
		return a.service.ListStorageSetObjects(ctx, ss, prefix)
	})
}

// 预览部分对象

func (a *API) GetPartStorageSetObject(resp http.ResponseWriter, req *http.Request) {
	a.onStorageSet(resp, req, func(ctx context.Context, ss *service.StorageSet) (any, error) {
		object := api.Path(req, "object", "")
		data, err := a.service.PreviewStorageSetObject(req.Context(), ss, object, api.Header(req, "Range", ""))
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
		object := api.Path(req, "object", "")
		data, err := a.service.PreviewStorageSetObject(req.Context(), ss, object, "")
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
		object := api.Path(req, "object", "")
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
				Path:      api.Query(req, "path", ""),
				Recursive: api.Query(req, "recursive", false),
			},
		}
		if err := a.service.DeleteStorageSetObject(req.Context(), ss, deletes); err != nil {
			return nil, err
		}
		return "ok", nil
	})
}
