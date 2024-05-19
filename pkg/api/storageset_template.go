package api

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"unicode/utf8"

	"k8s.io/apimachinery/pkg/labels"
	route "kubegems.io/library/rest/api"
	"kubegems.io/library/rest/request"
	"kubegems.io/library/rest/response"
	"kubegems.io/pai/pkg/service"
	"kubegems.io/pai/pkg/storage"
)

type StorageSetTemplate struct {
	Base        `json:",inline"`
	Kind        service.StorageSetKind   `json:"kind"`
	Downloaders service.Downloaders      `json:"downloaders"`
	Config      StorageSetTemplateConfig `json:"config"`
}

type StorageSetTemplateConfig map[string]any

type StorageSetwithStatus struct {
	StorageSetTemplate `json:",inline"`
	Instance           *StorageSet `json:"instance"`
}

func (a *API) ListStorageSetTemplate(kind service.StorageSetKind) http.HandlerFunc {
	return func(resp http.ResponseWriter, req *http.Request) {
		a.on(resp, req, func(ctx context.Context) (any, error) {
			labelssel, err := labels.Parse(request.Query(req, "label-selector", labels.Everything().String()))
			if err != nil {
				return nil, err
			}
			total := int64(0)
			opts := []storage.ListOption{
				storage.WithLabelSelector(labelssel),
				storage.WithTotal(&total),
			}
			listopts := request.GetListOptions(req)
			opts = append(opts, storage.WithListOptions(listopts)...)
			list := []StorageSetTemplate{}
			if err := a.service.Storage().
				On(service.CondEqual("kind", kind)).
				List(req.Context(), &list, opts...); err != nil {
				return nil, err
			}
			region := request.Query(req, "region", "")
			if region == "" {
				paged := response.Page[StorageSetTemplate]{
					List:  list,
					Total: total,
					Page:  int64(listopts.Page),
					Size:  int64(listopts.Size),
				}
				return paged, nil
			} else {
				items, err := a.fillStorageSetTemplateStatus(ctx, kind, region, labelssel, list)
				if err != nil {
					return nil, err
				}
				return response.Page[StorageSetwithStatus]{
					List:  items,
					Total: total,
					Page:  int64(listopts.Page),
					Size:  int64(listopts.Size),
				}, nil
			}
		})
	}
}

func (a *API) CreateStorageSetTemplate(kind service.StorageSetKind) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a.on(w, r, func(ctx context.Context) (any, error) {
			obj := &StorageSetTemplate{}
			if err := request.Body(r, obj); err != nil {
				return nil, err
			}
			if err := a.service.Storage().
				On(service.CondEqual("kind", kind)).
				Create(ctx, obj); err != nil {
				return nil, err
			}
			return obj, nil
		})
	}
}

func (a *API) UpdateStorageSetTemplate(kind service.StorageSetKind) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a.onb64name(w, r, func(ctx context.Context, name string) (any, error) {
			obj := &StorageSetTemplate{}
			if err := request.Body(r, obj); err != nil {
				return nil, err
			}
			if name != obj.GetName() {
				return nil, fmt.Errorf("name in body [%s] not match in path [%s]", obj.GetName(), name)
			}
			if err := a.service.Storage().
				On(service.CondEqual("kind", kind)).
				Update(ctx, obj); err != nil {
				return nil, err
			}
			return obj, nil
		})
	}
}

func (a *API) GetStorageSetTemplate(kind service.StorageSetKind) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a.onb64name(w, r, func(ctx context.Context, name string) (any, error) {
			obj := &StorageSetTemplate{}
			if err := a.service.Storage().
				On(service.CondEqual("kind", kind)).
				Get(ctx, name, obj); err != nil {
				return nil, err
			}
			return obj, nil
		})
	}
}

