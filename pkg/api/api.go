package api

import (
	"context"
	"fmt"

	"github.com/go-logr/logr"
	"kubegems.io/kubegems/pkg/log"
	"kubegems.io/kubegems/pkg/utils/httputil/apiutil"
	"kubegems.io/kubegems/pkg/utils/route"
	"kubegems.io/kubegems/pkg/utils/system"
	"kubegems.io/pai/pkg/regions"
	"kubegems.io/pai/pkg/service"
	"kubegems.io/pai/pkg/storage"
)

type Options struct {
	Listen   string           `json:"listen,omitempty" description:"listen address"`
	Database *storage.Options `json:"database,omitempty" description:"database options"`
	Kubegems *Kubegems        `json:"kubegems,omitempty" description:"kubegems options"`
}

func NewDefaultOptions() *Options {
	return &Options{
		Listen:   ":8080",
		Database: storage.NewDefaultOptions(),
		Kubegems: &Kubegems{
			Addr: "http://kubegems-api.kubegems",
		},
	}
}

type Kubegems struct {
	Addr  string `json:"addr,omitempty" description:"kubegems address"`
	Token string `json:"token,omitempty" description:"kubegems token"`
}

func Run(ctx context.Context, options *Options) error {
	ctx = logr.NewContext(ctx, log.LogrLogger)
	s, err := storage.NewGormStorage(ctx, options.Database)
	if err != nil {
		return fmt.Errorf("failed to create storage: %w", err)
	}
	kubegemsregionsclients := regions.NewKubegemsClients(options.Kubegems.Addr)
	service := service.NewService(s, kubegemsregionsclients)
	api := NewAPI(service)
	handler := apiutil.NewRestfulAPI("v1", nil, []apiutil.RestModule{api})
	return system.ListenAndServeContext(ctx, options.Listen, nil, handler)
}

type API struct {
	service *service.CoreService
}

func NewAPI(service *service.CoreService) *API {
	return &API{service: service}
}

