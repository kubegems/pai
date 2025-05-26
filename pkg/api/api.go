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
	"net/http"
	"reflect"
	"time"

	"github.com/go-logr/logr"
	"github.com/go-openapi/spec"
	"golang.org/x/sync/errgroup"
	"kubegems.io/pai/pkg/bootstrap"
	"kubegems.io/pai/pkg/service"
	"kubegems.io/pai/pkg/storage"
	"kubegems.io/pai/pkg/version"
	"xiaoshiai.cn/common/errors"
	liblog "xiaoshiai.cn/common/log"
	libpprof "xiaoshiai.cn/common/pprof"
	"xiaoshiai.cn/common/rest/api"
)

type Options struct {
	Listen           string           `json:"listen,omitempty" description:"listen address"`
	Database         *storage.Options `json:"database,omitempty" description:"database options"`
	Kubegems         *Kubegems        `json:"kubegems,omitempty" description:"kubegems options"`
	OIDC             *api.OIDCOptions `json:"oidc,omitempty" description:"oidc options"`
	Namespace        string           `json:"namespace,omitempty" description:"current namespace"`
	StorageNamespace string           `json:"storageNamespace,omitempty" description:"tenant storage namespace"`
}

func NewDefaultOptions() *Options {
	return &Options{
		Listen:   ":8080",
		Database: storage.NewDefaultOptions(),
		Kubegems: &Kubegems{
			Addr: "http://kubegems-api.kubegems",
		},
		OIDC: &api.OIDCOptions{
			Insecure:       true,
			UsernameClaims: []string{"name", "sub"},
		},
		Namespace:        "kubegems-pai",
		StorageNamespace: "juicefs-system",
	}
}

type Kubegems struct {
	Addr  string `json:"addr,omitempty" description:"kubegems address"`
	Token string `json:"token,omitempty" description:"kubegems token"`
}

type ResponseWrapper struct {
	Data any `json:"data,omitempty"`
}

func init() {
	api.WrapOK = func(data any) any {
		return ResponseWrapper{Data: data}
	}
	api.ValidateBody = func(r *http.Request, data any) error {
		val := reflect.Indirect(reflect.ValueOf(data))
		if val.Kind() == reflect.Slice {
			for i := range val.Len() {
				if err := Validate(r.Context(), val.Index(i).Interface()); err != nil {
					return fmt.Errorf("validate item %d: %w", i, err)
				}
			}
			return nil
		}
		return Validate(r.Context(), data)
	}
}

