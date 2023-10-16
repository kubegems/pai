package api

import (
	"net/http"
	"strings"
	"time"

	"kubegems.io/library/rest/request"
	"kubegems.io/library/rest/response"
	"kubegems.io/pai/pkg/service"
)

type StorageSetJob = service.Downloader

func (a *API) ListStorageSetJobs(resp http.ResponseWriter, req *http.Request) {
	region, tenant := request.Path(req, "region", ""), request.Path(req, "tenant", "")
	creator := request.Query(req, "creator", "")

	ctx := req.Context()
	downloaders, err := a.service.ListStorageSetDownloaders(ctx, region, service.ListDownloaderOptions{
		StorageSetName: request.Query(req, "storageset", ""),
		Kind:           request.Query(req, "kind", ""),
		Tenant:         tenant,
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
		return listopts.Search == "" || strings.Contains(item.Name, listopts.Search)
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
	region, tenant := request.Path(req, "region", ""), request.Path(req, "tenant", "")
	fullname := request.Path(req, "fullname", "")
	action := request.Path(req, "action", "")
	ctx := req.Context()
	err := a.service.ControlStorageSetDownloader(ctx, region, tenant, service.StorageSetDownloaderCmd{
		FullName: fullname,
		Action:   service.StorageSetDownloaderCmdAction(action),
	})
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, "ok")
}
