package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	route "kubegems.io/library/rest/api"
	"kubegems.io/library/rest/request"
	"kubegems.io/library/rest/response"
	"kubegems.io/pai/pkg/apis/pai"
	"kubegems.io/pai/pkg/apis/pai/v1beta1"
	"kubegems.io/pai/pkg/service"
)

const AdminTenantName = "default"

func (a *API) ListStorageSetJobs(resp http.ResponseWriter, req *http.Request) {
	// when tenant is empty, it's admin list,show only tenant(default)
	region, tenant := request.Path(req, "region", AdminTenantName), request.Path(req, "tenant", "")
	creator := request.Query(req, "creator", "")
	storagestNames := request.Query(req, "storageset-names", []string{})
	// backward compatible
	if storagestName := request.Query(req, "storageset-name", ""); storagestName != "" {
		storagestNames = append(storagestNames, storagestName)
	}
	excludes := request.Query(req, "exclude-kinds", []string{})
	kinds := request.Query(req, "storageset-kinds", []string{
		pai.LabelStorageSetKindDataSet,
		pai.LabelStorageSetKindModelSet,
		pai.LabelStorageSetKindWorkspace,
	})
	ctx := req.Context()
	downloaders, err := a.service.ListStorageSetDownloaders(ctx, region, service.ListDownloaderOptions{
		StorageSetNames: storagestNames, StorageSetKinds: kinds, Tenant: tenant, ExcludeKinds: excludes,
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
	region, tenant := request.Path(req, "region", ""), request.Path(req, "tenant", AdminTenantName)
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
	// if storageDownloader.Kind == "" {
	// 	response.BadRequest(resp, "kind is required")
	// 	return
	// }
	down := service.Downloader{
		StorageDownloaderState: v1beta1.StorageDownloaderState{StorageDownloader: storageDownloader},
		StorageSetName:         ssname,
		StorageSetKind:         kind,
		Tenant:                 tenant,
		Region:                 region,
	}
	fn(req.Context(), down)
}

func (a *API) routeStoragesetJobs() *route.Group {
	return route.NewGroup("/storageset-jobs").Tag("StorageSetJob").
		AddRoutes(
			route.GET("").Doc("list storageset-jobs").
				To(a.ListStorageSetJobs).
				Parameters(pagesParams...).
				Parameters(
					route.QueryParameter("storageset-kinds", "filter by storageset kind").In("dataset", "modelset", "workspace"),
					route.QueryParameter("exclude-kinds", "filter out job kind,split by ','. example: Default,Modelx"),
					route.QueryParameter("storageset-names", "filter by storageset names,split by ','"),
				).
				Response([]StorageSetJob{}),
			route.POST("/{kind}/{name}*@{job}:{action}").Doc("storageset-job control").
				To(a.ControlStorageSetJob).
				Parameters(
					route.PathParameter("name", "storageset-job name"),
					route.PathParameter("action", "storageset-job action").In("restart", "stop", "start"),
					route.BodyParameter("body", StorageSetJobCommand{}),
				),
			route.POST("/{kind}/{name}*").Doc("add storageset jobs").
				To(a.ApplyStorageSetDownloader).
				Parameters(
					route.PathParameter("kind", "storageset kind").In("dataset", "modelset", "workspace"),
					route.PathParameter("name", "storageset name"),
					route.BodyParameter("body", StorageSetJob{}),
				),
			route.PUT("/{kind}/{name}*@{job}").Doc("add storageset jobs").
				To(a.ApplyStorageSetDownloader).
				Parameters(
					route.PathParameter("kind", "storageset kind").In("dataset", "modelset", "workspace"),
					route.PathParameter("name", "storageset name"),
					route.BodyParameter("body", StorageSetJob{}),
				),
			route.DELETE("/{kind}/{name}*@{job}").Doc("remove storageset jobs").
				To(a.DeleteStorageSetDownloader).
				Parameters(
					route.PathParameter("kind", "storageset kind").In("dataset", "modelset", "workspace"),
					route.PathParameter("name", "storageset-job name"),
				),
		)
}
