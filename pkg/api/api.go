package api

import (
	"context"

	"kubegems.io/kubegems/pkg/utils/httputil/apiutil"
	"kubegems.io/kubegems/pkg/utils/route"
	"kubegems.io/kubegems/pkg/utils/system"
)

type Options struct {
	Listen string `json:"listen,omitempty" description:"listen address"`
}

func NewDefaultOptions() *Options {
	return &Options{
		Listen: ":8080",
	}
}

func Run(ctx context.Context, options *Options) error {
	handler := apiutil.NewRestfulAPI("v1", nil, []apiutil.RestModule{
		&API{},
	})
	return system.ListenAndServeContext(ctx, options.Listen, nil, handler)
}

type API struct{}

// nolint: funlen
func (a *API) RegisterRoute(r *route.Group) {
	r.AddSubGroup(
		route.NewGroup("/framwworks").Tag("Global Frameworks").AddRoutes(
			route.GET("").Doc("list framwworks").To(a.ListGlobalFrameworks).Response([]Framework{}),
			route.PUT("/{name}").Doc("update framwwork").To(a.CreateUpdateGlobalFramework).Response(Framework{}).Parameters(
				route.PathParameter("name", "framwwork name"),
				route.BodyParameter("framwwork", Framework{}),
			),
			route.DELETE("/{name}").Doc("delete framwwork").To(a.DeleteGlobalFramework).Parameters(
				route.PathParameter("name", "framwwork name"),
			),
		),
		route.NewGroup("/regions").Tag("Region").AddRoutes(
			route.GET("").Doc("list regions").To(a.ListRegions).Response([]Region{}),
			route.POST("").Doc("create region").To(a.CreateRegion).Response(Region{}).Parameters(
				route.BodyParameter("region", Region{}),
			),
		),
		route.NewGroup("/regions/{name}").AddSubGroup(
			route.NewGroup("/tenants").Tag("Region Tenant").AddRoutes(
				route.GET("").Doc("list tenants").To(a.ListRegionTenants).Response([]Tenant{}),
				route.POST("").Doc("create tenant").To(a.CreateRegionTenant).Response(Tenant{}),
				route.GET("/{name}").Doc("get tenant").To(a.GetRegionTenant).Response(Tenant{}),
				route.DELETE("/{name}").Doc("delete tenant").To(a.DeleteRegionTenant),
			),
			route.NewGroup("/skus").Tag("Region SKU").AddRoutes(
				route.GET("").Doc("list skus").To(a.ListRegionSKUs).Response([]SKU{}),
				route.POST("").Doc("create sku").To(a.CreateRegionSKU).Response(SKU{}),
				route.GET("/{name}").Doc("get sku").To(a.GetRegionSKU).Response(SKU{}),
				route.DELETE("/{name}").Doc("delete sku").To(a.DeleteRegionSKU),
				route.PUT("/{name}").Doc("update sku").To(a.UpdateRegionSKU).Response(SKU{}),
			),
			route.NewGroup("/queue").Tag("Region Queue").AddRoutes(
				route.GET("").Doc("list queues").To(a.ListRegionQueues).Response([]Queue{}),
				route.POST("").Doc("create queue").To(a.CreateRegionQueue).Response(Queue{}).Parameters(
					route.BodyParameter("queue", Queue{}),
				),
				route.GET("/{name}").Doc("get queue").To(a.GetRegionQueue).Response(Queue{}),
				route.DELETE("/{name}").Doc("delete queue").To(a.DeleteRegionQueue),
				route.PUT("/{name}").Doc("update queue").To(a.UpdateRegionQueue).Response(Queue{}).Parameters(
					route.BodyParameter("queue", Queue{}),
				),
			),
		),
		route.NewGroup("/regions/{region}/tenants/{name}").Parameters(
			route.PathParameter("region", "region name"),
			route.PathParameter("name", "tenant name"),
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
					Response([]DataSet{}).
					Parameters(
						route.QueryParameter("search", "search dataset by name"),
					),
				route.GET("/{name}").Doc("get dataset").To(a.GetRegionTenantDataSet).Response(DataSet{}).Parameters(
					route.PathParameter("name", "dataset name"),
				),
				route.PUT("/{name}").Doc("create or update dataset").To(a.CreateUpdateRegionTenantDataSet).
					Response(DataSet{}).
					Parameters(
						route.PathParameter("name", "dataset name"),
						route.BodyParameter("dataset", DataSet{}),
					),
				route.DELETE("/{name}").Doc("delete dataset").To(a.DeleteRegionTenantDataSet).Parameters(
					route.PathParameter("name", "dataset name"),
				),
			),
			route.NewGroup("/modelsets").Tag("Tenant Modelset").AddRoutes(
				route.GET("").Doc("list modelsets").To(a.ListRegionTenantModelSets).
					Paged().
					Response([]ModelSet{}).
					Parameters(
						route.QueryParameter("search", "search modelset by name"),
					),
				route.GET("/{name}").Doc("get modelset").To(a.GetRegionTenantModelSet).Response(ModelSet{}).Parameters(
					route.PathParameter("name", "modelset name"),
				),
				route.PUT("/{name}").Doc("create or update modelset").To(a.CreateUpdateRegionTenantModelSet).
					Response(ModelSet{}).
					Parameters(
						route.PathParameter("name", "modelset name"),
						route.BodyParameter("modelset", ModelSet{}),
					),
				route.DELETE("/{name}").Doc("delete modelset").To(a.DeleteRegionTenantModelSet).Parameters(
					route.PathParameter("name", "modelset name"),
				),
			),
			route.NewGroup("/jobs").Tag("Tenant Job").AddRoutes(),
		),
		route.NewGroup("/tenants").Tag("Tenants").AddRoutes(
			route.GET("").Doc("list tenants").To(a.ListTenants).Response([]Tenant{}),
			route.POST("").Doc("create tenant").To(a.CreateTenant).Response(Tenant{}),
			route.GET("/{name}").Doc("get tenant").To(a.GetTenant).Response(Tenant{}),
			route.DELETE("/{name}").Doc("delete tenant").To(a.DeleteTenant),
		),
		route.NewGroup("/tenants/{name}").AddSubGroup(
			route.NewGroup("/framwworks").Tag("Tenant Frameworks").AddRoutes(
				route.GET("").Doc("list framwworks").To(a.ListTenantFrameworks).Response([]Framework{}),
				route.PUT("/{name}").Doc("create or update framwwork").To(a.CreateUpdateTenantFramework).
					Response(Framework{}).
					Parameters(
						route.PathParameter("name", "framwwork name"),
						route.BodyParameter("framwwork", Framework{}),
					),
				route.DELETE("/{name}").Doc("delete framwwork").To(a.DeleteTenantFramework),
			),
		),
	)
}
