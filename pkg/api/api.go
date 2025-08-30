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
	"context"
	"fmt"

	"github.com/go-logr/logr"
	"golang.org/x/sync/errgroup"
	liblog "kubegems.io/library/log"
	libpprof "kubegems.io/library/pprof"
	route "kubegems.io/library/rest/api"
	"kubegems.io/library/rest/auth"
	"kubegems.io/pai/pkg/bootstrap"
	"kubegems.io/pai/pkg/service"
	"kubegems.io/pai/pkg/storage"
	"kubegems.io/pai/pkg/version"
)

type Options struct {
	Listen           string            `json:"listen,omitempty" description:"listen address"`
	Database         *storage.Options  `json:"database,omitempty" description:"database options"`
	Kubegems         *Kubegems         `json:"kubegems,omitempty" description:"kubegems options"`
	OIDC             *auth.OIDCOptions `json:"oidc,omitempty" description:"oidc options"`
	Namespace        string            `json:"namespace,omitempty" description:"current namespace"`
	StorageNamespace string            `json:"storagenamespace,omitempty" description:"tenant storage namespace"`
}

func NewDefaultOptions() *Options {
	return &Options{
		Listen:   ":8080",
		Database: storage.NewDefaultOptions(),
		Kubegems: &Kubegems{
			Addr: "http://kubegems-api.kubegems",
		},
		OIDC: &auth.OIDCOptions{
			Issuer:   "",
			Insecure: true,
		},
		Namespace:        "kubegems-pai",
		StorageNamespace: "juicefs-system",
	}
}

type Kubegems struct {
	Addr  string `json:"addr,omitempty" description:"kubegems address"`
	Token string `json:"token,omitempty" description:"kubegems token"`
}

// nolint: funlen
func Run(ctx context.Context, options *Options) error {
	ctx = logr.NewContext(ctx, liblog.Logger)
	logger := liblog.Logger.WithName("api")
	store, err := storage.NewGormStorage(ctx, options.Database)
	if err != nil {
		return fmt.Errorf("failed to create storage: %w", err)
	}
	if !options.Database.SkipMigration {
		if err := bootstrap.InitData(ctx, store); err != nil {
			return fmt.Errorf("failed to init datas: %w", err)
		}
	}
	api := NewAPI(service.NewService(store, &service.Options{
		Namespace:       options.Namespace,
		StoragNamespace: options.StorageNamespace,
		RegionsAddr:     options.Kubegems.Addr,
	}))

	routerapi := route.NewAPI().
		APIDoc(nil).
		HealthCheck(nil).
		Version(version.Get()).
		Register("/v1", api).
		Filter("",
			route.LoggingFilter(logger),
			route.CORSFilter(),
		).
		Filter("/v1",
			route.OIDCAuthFilter(ctx, &route.OIDCClientOptions{
				Issuer:         options.OIDC.Issuer,
				Audience:       options.OIDC.Audience,
				NoAuthPatterns: []string{"login"},
			}),
			auth.HTTPAuditorFilter(ctx, "/v1",
				auth.NewDefaultAuditOptions(),
				auth.NewCachedAuditSink(ctx, NewStorageAuditSink(ctx, store), -1)),
		)

	eg := errgroup.Group{}
	eg.Go(func() error {
		return routerapi.Serve(ctx, options.Listen)
	})
	eg.Go(func() error {
		return libpprof.Run(ctx)
	})
	return eg.Wait()
}

type API struct {
	service *service.CoreService
}

func NewAPI(service *service.CoreService) *API {
	return &API{service: service}
}

var pagesParams = []route.Param{
	route.QueryParameter("page", "page number").Optional(),
	route.QueryParameter("size", "page size").Optional(),
	route.QueryParameter("sort", "sort by field").Optional(),
	route.QueryParameter("order", "sort order").Optional(),
	route.QueryParameter("search", "search by name").Optional(),
	route.QueryParameter("label-selector", "filter by label selector").Optional(),
}

// nolint: funlen,maintidx
func (a *API) RegisterRoute(r *route.Group) {
	r.
		AddSubGroup(a.routesImages()...).
		AddSubGroup(a.routeStorageSetTemplateGroups()...).
		AddSubGroup(a.routeJobTemplateGroups()...).
		AddSubGroup(
			a.routeRegions(),
			route.NewGroup("/regions/{region}").
				Parameters(
					route.PathParameter("region", "region name"),
				).
				AddSubGroup(a.routesSkus()...).
				AddSubGroup(
					a.routesRegionStoragesets(),
					a.routeQueue(),
					a.routePriority(),
					a.routeStoragesetJobs(),
					a.routeRegionTenant(),
					a.routeregionSummary(),
					a.routeRegionCapacity(),
					a.routeRegionNodes(),
				),
			route.NewGroup("/tenants/{tenant}/regions/{region}").
				Parameters(
					route.PathParameter("region", "region name"),
					route.PathParameter("tenant", "tenant name"),
				).
				AddSubGroup(a.routesTenantSkus()).
				AddSubGroup(
					a.routesStoragesets(),
					a.routeTenantSummary(),
					a.routeJobs(),
					a.routeVisualConfig(),
					a.routeStoragesetJobs(),
				).
				AddSubGroup(
					a.routeTenantRegionTemplateJobGroups()...,
				),
			a.routesTenants(),
			route.NewGroup("/tenants/{tenant}").
				Parameters(
					route.PathParameter("tenant", "tenant name"),
				).
				AddSubGroup(a.routesImages()...).
				AddSubGroup(
					a.routeRegionStatus(),
				),
			a.routeTools(),
		)
}
