package api

import (
	"context"
	"errors"
	"net/http"

	"k8s.io/apimachinery/pkg/labels"
	route "kubegems.io/library/rest/api"
	"kubegems.io/library/rest/request"
	"kubegems.io/library/rest/response"
	"kubegems.io/pai/pkg/service"
	"kubegems.io/pai/pkg/storage"
)

type StorageSetTemplate struct {
	Base   `json:",inline"`
	Kind   service.StorageSetKind   `json:"kind"`
	Config service.StorageSetConfig `json:"config"`
}

func (s StorageSetTemplate) ToStorageset() StorageSet {
	return StorageSet{
		Base:   s.Base,
		Kind:   s.Kind,
		Config: s.Config,
	}
}

type StorageSetwithStatus struct {
	StorageSetTemplate `json:",inline"`
	Instance           *StorageSet `json:"instance"`
}

func (a *API) ListStorageSetTemplate(resp http.ResponseWriter, req *http.Request) {
	a.onsskind(resp, req, func(ctx context.Context, kind string) (any, error) {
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

func (a *API) CreateStorageSetTemplate(resp http.ResponseWriter, req *http.Request) {
	a.onsskind(resp, req, func(ctx context.Context, kind string) (any, error) {
		obj := &StorageSetTemplate{}
		if err := request.Body(req, obj); err != nil {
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

func (a *API) UpdateStorageSetTemplate(w http.ResponseWriter, r *http.Request) {
	a.onsskind(w, r, func(ctx context.Context, kind string) (any, error) {
		name := request.Path(r, "name", "")
		if name == "" {
			return nil, errors.New("name is required")
		}
		obj := &StorageSetTemplate{}
		if err := request.Body(r, obj); err != nil {
			return nil, err
		}
		if name != obj.GetName() {
			return nil, errors.New("name in path and body not match")
		}
		if err := a.service.Storage().
			On(service.CondEqual("kind", kind)).
			Update(ctx, obj); err != nil {
			return nil, err
		}
		return obj, nil
	})
}

func (a *API) GetStorageSetTemplate(resp http.ResponseWriter, req *http.Request) {
	a.onsskind(resp, req, func(ctx context.Context, kind string) (any, error) {
		name := request.Path(req, "name", "")
		obj := &StorageSetTemplate{}
		if err := a.service.Storage().
			On(service.CondEqual("kind", kind)).
			Get(ctx, name, obj); err != nil {
			return nil, err
		}
		return obj, nil
	})
}

func (a *API) DeleteStorageSetTemplate(w http.ResponseWriter, r *http.Request) {
	a.onsskind(w, r, func(ctx context.Context, kind string) (any, error) {
		obj := &StorageSetTemplate{}
		name := request.Path(r, "name", "")
		if name == "" {
			return nil, errors.New("name is required")
		}
		obj.SetName(name)
		if err := a.service.Storage().
			On(service.CondEqual("kind", kind)).
			Delete(ctx, obj); err != nil {
			return nil, err
		}
		return obj, nil
	})
}

func (a *API) fillStorageSetTemplateStatus(
	ctx context.Context, kind string, region string, sel labels.Selector, items []StorageSetTemplate,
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

func (a *API) routeStorageSetTemplates() *route.Group {
	return route.NewGroup("/{kind}").Tag("StorageSetTemplate").
		Parameters(
			route.PathParameter("kind", "StorageSet kind").In(
				string(service.StorageSetKindWorkspace),
				string(service.StorageSetKindModelset),
				string(service.StorageSetKindDataset),
				string(service.StorageSetKindCodeset),
			),
		).
		AddRoutes(
			route.GET("").Doc("list StorageSetTemplate").
				Parameters(
					route.QueryParameter("region", "include status in region").Optional(),
					route.QueryParameter("label-selector", "filter by label selector").Optional(),
				).
				To(a.ListStorageSetTemplate).
				Response([]StorageSetwithStatus{}),
			route.POST("").Doc("create StorageSetTemplate").
				To(a.CreateStorageSetTemplate).
				Parameters(
					route.BodyParameter("body", StorageSetTemplate{})).
				Response(StorageSetTemplate{}),
			route.GET("/{name}").Doc("get StorageSetTemplate").
				To(a.GetStorageSetTemplate).
				Parameters(
					route.PathParameter("name", "StorageSetTemplate name")).
				Response(StorageSetTemplate{}),
			route.DELETE("/{name}").Doc("delete StorageSet").
				To(a.DeleteStorageSetTemplate).
				Parameters(
					route.PathParameter("name", "StorageSetTemplate name")),
			route.PUT("/{name}").Doc("update StorageSet").
				To(a.UpdateStorageSetTemplate).
				Parameters(
					route.PathParameter("name", "StorageSetTemplate name"),
					route.BodyParameter("body", StorageSetTemplate{}),
				).
				Response(StorageSetTemplate{}),
		)
}