// nolint: funlen
func (a *API) RegisterRoute(r *route.Group) {
	r.AddSubGroup(
		route.NewGroup("/regions").Tag("Region").AddRoutes(
			route.GET("").Doc("list regions").To(a.ListRegions).Response([]Region{}),
			route.POST("").Doc("create region").To(a.CreateRegion).Response(Region{}).Parameters(
				route.BodyParameter("region", Region{}),
			),
			route.GET("/{name}").Doc("get region").To(a.GetRegion).Response(RegionWithDetail{}).Parameters(
				route.PathParameter("name", "region name"),
			),
		),
		route.NewGroup("/regions/{region}").Parameters(route.PathParameter("region", "region name")).AddSubGroup(
			route.NewGroup("/tenants").Tag("Region Tenant").AddRoutes(
				route.GET("").Doc("list tenants").To(a.ListRegionTenants).Response([]Tenant{}),
				route.PUT("/{name}").Doc("add region tenant relation").
					Parameters(route.PathParameter("name", "tenant name")).
					To(a.CreateRegionTenant).
					Response(Tenant{}),
				route.DELETE("/{name}").Doc("delete tenant").
					Parameters(route.PathParameter("name", "tenant name")).
					To(a.DeleteRegionTenant),
			),
			route.NewGroup("/skus").Tag("Region SKU").AddRoutes(
				route.GET("").Doc("list skus").To(a.ListRegionSKUs).Response([]SKU{}),
				route.POST("").Doc("create sku").To(a.CreateRegionSKU).Response(SKU{}),
				route.GET("/{name}").Doc("get sku").To(a.GetRegionSKU).Response(SKU{}),
				route.DELETE("/{name}").Doc("delete sku").To(a.DeleteRegionSKU),
				route.PUT("/{name}").Doc("update sku").To(a.UpdateRegionSKU).Response(SKU{}),
			),
			route.NewGroup("/queue").Tag("Region Queue").AddRoutes(
				route.GET("").Doc("list queues").To(a.ListQueues).Response([]Queue{}),
				route.GET("/{name}").Doc("get queue").To(a.GetRegionQueue).Parameters(
					route.PathParameter("name", "queue name"),
				).Response(Queue{}),
				route.PUT("/{name}").Doc("update queue").To(a.CreateUpdateQueue).Response(Queue{}).Parameters(
					route.PathParameter("name", "queue name"),
					route.BodyParameter("queue", Queue{}),
				),
				route.DELETE("/{name}").Doc("delete queue").Parameters(
					route.PathParameter("name", "queue name"),
				).To(a.DeleteRegionQueue),
			),
		),
		route.NewGroup("/regions/{region}/tenants/{tenant}").Parameters(
			route.PathParameter("region", "region name"),
			route.PathParameter("tenant", "tenant name"),
		).AddSubGroup(
			route.NewGroup("/codesets").Tag("Tenant Codeset").AddRoutes(
				route.GET("").Doc("list codesets").To(a.ListReginTenantCodeSets).Paged().Response([]CodeSet{}).Parameters(
					route.QueryParameter("search", "search codeset by name"),
				),
				route.GET("/{name}").Doc("get codeset").To(a.GetRegionTenantCodeSet).Response(CodeSet{}).Parameters(
					route.PathParameter("name", "codeset name"),
				),
				route.PUT("/{name}").Doc("create or update codeset").To(a.CreateUpdateRegionTenantCodeSet).
					Response(CodeSet{}).
					Parameters(
						route.PathParameter("name", "codeset name"),
						route.BodyParameter("codeset", CodeSet{}),
					),
				route.DELETE("/{name}").Doc("delete codeset").To(a.DeleteRegionTenantCodeSet).Parameters(
					route.PathParameter("name", "codeset name"),
				),
			),
			route.NewGroup("/datasets").Tag("Tenant Dataset").AddRoutes(
				route.GET("").Doc("list datasets").To(a.ListRegionTenantDataSets).
					Paged().
					Response([]Dataset{}).
					Parameters(
						route.QueryParameter("search", "search dataset by name"),
					),
				route.GET("/{name}").Doc("get dataset").To(a.GetRegionTenantDataSet).Response(Dataset{}).Parameters(
					route.PathParameter("name", "dataset name"),
				),
				route.PUT("/{name}").Doc("create or update dataset").To(a.CreateUpdateRegionTenantDataSet).
					Response(Dataset{}).
					Parameters(
						route.PathParameter("name", "dataset name"),
						route.BodyParameter("dataset", Dataset{}),
					),
				route.DELETE("/{name}").Doc("delete dataset").To(a.DeleteRegionTenantDataSet).Parameters(
					route.PathParameter("name", "dataset name"),
				),
			),
			route.NewGroup("/modelsets").Tag("Tenant Modelset").AddRoutes(
				route.GET("").Doc("list modelsets").To(a.ListRegionTenantModelSets).
					Paged().
					Response([]Modelset{}).
					Parameters(
						route.QueryParameter("search", "search modelset by name"),
					),
				route.GET("/{name}").Doc("get modelset").To(a.GetRegionTenantModelSet).Response(Modelset{}).Parameters(
					route.PathParameter("name", "modelset name"),
				),
				route.PUT("/{name}").Doc("create or update modelset").To(a.CreateUpdateRegionTenantModelSet).
					Response(Modelset{}).
					Parameters(
						route.PathParameter("name", "modelset name"),
						route.BodyParameter("modelset", Modelset{}),
					),
				route.DELETE("/{name}").Doc("delete modelset").To(a.DeleteRegionTenantModelSet).Parameters(
					route.PathParameter("name", "modelset name"),
				),
			),
			route.NewGroup("/jobs").Tag("Tenant Job").AddRoutes(),
		),
		route.NewGroup("/tenants").Tag("Tenants").AddRoutes(
			route.GET("").Doc("list tenants").To(a.ListTenants).Response([]Tenant{}),
			route.POST("").Doc("create tenant").To(a.CreateTenant).
				Parameters(route.BodyParameter("tenant", Tenant{})).Response(Tenant{}),
			route.GET("/{name}").Doc("get tenant").To(a.GetTenant).
				Parameters(route.PathParameter("name", "tenant name")).Response(Tenant{}),
			route.DELETE("/{name}").Doc("delete tenant").To(a.DeleteTenant).
				Parameters(route.PathParameter("name", "tenant name")),
		),
		route.NewGroup("/frameworks").Tag("Global Frameworks").AddRoutes(
			route.GET("").Doc("list frameworks").To(a.ListGlobalFrameworks).Response([]Framework{}),
		),
		route.NewGroup("/tenants/{tenant}").Parameters(
			route.PathParameter("tenant", "tenant name"),
		).AddSubGroup(
			route.NewGroup("/frameworks").Tag("Tenant Frameworks").AddRoutes(
				route.GET("").Doc("list frameworks").To(a.ListTenantFrameworks).Response([]Framework{}),
				route.PUT("/{name}").Doc("create or update framework").To(a.CreateUpdateTenantFramework).
					Response(Framework{}).
					Parameters(
						route.PathParameter("name", "framework name"),
						route.BodyParameter("framework", Framework{}),
					),
				route.DELETE("/{name}").Doc("delete framework").
					Parameters(route.PathParameter("name", "framework name")).
					To(a.DeleteTenantFramework),
			),
		),
	)
}
