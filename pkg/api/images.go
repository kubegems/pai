// Copyright (C) 2023 The Kubegems Authors
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published
// by the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

package api

import (
	"fmt"
	"net/http"

	"k8s.io/apimachinery/pkg/labels"
	route "kubegems.io/library/rest/api"
	"kubegems.io/library/rest/request"
	"kubegems.io/library/rest/response"
	"kubegems.io/pai/pkg/service"
)

type (
	Image         = service.Image
	ImageSelector = service.ImageSelector
)

func (a *API) ListImageSelectors(resp http.ResponseWriter, req *http.Request) {
	ctx := req.Context()
	tenant := request.Path(req, "tenant", "")
	selectors, err := a.service.ListImageSelector(ctx, tenant, service.ListImagesOptions{
		Public: tenant == "", // only public images allowed to be used by all tenants
	})
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, selectors)
}

func (a *API) ListImages(resp http.ResponseWriter, req *http.Request) {
	tenant := request.Path(req, "tenant", "")
	labelSelector := request.Query(req, "label-selector", labels.Everything().String())
	labelssel, err := labels.Parse(labelSelector)
	if err != nil {
		response.Error(resp, err)
		return
	}
	list, err := a.service.ListImages(req.Context(), tenant, service.ListImagesOptions{
		Selector: labelssel,
		Public:   tenant == "", // only public images allowed to be used by all tenants
	})
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, SortBase(req, list))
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
	framework.Public = tenant == "" // force to true, since only admin (no tenant) allowed to create public image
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

func (a *API) routesImages() []*route.Group {
	return []*route.Group{
		route.NewGroup("/images").Tag("Tenant Images").
			AddRoutes(
				route.GET("").Doc("list images").
					To(a.ListImages).
					Parameters(
						route.QueryParameter("label-selector", "filter by label selector").Optional(),
					).
					Response([]Image{}),
				route.POST("").Doc("create image").
					To(a.ApplyImage).
					Response(Image{}).
					Parameters(
						route.BodyParameter("image", Image{})),
				route.GET("/{image}").Doc("get image").
					To(a.GetImage).
					Parameters(
						route.PathParameter("image", "image name")).
					Response(Image{}),
				route.PUT("/{image}").Doc("update image").
					To(a.ApplyImage).
					Response(Image{}).
					Parameters(
						route.PathParameter("image", "image name"),
						route.BodyParameter("image", Image{})),
				route.DELETE("/{image}").Doc("delete Image").
					To(a.DeleteImage).
					Parameters(
						route.PathParameter("image", "image name")),
			),
		route.NewGroup("/images-selectors").Tag("Tenant Images").
			AddRoutes(
				route.GET("").Doc("list image selectors").
					To(a.ListImageSelectors).
					Response([]ImageSelector{}),
			),
	}
}
