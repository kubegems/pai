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
	"fmt"
	"net/http"
	"strings"
	"time"

	"kubegems.io/pai/pkg/apis/pai"
	"kubegems.io/pai/pkg/apis/pai/v1beta1"
	"kubegems.io/pai/pkg/service"
	"xiaoshiai.cn/common/rest/api"
	route "xiaoshiai.cn/common/rest/api"
)

const AdminTenantName = "default"

func (a *API) ListStorageSetJobs(resp http.ResponseWriter, req *http.Request) {
	// when tenant is empty, it's admin list,show only tenant(default)
	region, tenant := api.Path(req, "region", AdminTenantName), api.Path(req, "tenant", "")
	creator := api.Query(req, "creator", "")
	storagestNames := api.Query(req, "storageset-names", []string{})
	// backward compatible
	if storagestName := api.Query(req, "storageset-name", ""); storagestName != "" {
		storagestNames = append(storagestNames, storagestName)
	}
	excludes := api.Query(req, "exclude-kinds", []string{})
	kinds := api.Query(req, "storageset-kinds", []string{
		pai.LabelStorageSetKindDataSet,
		pai.LabelStorageSetKindModelSet,
		pai.LabelStorageSetKindWorkspace,
	})
	ctx := req.Context()
	downloaders, err := a.service.ListStorageSetDownloaders(ctx, region, service.ListDownloaderOptions{
		StorageSetNames: storagestNames, StorageSetKinds: kinds, Tenant: tenant, ExcludeKinds: excludes,
	})
	if err != nil {
		api.Error(resp, err)
		return
	}
	listopts := api.GetListOptions(req)
	namefunc := func(item service.Downloader) string { return item.Name }
	timefunc := func(item service.Downloader) time.Time { return item.CreateTimestamp.Time }
	pickfunc := func(item service.Downloader) bool {
		if creator != "" && item.Creator != creator {
			return false
		}
		return listopts.Search == "" || strings.Contains(item.StorageSetName, listopts.Search)
	}
	paged := PageFrom(downloaders, listopts.Page, listopts.Size,
		pickfunc,
		api.SortByFunc(listopts.Sort, namefunc, timefunc))
	api.Success(resp, paged)
}

type StorageSetJobCommand struct {
	StorageSetName string `json:"storageSetName"`
	JobName        string `json:"jobName"`
}

func (a *API) ControlStorageSetJob(resp http.ResponseWriter, req *http.Request) {
	a.onDownloader(resp, req, func(ctx context.Context, d service.Downloader) (any, error) {
		err := a.service.ControlStorageSetDownloader(ctx, d.Region, d.Tenant, service.StorageSetDownloaderCmd{
			StorageSetKind: d.StorageSetKind,
			StorageSetName: d.StorageSetName,
			Name:           d.Name,
			Action:         service.StorageSetDownloaderCmdAction(api.Path(req, "action", "")),
		})
		if err != nil {
			return nil, err
		}
		return "ok", nil
	})
}

func (a *API) ApplyStorageSetDownloader(resp http.ResponseWriter, req *http.Request) {
	a.onDownloader(resp, req, func(ctx context.Context, d service.Downloader) (any, error) {
		newdownloader := &service.Downloader{}
		if err := api.Body(req, &newdownloader); err != nil {
			return nil, err
		}
		if d.Name != "" {
			if d.Name != newdownloader.Name {
				return nil, fmt.Errorf("name in body must be same as name in path")
			}
			newdownloader.Name = d.Name
		}
		newdownloader.Region, newdownloader.Tenant = d.Region, d.Tenant
		if err := a.service.ApplyStorageSetDownloader(ctx, d.Region, d.Tenant, *newdownloader); err != nil {
			return nil, err
		}
		return "ok", nil
	})
}

func (a *API) DeleteStorageSetDownloader(resp http.ResponseWriter, req *http.Request) {
	a.onDownloader(resp, req, func(ctx context.Context, d service.Downloader) (any, error) {
		if err := a.service.RemoveStorageSetDownloader(ctx, d.Region, d.Tenant, d); err != nil {
			return nil, err
		}
		return "ok", nil
	})
}

type StorageSetJob = service.Downloader

func (a *API) onDownloader(
	resp http.ResponseWriter, req *http.Request,
	fn func(ctx context.Context, d service.Downloader) (any, error),
) {
	a.onStorageSet(resp, req, func(ctx context.Context, ss *service.StorageSet) (any, error) {
		// job may be empty on newly creation
		downloaderName := api.Path(req, "job", "")
		down := service.Downloader{
			StorageDownloaderState: v1beta1.StorageDownloaderState{
				StorageDownloader: v1beta1.StorageDownloader{
					Name: downloaderName,
				},
			},
			StorageSetName: ss.Name,
			StorageSetKind: ss.Kind,
			Tenant:         ss.Tenant,
			Region:         ss.Region,
		}
		return fn(req.Context(), down)
	})
}

func (a *API) routeStoragesetJobs() api.Group {
	return route.NewGroup("/storageset-jobs").Tag("StorageSetJob").
		Route(
			route.GET("").Doc("list storageset-jobs").
				To(a.ListStorageSetJobs).
				Param(pagesParams...).
				Param(
					route.QueryParam("storageset-kinds", "filter by storageset kind").In("dataset", "modelset", "workspace"),
					route.QueryParam("exclude-kinds", "filter out job kind,split by ','. example: Default,Modelx"),
					route.QueryParam("storageset-names", "filter by storageset names,split by ','"),
				).
				Response([]StorageSetJob{}),
			route.POST("/{kind}/{name}*@{job}:{action}").Doc("storageset-job control").
				To(a.ControlStorageSetJob).
				Param(
					route.PathParam("name", "storageset-job name"),
					route.PathParam("action", "storageset-job action").In("restart", "stop", "start"),
					route.BodyParam("body", StorageSetJobCommand{}),
				),
			route.POST("/{kind}/{name}*").Doc("add storageset jobs").
				To(a.ApplyStorageSetDownloader).
				Param(
					route.PathParam("kind", "storageset kind").In("dataset", "modelset", "workspace"),
					route.PathParam("name", "storageset name"),
					route.BodyParam("body", StorageSetJob{}),
				),
			route.PUT("/{kind}/{name}*@{job}").Doc("add storageset jobs").
				To(a.ApplyStorageSetDownloader).
				Param(
					route.PathParam("kind", "storageset kind").In("dataset", "modelset", "workspace"),
					route.PathParam("name", "storageset name"),
					route.BodyParam("body", StorageSetJob{}),
				),
			route.DELETE("/{kind}/{name}*@{job}").Doc("remove storageset jobs").
				To(a.DeleteStorageSetDownloader).
				Param(
					route.PathParam("kind", "storageset kind").In("dataset", "modelset", "workspace"),
					route.PathParam("name", "storageset-job name"),
				),
		)
}
