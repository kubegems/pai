package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"kubegems.io/library/rest/request"
	"kubegems.io/library/rest/response"
	"kubegems.io/pai/pkg/apis/pai"
	"kubegems.io/pai/pkg/apis/pai/v1beta1"
	"kubegems.io/pai/pkg/service"
)

func (a *API) ReCacheStorageSet(resp http.ResponseWriter, req *http.Request, kind service.StorageSetKind) {
	region, tenant, name := request.Path(req, "region", ""),
		request.Path(req, "tenant", ""), request.Path(req, string(kind), "")
	ss := &service.StorageSet{}
	ss.Region, ss.Tenant, ss.Name, ss.Kind = region, tenant, name, kind
	if err := a.service.RefreshStorageSetDownloaders(req.Context(), region, tenant, name, string(kind)); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, "ok")
}

func (a *API) ListStorageSetJobs(resp http.ResponseWriter, req *http.Request) {
	region, tenant := request.Path(req, "region", ""), request.Path(req, "tenant", "")
	creator := request.Query(req, "creator", "")
	excludes := request.Query(req, "exclude-kinds", []string{})
	kinds := request.Query(req, "storageset-kinds", []string{
		pai.LabelStorageSetKindDataSet,
		pai.LabelStorageSetKindModelSet,
	})
	ctx := req.Context()
	downloaders, err := a.service.ListStorageSetDownloaders(ctx, region, service.ListDownloaderOptions{
		StorageSetName:  request.Query(req, "storageset-name", ""),
		StorageSetKinds: kinds,
		Tenant:          tenant,
		ExcludeKinds:    excludes,
	})
	if err != nil {
		response.Error(resp, err)
		return
	}
	listopts := request.GetListOptions(req)
	namefunc := func(item service.Downloader) string { return item.Name }
	timefunc := func(item service.Downloader) time.Time { return item.CreateTimestamp.Time }
	pickfunc := func(item service.Downloader) bool {
		if creator != "" && item.Creator != creator {
			return false
		}
		return listopts.Search == "" || strings.Contains(item.StorageSetName, listopts.Search)
	}
	paged := response.PageFrom(downloaders, listopts.Page, listopts.Size,
		pickfunc,
		response.SortByFunc(listopts.Sort, namefunc, timefunc))
	response.OK(resp, paged)
}

type StorageSetJobCommand struct {
	StorageSetName string `json:"storageSetName"`
	JobName        string `json:"jobName"`
}

func (a *API) ControlStorageSetJob(resp http.ResponseWriter, req *http.Request) {
	action := request.Path(req, "action", "")
	a.onDownloader(resp, req, true, func(ctx context.Context, d service.Downloader) {
		err := a.service.ControlStorageSetDownloader(ctx, d.Region, d.Tenant, service.StorageSetDownloaderCmd{
			StorageSetKind: d.StorageSetKind,
			StorageSetName: d.StorageSetName,
			Name:           d.Name,
			Action:         service.StorageSetDownloaderCmdAction(action),
		})
		if err != nil {
			response.Error(resp, err)
			return
		}
		response.OK(resp, "ok")
	})
}

func (a *API) ApplyStorageSetDownloader(resp http.ResponseWriter, req *http.Request) {
	a.onDownloader(resp, req, true, func(ctx context.Context, d service.Downloader) {
		if err := a.service.ApplyStorageSetDownloader(ctx, d.Region, d.Tenant, d); err != nil {
			response.Error(resp, err)
			return
		}
		response.OK(resp, "ok")
	})
}

func (a *API) DeleteStorageSetDownloader(resp http.ResponseWriter, req *http.Request) {
	a.onDownloader(resp, req, false, func(ctx context.Context, d service.Downloader) {
		if err := a.service.RemoveStorageSetDownloader(ctx, d.Region, d.Tenant, d); err != nil {
			response.Error(resp, err)
			return
		}
		response.OK(resp, "ok")
	})
}

type StorageSetJob = service.Downloader

func (a *API) onDownloader(resp http.ResponseWriter, req *http.Request, readbody bool,
	fn func(ctx context.Context, d service.Downloader),
) {
	kind := service.StorageSetKind(request.Path(req, "kind", ""))
	region, tenant := request.Path(req, "region", ""), request.Path(req, "tenant", "")
	ssname := request.Path(req, "name", "")
	downloaderName := request.Path(req, "job", "")
	storageDownloader := v1beta1.StorageDownloader{}
	if readbody {
		if err := request.Body(req, &storageDownloader); err != nil {
			response.Error(resp, err)
			return
		}
	}
	if downloaderName != "" {
		storageDownloader.Name = downloaderName
	}
	if storageDownloader.Name == "" {
		response.BadRequest(resp, "name is required")
		return
	}
	if storageDownloader.Kind == "" {
		response.BadRequest(resp, "kind is required")
		return
	}
	down := service.Downloader{
		StorageDownloaderState: v1beta1.StorageDownloaderState{StorageDownloader: storageDownloader},
		StorageSetName:         ssname,
		StorageSetKind:         kind,
		Tenant:                 tenant,
		Region:                 region,
	}
	fn(req.Context(), down)
}
