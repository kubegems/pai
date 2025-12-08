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

	corev1 "k8s.io/api/core/v1"
	"kubegems.io/pai/pkg/service"
	"xiaoshiai.cn/common/rest/api"
)

type Summary = service.ResourcesSummary

type ResourceSummary = service.ResourceSummary

func (a *API) Summary(resp http.ResponseWriter, req *http.Request) {
	region, tenant := api.Path(req, "region", ""), api.Path(req, "tenant", "")
	ctx := req.Context()
	resources, err := a.service.Summary(ctx, region, tenant)
	if err != nil {
		api.Error(resp, err)
		return
	}
	api.Success(resp, resources)
}

func (a *API) SummaryResource(resp http.ResponseWriter, req *http.Request) {
	region, tenant, resource := api.Path(req, "region", ""),
		api.Path(req, "tenant", ""), api.Path(req, "resource", "")
	ctx := req.Context()
	resources, err := a.service.SummaryResource(ctx, region, tenant, resource)
	if err != nil {
		api.Error(resp, err)
		return
	}
	api.Success(resp, resources)
}

type ClusterCapacity corev1.ResourceList

func (a *API) SummaryClusterCapacity(resp http.ResponseWriter, req *http.Request) {
	region := api.Path(req, "region", "")
	ctx := req.Context()
	capacity, err := a.service.SummaryClusterCapacity(ctx, region)
	if err != nil {
		api.Error(resp, err)
		return
	}
	api.Success(resp, capacity)
}

func (a *API) SummaryCluster(resp http.ResponseWriter, req *http.Request) {
	region := api.Path(req, "region", "")
	ctx := req.Context()

	capacity, err := a.service.SummaryCluster(ctx, region)
	if err != nil {
		api.Error(resp, err)
		return
	}
	api.Success(resp, capacity)
}

func (a *API) routeTenantSummary() api.Group {
	return api.NewGroup("/summary").Tag("Statistics").Route(
		api.GET("").To(a.Summary).Response(Summary{}).Doc("summary of tenant resources"),
		api.GET("/{resource}").To(a.SummaryResource).
			Param(api.PathParam("resource", "resource name").In("cpu", "memory", "gpu", "job")).
			Response(ResourceSummary{}),
	)
}

func (a *API) routeregionSummary() api.Group {
	return api.NewGroup("/summary").Tag("Statistics").Route(
		api.GET("").To(a.SummaryCluster).Response(Summary{}).Doc("summary of region resources"),
		api.GET("/{resource}").To(a.SummaryResource).
			Param(api.PathParam("resource", "resource name").In("cpu", "memory", "gpu", "job")).
			Response(ResourceSummary{}),
	)
}

func (a *API) routeRegionCapacity() api.Group {
	return api.NewGroup("/capacity").Tag("Statistics").Route(
		api.GET("").To(a.SummaryClusterCapacity).Response(ClusterCapacity{}),
	)
}
