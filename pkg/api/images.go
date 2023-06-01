package api

import (
	"fmt"
	"net/http"

	"k8s.io/apimachinery/pkg/labels"
	"kubegems.io/library/rest/request"
	"kubegems.io/library/rest/response"
	"kubegems.io/pai/pkg/service"
)

type Image = service.Image

func (a *API) ListPublicImages(resp http.ResponseWriter, req *http.Request) {
	list, err := a.service.ListImages(req.Context(), "",
		service.ListImagesOptions{Public: true})
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, list)
}

func (a *API) ApplyPublicImages(resp http.ResponseWriter, req *http.Request) {
	imagename := request.Path(req, "image", "")
	framework := &Image{}
	if err := request.Body(req, framework); err != nil {
		response.Error(resp, err)
		return
	}
	if imagename != "" && framework.Name != imagename {
		response.Error(resp, fmt.Errorf("image name in path [%s] not match with in body [%s]", imagename, framework.Name))
		return
	}
	SetCreatorFromContext(req.Context(), framework)
	framework.Public = true // force to true, since only admin allowed to create public image
	if err := a.service.ApplyImages(req.Context(), "", framework); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, framework)
}

func (a *API) DeletePublicImages(resp http.ResponseWriter, req *http.Request) {
	name := request.Path(req, "image", "")
	if err := a.service.DeleteImages(req.Context(), "", name); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, "ok")
}

func (a *API) ListTenantImages(resp http.ResponseWriter, req *http.Request) {
	tenant := request.Path(req, "tenant", "")
	labelSelector := request.Query(req, "label-selector", labels.Everything().String())
	labelssel, err := labels.Parse(labelSelector)
	if err != nil {
		response.Error(resp, err)
		return
	}
	list, err := a.service.ListImages(req.Context(), tenant, service.ListImagesOptions{
		For:       service.JobKind(request.Query(req, "for", "")),
		Framework: request.Query(req, "framework", ""),
		Selector:  labelssel,
	})
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, list)
}

func (a *API) GetImage(resp http.ResponseWriter, req *http.Request) {
	tenant, name := request.Path(req, "tenant", ""), request.Path(req, "image", "")
	image, err := a.service.GetImage(req.Context(), tenant, name)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, image)
}

func (a *API) ApplyImage(resp http.ResponseWriter, req *http.Request) {
	tenant := request.Path(req, "tenant", "")
	imagename := request.Path(req, "image", "")
	framework := &Image{}
	if err := request.Body(req, framework); err != nil {
		response.Error(resp, err)
		return
	}
	if imagename != "" && framework.Name != imagename {
		response.Error(resp, fmt.Errorf("image name in path [%s] not match with in body [%s]", imagename, framework.Name))
		return
	}
	SetCreatorFromContext(req.Context(), framework)
	framework.Public = false // force to false, since tenant not allowed to create public image
	if err := a.service.ApplyImages(req.Context(), tenant, framework); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, framework)
}

func (a *API) DeleteImage(resp http.ResponseWriter, req *http.Request) {
	tenant, name := request.Path(req, "tenant", ""), request.Path(req, "image", "")
	if err := a.service.DeleteImages(req.Context(), tenant, name); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, "ok")
}
