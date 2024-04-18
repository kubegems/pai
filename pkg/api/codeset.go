package api

import (
	"context"
	"errors"
	"net/http"

	route "kubegems.io/library/rest/api"
	"kubegems.io/library/rest/request"
	"kubegems.io/pai/pkg/service"
)

type CodeSet struct {
	Base          `json:",inline"`
	CodeSetConfig `json:"config"`
}

type CodeSetConfig map[string]string

type CodeSetwithStatus struct {
	StorageSet `json:",inline"`
	Enabled    bool `json:"enabled"`
}

func (a *API) ListGlobalCodeset(resp http.ResponseWriter, req *http.Request) {
	a.on(resp, req, func(ctx context.Context) (any, error) {
		list := []CodeSet{}
		if err := a.service.Storage().List(req.Context(), &list); err != nil {
			return nil, err
		}
		region := request.Query(req, "region", "")
		if region == "" {
			return list, nil
		}
		return a.fillGlobalCodesetsStatus(ctx, region, list)
	})
}

func (a *API) CreateGlobalCodeset(resp http.ResponseWriter, req *http.Request) {
	a.on(resp, req, func(ctx context.Context) (any, error) {
		obj := &CodeSet{}
		if err := request.Body(req, obj); err != nil {
			return nil, err
		}
		if err := a.service.Storage().Create(ctx, obj); err != nil {
			return nil, err
		}
		return obj, nil
	})
}

func (a *API) UpdateGlobalCodeset(w http.ResponseWriter, r *http.Request) {
	a.on(w, r, func(ctx context.Context) (any, error) {
		name := request.Path(r, "name", "")
		if name == "" {
			return nil, errors.New("name is required")
		}
		obj := &CodeSet{}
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

func (a *API) GetGlobalCodeset(resp http.ResponseWriter, req *http.Request) {
	a.on(resp, req, func(ctx context.Context) (any, error) {
		name := request.Path(req, "name", "")
		obj := &CodeSet{}
		if err := a.service.Storage().Get(ctx, name, obj); err != nil {
			return nil, err
		}
		return obj, nil
	})
}

func (a *API) DeleteGlobalCodeset(w http.ResponseWriter, r *http.Request) {
	a.on(w, r, func(ctx context.Context) (any, error) {
		obj := &CodeSet{}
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

func (a *API) fillGlobalCodesetsStatus(ctx context.Context, region string, items []CodeSet) ([]any, error) {
	list, _ := a.service.ListStorageSet(ctx, region, service.StorageSetKindCodeset,
		service.ListOptions{
			Tenant: SystemTenantName,
		})

	enabledMap := make(map[string]StorageSet)
	for _, set := range list {
		enabledMap[set.Name] = set
	}
	result := make([]any, len(items))
	for i, item := range items {
		val, ok := enabledMap[item.Name]
		if ok {
			result[i] = CodeSetwithStatus{
				StorageSet: val,
				Enabled:    true,
			}
		} else {
			result[i] = item
		}
	}
	return result, nil
}

// nolint dup
func (a *API) routeCodesetTemplate() *route.Group {
	return route.NewGroup("/codesets").Tag("CodeSet").
		AddRoutes(
			route.GET("").Doc("list CodeSet").
				Parameters(
					route.QueryParameter("region", "include status in region").Optional(),
				).
				To(a.ListGlobalCodeset).
				Response([]CodeSetwithStatus{}),
			route.POST("").Doc("create CodeSet").
				To(a.CreateGlobalCodeset).
				Parameters(
					route.BodyParameter("CodeSet", CodeSet{})).
				Response(CodeSet{}),
			route.GET("/{name}").Doc("get CodeSet").
				To(a.GetGlobalCodeset).
				Parameters(
					route.PathParameter("CodeSet", "CodeSet name")).
				Response(CodeSet{}),
			route.DELETE("/{name}").Doc("delete CodeSet").
				To(a.DeleteGlobalCodeset).
				Parameters(
					route.PathParameter("CodeSet", "CodeSet name")),
			route.PUT("/{name}").Doc("update CodeSet").
				To(a.UpdateGlobalCodeset).
				Parameters(
					route.PathParameter("CodeSet", "CodeSet name"),
					route.BodyParameter("CodeSet", CodeSet{}),
				).
				Response(CodeSet{}),
		)
}
