// Copyright 2025 The Kubegems Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package api

import (
	"context"
	"fmt"
	"net/http"

	"k8s.io/apimachinery/pkg/labels"
	"kubegems.io/pai/pkg/service"
	"kubegems.io/pai/pkg/storage"
	"xiaoshiai.cn/common/rest/api"
	route "xiaoshiai.cn/common/rest/api"
)

type StorageSetTemplate = service.StorageSetTemplate

type StorageSetwithStatus struct {
	StorageSetTemplate `json:",inline"`
	Instance           *StorageSet `json:"instance"`
}

func (a *API) ListStorageSetTemplate(kind service.StorageSetKind) http.HandlerFunc {
	return func(resp http.ResponseWriter, req *http.Request) {
		a.on(resp, req, func(ctx context.Context) (any, error) {
			labelssel, err := labels.Parse(api.Query(req, "label-selector", labels.Everything().String()))
			if err != nil {
				return nil, err
			}
			total := int64(0)
			opts := []storage.ListOption{
				storage.WithLabelSelector(labelssel),
				storage.WithTotal(&total),
			}
			listopts := api.GetListOptions(req)
			opts = append(opts, storage.WithListOptions(listopts)...)
			list := []StorageSetTemplate{}
			if err := a.service.Storage().
				On(service.CondEqual("kind", kind)).
				List(req.Context(), &list, opts...); err != nil {
				return nil, err
			}
			region := api.Query(req, "region", "")
			if region == "" {
				paged := Page[StorageSetTemplate]{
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
				return Page[StorageSetwithStatus]{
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
			if err := api.Body(r, obj); err != nil {
				return nil, err
			}
			setSystemPublic(obj)
			if err := a.service.Storage().
				On(service.CondEqual("kind", kind)).
				Create(ctx, obj); err != nil {
				return nil, err
			}
			return obj, nil
		})
	}
}

func setSystemPublic(obj *StorageSetTemplate) {
	obj.Public = true
	obj.IsSystem = true
}

func (a *API) UpdateStorageSetTemplate(kind service.StorageSetKind) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a.onStorageSet(w, r, func(ctx context.Context, ss *StorageSet) (any, error) {
			obj := &StorageSetTemplate{}
			if err := api.Body(r, obj); err != nil {
				return nil, err
			}
			if ss.Name != obj.GetName() {
				return nil, fmt.Errorf("name in body [%s] not match in path [%s]", obj.GetName(), ss.Name)
			}
			setSystemPublic(obj)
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
		a.onStorageSet(w, r, func(ctx context.Context, ss *StorageSet) (any, error) {
			obj := &StorageSetTemplate{}
			if err := a.service.Storage().
				On(service.CondEqual("kind", kind)).
				Get(ctx, ss.Name, obj); err != nil {
				return nil, err
			}
			return obj, nil
		})
	}
}

func (a *API) DeleteStorageSetTemplate(kind service.StorageSetKind) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a.onStorageSet(w, r, func(ctx context.Context, ss *StorageSet) (any, error) {
			obj := &StorageSetTemplate{}
			obj.SetName(ss.Name)
			if err := a.service.Storage().
				On(service.CondEqual("kind", kind)).
				Delete(ctx, obj); err != nil {
				return nil, err
			}
			return obj, nil
		})
	}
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

func (a *API) routeStorageSetTemplateGroups() []api.Group {
	allowdStoragestKinds := map[string]service.StorageSetKind{
		"codesets":   service.StorageSetKindCodeset,
		"datasets":   service.StorageSetKindDataset,
		"workspaces": service.StorageSetKindWorkspace,
		"modelsets":  service.StorageSetKindModelset,
		"condas":     service.StorageSetKindConda,
	}
	groups := make([]api.Group, 0, len(allowdStoragestKinds))
	for routeKind, kind := range allowdStoragestKinds {
		groups = append(groups, a.routeStorageSetTemplatesForKind(routeKind, kind))
	}
	return groups
}

func (a *API) routeStorageSetTemplatesForKind(routeKind string, kind service.StorageSetKind) api.Group {
	return route.NewGroup("/"+routeKind).Tag("StorageSetTemplate").
		Route(
			route.GET("").Doc("list StorageSetTemplate").
				Param(pagesParams...).
				Param(route.QueryParam("region", "include status in region").Optional()).
				To(a.ListStorageSetTemplate(kind)).
				Response([]StorageSetwithStatus{}),
			route.POST("").Doc("create StorageSetTemplate").
				To(a.CreateStorageSetTemplate(kind)).
				Param(
					route.BodyParam("body", StorageSetTemplate{})).
				Response(StorageSetTemplate{}),
			route.GET("/{name}").Doc("get StorageSetTemplate").
				To(a.GetStorageSetTemplate(kind)).
				Param(
					route.PathParam("name", "StorageSetTemplate name")).
				Response(StorageSetTemplate{}),
			route.DELETE("/{name}").Doc("delete StorageSet").
				To(a.DeleteStorageSetTemplate(kind)).
				Param(
					route.PathParam("name", "StorageSetTemplate name")),
			route.PUT("/{name}").Doc("update StorageSet").
				To(a.UpdateStorageSetTemplate(kind)).
				Param(
					route.PathParam("name", "StorageSetTemplate name"),
					route.BodyParam("body", StorageSetTemplate{}),
				).
				Response(StorageSetTemplate{}),
		)
}