// nolint: funlen
func Run(ctx context.Context, options *Options) error {
	ctx = logr.NewContext(ctx, liblog.DefaultLogger)
	logger := liblog.DefaultLogger.WithName("api")
	store, err := storage.NewGormStorage(ctx, options.Database)
	if err != nil {
		return fmt.Errorf("failed to create storage: %w", err)
	}
	if !options.Database.SkipMigration {
		if err := bootstrap.InitData(ctx, store); err != nil {
			return fmt.Errorf("failed to init datas: %w", err)
		}
	}
	group := NewAPI(service.NewService(store, &service.Options{
		Namespace:       options.Namespace,
		StoragNamespace: options.StorageNamespace,
		RegionsAddr:     options.Kubegems.Addr,
	}))

	auditsink := NewStorageAuditSink(ctx, store)
	auditsink = api.NewCachedAuditSink(ctx, auditsink, api.DefaultAuditLogCacheSize)

	finalauthn, err := api.NewOIDCAuthenticator(ctx, options.OIDC)
	if err != nil {
		return fmt.Errorf("failed to create oidc authenticator: %w", err)
	}
	authn := api.TokenAuthenticatorChain{
		finalauthn,
	}

	apiprefix := "/v1"

	routerapi := api.New().
		Plugin(
			api.VersionPlugin{Version: version.Get()},
			api.HealthCheckPlugin{},
			api.NewAPIDocPlugin("/docs", completeOpenapi),
		).
		Filter(
			api.LoggingFilter(logger),
			api.NewSimpleAuditFilter(auditsink, api.NewDefaultAuditOptions()),
			api.NewCORSFilter(),
			api.NewAttributeFilter(
				api.PrefixedAttributesExtractor(apiprefix),
			),
		).
		Group(
			api.NewGroup(apiprefix).
				Filter(
					api.NewBearerTokenAuthenticationFilter(authn),
				).
				SubGroup(group),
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

func completeOpenapi(swagger *spec.Swagger) {
	swagger.SecurityDefinitions = map[string]*spec.SecurityScheme{
		"token": {
			SecuritySchemeProps: spec.SecuritySchemeProps{
				Type: "apiKey",
				Description: "Use the token from kubegems to access the API. " +
					"Please login to kubegems and get the token from your profile page.",
				Name: "Authorization",
				In:   "header",
			},
		},
	}
	swagger.Security = append(swagger.Security, map[string][]string{
		"token": {},
	})
}

type API struct {
	service *service.CoreService
}

func (a API) OnRegion(w http.ResponseWriter, r *http.Request, fn func(ctx context.Context, region string) (any, error)) {
	api.On(w, r, func(ctx context.Context) (any, error) {
		region := api.Path(r, "region", "")
		if region == "" {
			return nil, errors.NewBadRequest("region is required")
		}
		return fn(ctx, region)
	})
}

func NewAPI(service *service.CoreService) api.Group {
	return API{service: service}.Group()
}

var pagesParams = []api.Param{
	api.QueryParam("page", "page number").Optional(),
	api.QueryParam("size", "page size").Optional(),
	api.QueryParam("sort", "sort by field").Optional(),
	api.QueryParam("order", "sort order").Optional(),
	api.QueryParam("search", "search by name").Optional(),
	api.QueryParam("label-selector", "filter by label selector").Optional(),
}

// nolint: funlen,maintidx
func (a API) Group() api.Group {
	return api.NewGroup("").
		SubGroup(a.routesImages()...).
		SubGroup(a.routeStorageSetTemplateGroups()...).
		SubGroup(a.routeJobTemplateGroups()...).
		SubGroup(
			a.routeRegions(),
			api.NewGroup("/regions/{region}").
				Param(
					api.PathParam("region", "region name"),
				).
				SubGroup(a.routesSkus()...).
				SubGroup(
					a.routesRegionStoragesets(),
					a.routeQueue(),
					a.routePriority(),
					a.routeStoragesetJobs(),
					a.routeRegionTenant(),
					a.routeregionSummary(),
					a.routeRegionCapacity(),
					a.routeRegionNodes(),
				),
			api.NewGroup("/tenants/{tenant}/regions/{region}").
				Param(
					api.PathParam("region", "region name"),
					api.PathParam("tenant", "tenant name"),
				).
				SubGroup(a.routesTenantSkus()).
				SubGroup(
					a.routesStoragesets(),
					a.routeTenantSummary(),
					a.routeJobs(),
					a.routeVisualConfig(),
					a.routeStoragesetJobs(),
				).
				SubGroup(
					a.routeTenantRegionTemplateJobGroups()...,
				),
			a.routesTenants(),
			api.NewGroup("/tenants/{tenant}").
				Param(
					api.PathParam("tenant", "tenant name"),
				).
				SubGroup(a.routesImages()...).
				SubGroup(
					a.routeRegionStatus(),
				),
			a.routeTools(),
			a.SystemGroup(),
		)
}

type Page[T any] struct {
	Total int64 `json:"total"`
	List  []T   `json:"list"`
	Page  int64 `json:"page"`
	Size  int64 `json:"size"`
}

func PageFrom[T any](list []T, page, size int, pickfun func(item T) bool, sortfun func(a, b T) int) Page[T] {
	paged := api.PageFrom(list, page, size, pickfun, sortfun)
	return Page[T]{
		Total: paged.Total,
		List:  paged.Items,
		Page:  paged.Page,
		Size:  paged.Size,
	}
}

func PageFromListOptions[T any](list []T, opts api.ListOptions, namefunc func(item T) string, timefunc func(a T) time.Time) Page[T] {
	return PageFrom(list, opts.Page, opts.Size, api.SearchNameFunc(opts.Search, namefunc), api.SortByFunc(opts.Sort, namefunc, timefunc))
}
