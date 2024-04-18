package api

import (
	"context"
	"errors"
	"net/http"

	"k8s.io/apimachinery/pkg/labels"
	route "kubegems.io/library/rest/api"
	"kubegems.io/library/rest/request"
	"kubegems.io/pai/pkg/apis/pai"
	"kubegems.io/pai/pkg/service"
)

const (
	EnvironmentTemplateKindConda string = "conda"
)

type DevelopEnvironment struct {
	Base   `json:",inline"`
	Kind   string                    `json:"kind"`
	Config EnvironmentTemplateConfig `json:"config"`
}

type EnvironmentTemplateConfig map[string]string

func (a *API) ListEnvironmentTemplates(resp http.ResponseWriter, req *http.Request) {
	a.on(resp, req, func(ctx context.Context) (any, error) {
		items := []DevelopEnvironment{}
		if err := a.service.Storage().List(ctx, &items); err != nil {
			return nil, err
		}
		region := request.Query(req, "region", "")
		if region == "" {
			return items, nil
		}
		return a.fillRegionEnvironmentTemplateStatus(ctx, region, items)
	})
}

type EnvironmentTemplateWithStatus struct {
	StorageSet `json:",inline"`
	Enabled    bool `json:"enabled"`
}

func (a *API) fillRegionEnvironmentTemplateStatus(
	ctx context.Context, region string, list []DevelopEnvironment,
) ([]any, error) {
	// select all shared conda template from system tenant
	items, err := a.service.ListStorageSet(ctx, region, service.StorageSetKindWorkspace, service.ListOptions{
		Tenant: SystemTenantName,
		Selector: labels.SelectorFromSet(labels.Set{
			pai.LabelStorageSetWorkspaceCatalog: pai.LabelStorageSetWorkspaceCatalogCondaTemplate,
		}),
	})
	if err != nil {
		return nil, err
	}
	enabledMap := make(map[string]StorageSet)
	for _, item := range items {
		enabledMap[item.Name] = item
	}
	ret := make([]any, 0, len(enabledMap))
	for _, li := range list {
		if val, ok := enabledMap[li.Name]; ok {
			ret = append(ret, EnvironmentTemplateWithStatus{
				StorageSet: val,
				Enabled:    true,
			})
		} else {
			ret = append(ret, li)
		}
	}
	return ret, nil
}

func (a *API) GetEnvironmentTemplate(resp http.ResponseWriter, req *http.Request) {
	a.on(resp, req, func(ctx context.Context) (any, error) {
		obj := &DevelopEnvironment{}
		name := request.Path(req, "name", "")
		if err := a.service.Storage().Get(ctx, name, obj); err != nil {
			return nil, err
		}
		return obj, nil
	})
}

func (a *API) CreateEnvironmentTemplate(resp http.ResponseWriter, req *http.Request) {
	a.on(resp, req, func(ctx context.Context) (any, error) {
		obj := &DevelopEnvironment{}
		if err := request.Body(req, obj); err != nil {
			return nil, err
		}
		if obj.Kind == "" {
			obj.Kind = EnvironmentTemplateKindConda
		}
		if err := a.service.Storage().Create(ctx, obj); err != nil {
			return nil, err
		}
		return obj, nil
	})
}

func (a *API) UpdateEnvironmentTemplate(w http.ResponseWriter, r *http.Request) {
	a.on(w, r, func(ctx context.Context) (any, error) {
		obj := &DevelopEnvironment{}
		name := request.Path(r, "name", "")
		if name == "" {
			return nil, errors.New("name is required")
		}
		if err := request.Body(r, obj); err != nil {
			return nil, err
		}
		if name != obj.GetName() {
			return nil, errors.New("name in path and body not match")
		}
		if err := a.service.Storage().Update(ctx, obj); err != nil {
			return nil, err
		}
		return obj, nil
	})
}

func (a *API) DeleteEnvironmentTemplate(w http.ResponseWriter, r *http.Request) {
	a.on(w, r, func(ctx context.Context) (any, error) {
		obj := &DevelopEnvironment{}
		name := request.Path(r, "name", "")
		if name == "" {
			return nil, errors.New("name is required")
		}
		obj.SetName(name)
		if err := a.service.Storage().Delete(ctx, obj); err != nil {
			return nil, err
		}
		return obj, nil
	})
}

// nolint dup
func (a *API) routeEnvironmentTemplates() *route.Group {
	return route.NewGroup("/develop-environment-templates").Tag("DevelopEnvironmentTemplate").
		AddRoutes(
			route.GET("").Doc("list template").
				Parameters(
					route.QueryParameter("region", "include status in region").Optional(),
				).
				To(a.ListEnvironmentTemplates).
				Response([]EnvironmentTemplateWithStatus{}),
			route.POST("").Doc("create template").
				To(a.CreateEnvironmentTemplate).
				Parameters(
					route.BodyParameter("template", DevelopEnvironment{})).
				Response(DevelopEnvironment{}),
			route.GET("/{name}").Doc("get template").
				To(a.GetEnvironmentTemplate).
				Parameters(
					route.PathParameter("template", "template name")).
				Response(DevelopEnvironment{}),
			route.DELETE("/{name}").Doc("delete template").
				To(a.DeleteEnvironmentTemplate).
				Parameters(
					route.PathParameter("template", "template name")),
			route.PUT("/{name}").Doc("update template").
				To(a.UpdateEnvironmentTemplate).
				Parameters(
					route.PathParameter("template", "template name"),
					route.BodyParameter("template", DevelopEnvironment{}),
				).
				Response(DevelopEnvironment{}),
		)
}
