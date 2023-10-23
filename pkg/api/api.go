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
	StorageNamespace string            `json:"storageNamespace,omitempty" description:"tenant storage namespace"`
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

// nolint: funlen,maintidx
func (a *API) RegisterRoute(r *route.Group) {
	pagesParams := []route.Param{
		route.QueryParameter("page", "page number").Optional(),
		route.QueryParameter("size", "page size").Optional(),
		route.QueryParameter("sort", "sort by field").Optional(),
		route.QueryParameter("order", "sort order").Optional(),
		route.QueryParameter("search", "search by name").Optional(),
	}
	sharedParams := []route.Param{
		route.QueryParameter("source", "filter by source").Optional(),
		route.QueryParameter("tenant", "filter by tenant").Optional(),
		route.QueryParameter("creator", "filter by creator").Optional(),
		route.QueryParameter("label-selector", "filter by label selector").Optional(),
		route.QueryParameter("exclude-sources", "filter out sources, eg. =a,b,c").Optional(),
	}
	r.AddSubGroup(
		route.NewGroup("/images-selectors").Tag("Public Image").AddRoutes(
			route.GET("").Doc("list public image selectors").
				To(a.ListImageSelectors).
				Response([]ImageSelector{}),
		),
		route.NewGroup("/images").Tag("Public Image").AddRoutes(
			route.GET("").Doc("list public images").
				To(a.ListImages).
				Response([]Image{}),
			route.POST("").Doc("create public image").
				To(a.ApplyImage).
				Parameters(
					route.BodyParameter("image", Image{})),
			route.GET("/{image}").Doc("get public image").
				To(a.GetImage).
				Parameters(
					route.PathParameter("image", "image name")).
				Response(Image{}),
			route.PUT("/{image}").Doc("update public image").
				To(a.ApplyImage).
				Parameters(
					route.PathParameter("image", "image name"),
					route.BodyParameter("image", Image{})),
			route.DELETE("/{image}").Doc("delete public image").
				To(a.DeleteImage).
				Parameters(
					route.PathParameter("image", "image name")),
		),
		route.NewGroup("/regions").Tag("Region").
			AddRoutes(
				route.GET("").Doc("list regions").
					To(a.ListRegions).
					Response([]Region{}),
				route.POST("").Doc("create region").
					To(a.CreateRegion).
					Parameters(
						route.BodyParameter("region", Region{})).
					Response(Region{}),
				route.GET("/{region}").Doc("get region").
					To(a.GetRegion).
					Response(RegionWithDetail{}).
					Parameters(
						route.PathParameter("region", "region name"),
					),
				route.DELETE("/{region}").Doc("delete region").
					To(a.RemoveRegion).
					Parameters(
						route.PathParameter("region", "region name"),
					),
			).AddSubGroup(
			route.NewGroup("/nodes").Tag("Region Node").AddRoutes(
				route.GET("").Doc("list region nodes"),
				route.POST("/{node}:label").Doc("label region node").
					To(a.LabelRegionNode).
					Parameters(
						route.PathParameter("node", "node name"),
						route.BodyParameter("labels", map[string]string{}).
							Desc("to remove label with a - suffix in key: {\"label1-\": null} "),
					),
			),
		),
		route.NewGroup("/regions/{region}").
			Parameters(route.PathParameter("region", "region name")).
			AddSubGroup(
				route.NewGroup("/sku-resources").Tag("Region SKU").
					AddRoutes(
						route.GET("").Doc("list sku resources").
							To(a.ListRegionSKUResources).
							Parameters(
								route.QueryParameter("gpu-name", "filter by gpu name. e.g. gpu-name=A100").Optional(),
								route.QueryParameter("sgpu-name", "filter by sgpu name.").Optional(),
							).
							Response(SKUClusterResources{}),
					),
				route.NewGroup("/sku-infos").Tag("Region SKU Info").
					AddRoutes(
						route.GET("").Doc("list enabled sku").
							To(a.ListEnabledSkuInfos).
							Parameters(
								route.QueryParameter("device-name",
									"filter by device name. e.g. device-name=A100").Optional(),
								route.QueryParameter("resource-name",
									"filter by resource name. e.g. resource-name=cpu").Optional().
									In("cpu", "gpu", "sgpu"),
							).
							Response([]SKUInfo{}),
					),
				route.NewGroup("/skus").Tag("Region SKU").
					AddRoutes(
						route.GET("").Doc("list skus").
							To(a.ListRegionSKUs).
							Parameters(pagesParams...).
							Parameters(
								route.QueryParameter("device-name",
									"filter by device name. e.g. device-name=A100").Optional(),
								route.QueryParameter("resource-name",
									"filter by resource name. e.g. resource-name=cpu").Optional().
									In("cpu", "gpu", "sgpu"),
							).
							Response([]SKU{}),
						route.POST("").Doc("create sku").
							To(a.CreateRegionSKU).
							Parameters(
								route.BodyParameter("body", SKU{}),
							).
							Response(SKU{}),
						route.GET("/{sku}").Doc("get sku").
							To(a.GetRegionSKU).
							Parameters(
								route.PathParameter("sku", "sku name")).
							Response(SKU{}),
						route.DELETE("/{sku}").Doc("delete sku").
							Parameters(
								route.PathParameter("sku", "sku name")).
							To(a.DeleteRegionSKU),
						route.PUT("/{sku}").Doc("update sku").
							To(a.UpdateRegionSKU).
							Parameters(
								route.PathParameter("sku", "sku name")).
							Response(SKU{}),
					),
				route.NewGroup("/queues").Tag("Region Queue").
					AddRoutes(
						route.GET("/{queue}").Doc("get queue").
							To(a.GetRegionQueue).
							Parameters(
								route.PathParameter("queue", "queue name")).
							Response(Queue{}),
					),
				route.NewGroup("/priority").Tag("Region Queue").
					AddRoutes(
						route.GET("").Doc("list region priority").
							To(a.ListPriority).
							Response([]Priority{}),
						route.POST("").Doc("create region priority").
							To(a.CreateUpdatePriority).
							Parameters(
								route.BodyParameter("body", Priority{}),
							).
							Response([]Priority{}),
						route.GET("/{priority}").Doc("get region priority").
							Parameters(
								route.PathParameter("priority", "priority name"),
							).
							To(a.GetRegionPriority).
							Response(Priority{}),
						route.PUT("/{priority}").Doc("update region priority").
							To(a.CreateUpdatePriority).
							Parameters(
								route.PathParameter("priority", "priority name"),
								route.BodyParameter("body", Priority{}),
							).
							Response(Priority{}),
						route.DELETE("/{priority}").Doc("delete region priority").
							To(a.DeleteRegionPriority).
							Parameters(
								route.PathParameter("priority", "priority name"),
							).
							Response(Priority{}),
					),

				// region shared storage
				route.NewGroup("/datasets").Tag("Region Public Dataset").
					AddRoutes(
						route.GET("").Doc("list datasets").To(a.ListPublicDataSets).
							Parameters(pagesParams...).
							Parameters(sharedParams...).
							Response([]DataSet{}),
						route.GET("/{dataset}").Doc("get dataset").
							To(a.GetRegionDataSet).
							Response(DataSet{}).
							Parameters(
								route.PathParameter("dataset", "dataset name"),
							),
					),
				route.NewGroup("/modelsets").Tag("Region Public Modelset").AddRoutes(
					route.GET("").Doc("list modelsets").To(a.ListPublicModelSets).
						Parameters(pagesParams...).
						Parameters(sharedParams...).
						Response([]ModelSet{}),
					route.GET("/{modelset}").Doc("get modelset").
						To(a.GetPublicModelSet).
						Response(ModelSet{}).
						Parameters(
							route.PathParameter("modelset", "modelset name"),
						),
				),
				route.NewGroup("/tenants").Tag("Region Tenant").
					AddRoutes(
						route.GET("").Doc("list tenants").
							To(a.ListRegionTenants).
							Response([]RegionTenant{}),
						route.POST("").Doc("create tenant").
							To(a.CreateRegionTenant).
							Parameters(
								route.BodyParameter("tenant", RegionTenant{})).
							Response(RegionTenant{}),
						route.GET("/{tenant}").Doc("get tenant").
							To(a.GetRegionTenant).
							Response(RegionTenant{}).
							Parameters(
								route.PathParameter("tenant", "tenant name")).
							Response(RegionTenant{}),
						route.PUT("/{tenant}").Doc("update tenant").
							To(a.UpdateRegionTenant).
							Parameters(
								route.PathParameter("tenant", "tenant name"),
								route.BodyParameter("tenant", RegionTenant{})).
							Response(RegionTenant{}),
						route.DELETE("/{tenant}").Doc("delete tenant").
							To(a.DeleteRegionTenant).
							Parameters(
								route.PathParameter("tenant", "tenant name")),
					),
				route.NewGroup("/summary").Tag("Region Statistics").AddRoutes(
					route.GET("").To(a.SummaryCluster).Response(Summary{}),
					route.GET("/{resource}").To(a.SummaryResource).
						Parameters(route.PathParameter("resource", "resource name").In("cpu", "memory", "gpu", "job")).
						Response(ResourceSummary{}),
				),
				route.NewGroup("/capacity").Tag("Region Capacity").AddRoutes(
					route.GET("").To(a.SummaryClusterCapacity).Response(ClusterCapacity{}),
				),
				route.NewGroup("/nodes").Tag("Region Node").AddSubGroup(
					route.NewGroup("/{node}/pods").Tag("Region Node Pod").
						Parameters(route.PathParameter("node", "node name")).
						AddRoutes(
							route.GET("").Doc("list pods on node").
								Parameters(
									route.QueryParameter("tenant", "filter by tenant").Optional(),
									route.QueryParameter("queue", "filter by queue").Optional(),
									route.QueryParameter("sku", "filter by  sku").Optional(),
								).
								To(a.ListRegionNodePods),
						),
				),
			),
		route.NewGroup("/tenants/{tenant}/regions/{region}").
			Parameters(
				route.PathParameter("region", "region name"),
				route.PathParameter("tenant", "tenant name")).
			AddSubGroup(
				route.NewGroup("/codesets").Tag("Tenant Codeset").
					AddRoutes(
						route.GET("").Doc("list codesets").
							To(a.ListReginTenantCodeSets).
							Parameters(
								route.QueryParameter("search", "search codeset by name").Optional(),
								route.QueryParameter("label-selector", "filter by label selector").Optional(),
							).
							Response([]CodeSet{}).
							Parameters(pagesParams...),
						route.GET("/{codeset}").Doc("get codeset").
							To(a.GetCodeSet).
							Parameters(
								route.PathParameter("codeset", "codeset name")).
							Response(CodeSet{}),
						route.POST("").Doc("create codeset").
							To(a.CreateCodeSet).
							Parameters(
								route.BodyParameter("codeset", CodeSet{})).
							Response(CodeSet{}),
						route.PUT("/{codeset}").Doc("update codeset").
							To(a.UpdateCodeSet).
							Parameters(
								route.PathParameter("codeset", "codeset name"),
								route.BodyParameter("codeset", CodeSet{})).
							Response(CodeSet{}),
						route.DELETE("/{codeset}").Doc("delete codeset").
							To(a.DeleteCodeSet).
							Parameters(
								route.PathParameter("codeset", "codeset name")),
					),
				route.NewGroup("/datasets").Tag("Tenant Dataset").
					AddRoutes(
						route.GET("").Doc("list datasets").
							To(a.ListDataSets).
							Parameters(
								route.QueryParameter("search", "search dataset by name").Optional(),
								route.QueryParameter("label-selector", "filter by label selector").Optional(),
							).
							Response([]DataSet{}).
							Parameters(pagesParams...),
						route.GET("/{dataset}*").Doc("get dataset").
							To(a.GetRegionDataSet).
							Response(DataSet{}).
							Parameters(
								route.PathParameter("dataset", "dataset name")),
						route.POST("").Doc("create dataset").
							To(a.CreateDataSet).
							Response(DataSet{}).
							Parameters(
								route.BodyParameter("dataset", DataSet{})),
						route.PUT("/{dataset}*").Doc("update dataset").
							To(a.UpdateDataSet).
							Response(DataSet{}).
							Parameters(
								route.PathParameter("dataset", "dataset name"),
								route.BodyParameter("dataset", DataSet{})),
						route.DELETE("/{dataset}*").Doc("delete dataset").
							To(a.DeleteDataSet).
							Parameters(
								route.PathParameter("dataset", "dataset name")),
						route.POST("/{dataset}*:recache").Doc("recache dataset").
							To(a.ReCacheDataSet).
							Parameters(
								route.PathParameter("dataset", "dataset name")),
					),
				route.NewGroup("/modelsets").Tag("Tenant Modelset").
					AddRoutes(
						route.GET("").Doc("list modelsets").
							To(a.ListModelSets).
							Parameters(
								route.QueryParameter("search", "search modelset by name").Optional(),
								route.QueryParameter("label-selector", "filter by label selector").Optional(),
							).
							Parameters(pagesParams...).
							Response([]ModelSet{}),
						route.GET("/{modelset}*").Doc("get modelset").
							To(a.GetModelSet).
							Parameters(
								route.PathParameter("modelset", "modelset name")).
							Response(ModelSet{}),
						route.POST("").Doc("create modelset").
							To(a.CreateModelSet).
							Parameters(
								route.BodyParameter("modelset", ModelSet{})).
							Response(ModelSet{}),
						route.PUT("/{modelset}*").Doc("update modelset").
							To(a.UpdateModelSet).
							Parameters(
								route.PathParameter("modelset", "modelset name"),
								route.BodyParameter("modelset", ModelSet{})).
							Response(ModelSet{}),
						route.DELETE("/{modelset}*").Doc("delete modelset").
							To(a.DeleteModelSet).
							Parameters(
								route.PathParameter("modelset", "modelset name")),
						route.POST("/{modelset}*:recache").Doc("recache modelset").
							To(a.ReCacheModelSet).
							Parameters(
								route.PathParameter("modelset", "modelset name")),
					),
				// nolint: dupl
				route.NewGroup("/workspaces").Tag("Tenant Workspace").AddRoutes(
					route.GET("").Doc("list workspaces").
						To(a.ListWorkspaces).
						Parameters(pagesParams...).
						Parameters(
							route.QueryParameter("search", "search workspace by name").Optional(),
							route.QueryParameter("label-selector", "filter by label selector").Optional(),
						).
						Response([]Workspace{}),
					route.GET("/{workspace}").Doc("get workspace").
						To(a.GetWorkspace).
						Parameters(
							route.PathParameter("workspace", "workspace name")).
						Response(Workspace{}),
					route.POST("").Doc("create workspace").
						To(a.CreateWorkspace).
						Parameters(
							route.BodyParameter("workspace", Workspace{})).
						Response(Workspace{}),
					route.PUT("/{workspace}").Doc("update workspace").
						To(a.UpdateWorkspace).
						Parameters(
							route.PathParameter("workspace", "workspace name"),
							route.BodyParameter("workspace", Workspace{}),
						).
						Response(Workspace{}),
					route.DELETE("/{workspace}").Doc("delete workspace").
						To(a.DeleteWorkspace).
						Parameters(
							route.PathParameter("workspace", "workspace name")),
				),
				// nolint: dupl
				route.NewGroup("/outputs").Tag("Tenant Output").AddRoutes(
					route.GET("").Doc("list outputs").
						To(a.ListOutputs).
						Parameters(pagesParams...).
						Parameters(
							route.QueryParameter("search", "search workspace by name").Optional(),
							route.QueryParameter("label-selector", "filter by label selector").Optional(),
						).
						Response([]Output{}),
					route.GET("/{output}").Doc("get output").
						To(a.GetOutput).
						Parameters(
							route.PathParameter("output", "output name")).
						Response(Output{}),
					route.POST("").Doc("create output").
						To(a.CreateOutput).
						Parameters(
							route.BodyParameter("output", Output{})).
						Response(Output{}),
					route.PUT("/{output}").Doc("update output").
						To(a.UpdateOutput).
						Parameters(
							route.PathParameter("output", "output name"),
							route.BodyParameter("output", Output{}),
						).
						Response(Output{}),
					route.DELETE("/{output}").Doc("delete output").
						To(a.DeleteOutput).
						Parameters(
							route.PathParameter("output", "output name")),
				),
				route.NewGroup("/summary").Tag("Tenant Statistics").AddRoutes(
					route.GET("").To(a.Summary).Response(Summary{}),
					route.GET("/{resource}").To(a.SummaryResource).
						Parameters(route.PathParameter("resource", "resource name").In("cpu", "memory", "gpu", "job")).
						Response(ResourceSummary{}),
				),
				route.NewGroup("/jobs").Tag("Tenant Job").
					AddRoutes(
						route.GET("").Doc("list jobs").
							To(a.ListJobs).
							Parameters(
								route.QueryParameter("kind", "filter by job kind").In("training", "modeling"),
								route.QueryParameter("phase", "filter by job phase").In("Pending", "Running", "Completed", "Failed"),
								route.QueryParameter("creator", "filter by job creator"),
							).
							Parameters(pagesParams...).
							Response(Job{}),
						route.POST("").Doc("create job").
							To(a.CreateJob).
							Parameters(
								route.QueryParameter("kind", "job kind").In("training", "modeling")).
							Parameters(
								route.BodyParameter("job", Job{})).
							Response(Job{}),
						route.GET("/{job}").Doc("get job").
							To(a.GetJob).
							Parameters(
								route.PathParameter("job", "job name")).
							Response(Job{}),
						route.DELETE("/{job}").Doc("delete job").
							To(a.DeleteJob).
							Parameters(
								route.PathParameter("job", "job name")),
						route.POST("/{job}:start").Doc("start job").
							To(a.StartJob).
							Parameters(
								route.PathParameter("job", "job name")).
							Response(Job{}),
						route.PUT("/{job}").Doc("update job").
							To(a.UpdateJob).
							Parameters(
								route.PathParameter("job", "job name"),
								route.BodyParameter("job", Job{}),
							).
							Response(Job{}),
						route.POST("/{job}:stop").Doc("stop job").
							To(a.StopJob).
							Parameters(
								route.PathParameter("job", "job name")).
							Response(Job{}),
						route.GET("/{job}/pods").Doc("list job  pods").
							Parameters(
								route.PathParameter("job", "job name")).
							To(a.ListJobVersionPods).
							Response(JobPods{}),
						route.GET("/{job}/mounts").Doc("list job mounts").
							Parameters(
								route.PathParameter("job", "job name")).
							To(a.ListJobMounts).
							Response(JobMounts{}),
					),
				route.NewGroup("/visualconfig").Tag("VisualConfig").
					AddRoutes(
						route.GET("").Doc("list visualconfig").
							To(a.ListVisualConfig).
							Parameters(pagesParams...).
							Response(VisualConfig{}),
						route.GET("/{name}").Doc("get visualconfig").
							To(a.GetVisualConfig).
							Response(VisualConfig{}),
						route.POST("").Doc("create visualconfig").
							To(a.CreateVisualConfig).
							Response(VisualConfig{}),
						route.PUT("/{name}").Doc("update visualconfig").
							To(a.UpdateVisualConfig).
							Response(VisualConfig{}),
						route.DELETE("/{name}").Doc("delete visualconfig").
							To(a.DeleteVisualConfig).
							Response(VisualConfig{}),
					),
				route.NewGroup("/storageset-jobs").Tag("StorageSetJob").
					AddRoutes(
						route.GET("").Doc("list storageset-jobs").
							To(a.ListStorageSetJobs).
							Parameters(pagesParams...).
							Parameters(
								route.QueryParameter("storageset-kinds", "filter by storageset kind").In("dataset", "modelset"),
								route.QueryParameter("exclude-kinds", "filter out job kind,split by ','. example: Default,Modelx"),
								route.QueryParameter("storageset-name", "filter by storageset name"),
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
								route.PathParameter("kind", "storageset kind").In("dataset", "modelset"),
								route.PathParameter("name", "storageset name"),
								route.BodyParameter("body", StorageSetJob{}),
							),
						route.PUT("/{kind}/{name}*@{job}").Doc("add storageset jobs").
							To(a.ApplyStorageSetDownloader).
							Parameters(
								route.PathParameter("kind", "storageset kind").In("dataset", "modelset"),
								route.PathParameter("name", "storageset name"),
								route.BodyParameter("body", StorageSetJob{}),
							),
						route.DELETE("/{kind}/{name}*@{job}").Doc("remove storageset jobs").
							To(a.DeleteStorageSetDownloader).
							Parameters(
								route.PathParameter("modelset", "modelset name")),
					),
			),
		route.NewGroup("/tenants").Tag("Tenants").
			AddRoutes(
				route.GET("").Doc("list tenants").
					To(a.ListTenants).
					Response([]Tenant{}).
					Parameters(pagesParams...),
				route.POST("").Doc("create tenant").
					To(a.CreateTenant).
					Parameters(
						route.BodyParameter("tenant", Tenant{})).
					Response(Tenant{}),
				route.GET("/{tenant}").Doc("get tenant").
					To(a.GetTenant).
					Parameters(
						route.PathParameter("tenant", "tenant name")).
					Response(Tenant{}),
				route.PUT("/{tenant}").Doc("update tenant").
					To(a.UpdateTenant).
					Parameters(
						route.PathParameter("tenant", "tenant name"),
						route.BodyParameter("tenant", Tenant{})).
					Response(Tenant{}),
				route.DELETE("/{tenant}").Doc("delete tenant").
					To(a.DeleteTenant).
					Parameters(
						route.PathParameter("tenant", "tenant name")),
			),

		route.NewGroup("/tenants/{tenant}").
			Parameters(
				route.PathParameter("tenant", "tenant name")).
			AddSubGroup(
				route.NewGroup("/images-selectors").Tag("Tenant Images").
					AddRoutes(
						route.GET("").Doc("list image selectors").
							To(a.ListImageSelectors).
							Response([]ImageSelector{}),
					),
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
				route.NewGroup("/region-status").Tag("Tenant Region Enable").
					AddRoutes(
						route.GET("/{region}").Doc("check region enabled status").
							To(a.GetRegionTenantStatus).
							Parameters(
								route.PathParameter("region", "region name"),
							).Response(RegionStatus{}),
					),
			),
		route.NewGroup("/tools").Tag("Tools").AddRoutes(
			route.POST("/test-image-auth").Doc("test image auth").
				Parameters(
					route.BodyParameter("body", TestImageAuthRequest{}),
				).
				To(a.TestImageAuth).
				Response("ok"),
		),
	)
}
