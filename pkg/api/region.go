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
	"net/http"

	"kubegems.io/pai/pkg/service"
	"xiaoshiai.cn/common/rest/api"
	route "xiaoshiai.cn/common/rest/api"
)

type (
	Region           = service.Region
	RegionTenant     = service.RegionTenant
	RegionWithDetail = service.RegionWithDetail
)

func (a *API) ListRegions(w http.ResponseWriter, r *http.Request) {
	regions, err := a.service.ListRegions(r.Context())
	if err != nil {
		api.Error(w, err)
		return
	}
	api.Success(w, SortBase(r, regions))
}

func (a *API) CreateRegion(resp http.ResponseWriter, req *http.Request) {
	region := &Region{}
	if err := ReadEntityWithValidateCtx(req, region); err != nil {
		api.Error(resp, err)
		return
	}
	SetCreatorFromContext(req.Context(), region)
	if err := a.service.CreateRegion(req.Context(), region); err != nil {
		api.Error(resp, err)
		return
	}
	api.Success(resp, region)
}

func (a *API) GetRegion(resp http.ResponseWriter, req *http.Request) {
	name := api.Path(req, "region", "")
	region, err := a.service.GetRegionWithDetails(req.Context(), name)
	if err != nil {
		api.Error(resp, err)
		return
	}
	api.Success(resp, region)
}

func (a *API) RemoveRegion(resp http.ResponseWriter, req *http.Request) {
	name := api.Path(req, "region", "")
	if err := a.service.RemoveRegion(req.Context(), name); err != nil {
		api.Error(resp, err)
		return
	}
	api.Success(resp, "ok")
}

type RegionStatus struct {
	Enabled bool `json:"enabled"`
}

func (a *API) GetRegionTenantStatus(resp http.ResponseWriter, req *http.Request) {
	region, tenant := api.Path(req, "region", ""), api.Path(req, "tenant", "")
	enabled, err := a.service.CheckEnabled(req.Context(), region, tenant)
	if err != nil {
		api.Error(resp, err)
		return
	}
	api.Success(resp, RegionStatus{Enabled: enabled})
}

func (a *API) LabelRegionNode(resp http.ResponseWriter, req *http.Request) {
	region, node := api.Path(req, "region", ""), api.Path(req, "node", "")

	labels := map[string]string{}
	if err := api.Body(req, labels); err != nil {
		api.Error(resp, err)
		return
	}
	if err := a.service.LabelNode(req.Context(), region, node, labels); err != nil {
		api.Error(resp, err)
		return
	}
	api.Success(resp, "ok")
}

func (a *API) ListRegionNodePods(resp http.ResponseWriter, req *http.Request) {
	region, node := api.Path(req, "region", ""), api.Path(req, "node", "")
	pods, err := a.service.ListRegionNodePods(req.Context(), region, service.ListNodePodOptions{
		Node:   node,
		Tenant: api.Query(req, "tenant", ""),
		Queue:  api.Query(req, "queue", ""),
		SKU:    api.Query(req, "sku", ""),
		Phase:  api.Query(req, "phase", ""),
	})
	if err != nil {
		api.Error(resp, err)
		return
	}
	api.Success(resp, pods)
}

func (a *API) routeRegionStatus() api.Group {
	return route.NewGroup("/region-status").Tag("Tenant Region Enable").Route(
		route.GET("/{region}").Doc("check region enabled status").
			To(a.GetRegionTenantStatus).
			Param(
				route.PathParam("region", "region name"),
			).Response(RegionStatus{}),
	)
}

func (a *API) routeRegionNodes() api.Group {
	return route.
		NewGroup("/nodes").
		Tag("Region Node").
		SubGroup(
			route.NewGroup("/{node}/pods").Tag("Region Node Pod").
				Param(route.PathParam("node", "node name")).
				Route(
					route.GET("").Doc("list pods on node").
						Param(
							route.QueryParam("tenant", "filter by tenant").Optional(),
							route.QueryParam("queue", "filter by queue").Optional(),
							route.QueryParam("sku", "filter by  sku").Optional(),
						).
						To(a.ListRegionNodePods),
				),
		)
}

func (a *API) routeRegions() api.Group {
	return route.
		NewGroup("/regions").
		Tag("Region").
		Route(
			route.GET("").
				Doc("list regions").
				To(a.ListRegions).
				Response([]Region{}),
			route.POST("").
				Doc("create region").
				To(a.CreateRegion).
				Param(route.BodyParam("region", Region{})).
				Response(Region{}),
			route.GET("/{region}").
				Doc("get region").
				To(a.GetRegion).
				Response(RegionWithDetail{}).
				Param(
					route.PathParam("region", "region name"),
				),
			route.DELETE("/{region}").
				Doc("delete region").
				To(a.RemoveRegion).
				Param(
					route.PathParam("region", "region name"),
				),
		)
}