func (a *API) DeleteStorageSetTemplate(kind service.StorageSetKind) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a.onb64name(w, r, func(ctx context.Context, name string) (any, error) {
			obj := &StorageSetTemplate{}
			obj.SetName(name)
			if err := a.service.Storage().
				On(service.CondEqual("kind", kind)).
				Delete(ctx, obj); err != nil {
				return nil, err
			}
			return obj, nil
		})
	}
}

func (a *API) onb64name(w http.ResponseWriter, r *http.Request,
	fun func(ctx context.Context, name string) (any, error),
) {
	a.on(w, r, func(ctx context.Context) (any, error) {
		name := request.Path(r, "name", "")
		if name == "" {
			return nil, errors.New("name is required")
		}
		// if name contains a '/' , front pass it in base64 encoding
		if b64dec, err := base64.StdEncoding.DecodeString(name); err == nil && utf8.Valid(b64dec) {
			name = string(b64dec)
		}
		return fun(ctx, name)
	})
}

func (a *API) fillStorageSetTemplateStatus(
	ctx context.Context, kind service.StorageSetKind, region string, sel labels.Selector, items []StorageSetTemplate,
) ([]StorageSetwithStatus, error) {
	list, _ := a.service.ListStorageSet(ctx,
		region,
		service.StorageSetKind(kind),
		service.ListOptions{Tenant: SystemTenantName, Shared: true, Selector: sel})

	enabledMap := make(map[string]*StorageSet)
	for i, set := range list {
		enabledMap[set.Name] = &list[i]
	}
	result := make([]StorageSetwithStatus, len(items))
	for i, item := range items {
		if val, ok := enabledMap[item.Name]; ok {
			result[i] = StorageSetwithStatus{StorageSetTemplate: item, Instance: val}
		} else {
			result[i] = StorageSetwithStatus{StorageSetTemplate: item}
		}
	}
	return result, nil
}

func (a *API) routeStorageSetTemplateGroups() []*route.Group {
	allowdStoragestKinds := map[string]service.StorageSetKind{
		"codesets":   service.StorageSetKindCodeset,
		"datasets":   service.StorageSetKindDataset,
		"workspaces": service.StorageSetKindWorkspace,
		"modelsets":  service.StorageSetKindModelset,
		"condas":     service.StorageSetKindConda,
	}
	groups := make([]*route.Group, 0, len(allowdStoragestKinds))
	for routeKind, kind := range allowdStoragestKinds {
		groups = append(groups, a.routeStorageSetTemplatesForKind(routeKind, kind))
	}
	return groups
}

func (a *API) routeStorageSetTemplatesForKind(routeKind string, kind service.StorageSetKind) *route.Group {
	return route.NewGroup("/"+routeKind).Tag("StorageSetTemplate").
		AddRoutes(
			route.GET("").Doc("list StorageSetTemplate").
				Parameters(pagesParams...).
				Parameters(route.QueryParameter("region", "include status in region").Optional()).
				To(a.ListStorageSetTemplate(kind)).
				Response([]StorageSetwithStatus{}),
			route.POST("").Doc("create StorageSetTemplate").
				To(a.CreateStorageSetTemplate(kind)).
				Parameters(
					route.BodyParameter("body", StorageSetTemplate{})).
				Response(StorageSetTemplate{}),
			route.GET("/{name}").Doc("get StorageSetTemplate").
				To(a.GetStorageSetTemplate(kind)).
				Parameters(
					route.PathParameter("name", "StorageSetTemplate name")).
				Response(StorageSetTemplate{}),
			route.DELETE("/{name}").Doc("delete StorageSet").
				To(a.DeleteStorageSetTemplate(kind)).
				Parameters(
					route.PathParameter("name", "StorageSetTemplate name")),
			route.PUT("/{name}").Doc("update StorageSet").
				To(a.UpdateStorageSetTemplate(kind)).
				Parameters(
					route.PathParameter("name", "StorageSetTemplate name"),
					route.BodyParameter("body", StorageSetTemplate{}),
				).
				Response(StorageSetTemplate{}),
		)
}
