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
	"net/http"
	"time"

	"golang.org/x/exp/slices"
	"kubegems.io/pai/pkg/service"
	"xiaoshiai.cn/common/rest/api"
)

const DefaultSort = "time-"

type Base = service.Base

func SetCreatorFromContext(ctx context.Context, into any) {
	if crator, ok := into.(interface{ GetCreator() string }); ok {
		if crator.GetCreator() != "" {
			return
		}
	}
	if setter, ok := into.(interface{ SetCreator(name string) }); ok {
		setter.SetCreator(service.UsernameFromContext(ctx))
	}
}

type NameTimed = service.NameTimed

func PageBase[T NameTimed](r *http.Request, list []T) Page[T] {
	options := api.GetListOptions(r)
	if options.Sort == "" {
		options.Sort = DefaultSort
	}
	return PageFromListOptions(list, options,
		func(t T) string { return t.GetName() },
		func(t T) time.Time { return t.GetCreatedAt() })
}

func PageBaseOptions[T NameTimed](list []T, options api.ListOptions) Page[T] {
	return PageFromListOptions(list, options,
		func(t T) string { return t.GetName() },
		func(t T) time.Time { return t.GetCreatedAt() })
}

func PageBaseSort[T NameTimed](list []T, options api.ListOptions, sortfun func(a, b T) int) Page[T] {
	getname := func(job T) string { return job.GetName() }
	filter := api.SearchNameFunc(options.Search, getname)
	return PageFrom(list, options.Page, options.Size, filter, sortfun)
}

func SortBase[T NameTimed](r *http.Request, list []T) []T {
	options := api.GetListOptions(r)
	if options.Sort == "" {
		options.Sort = DefaultSort
	}
	slices.SortFunc(list, api.SortByFunc(options.Sort,
		func(t T) string { return t.GetName() },
		func(t T) time.Time { return t.GetCreatedAt() }))
	return list
}

func (a *API) on(resp http.ResponseWriter, req *http.Request, fun func(ctx context.Context) (any, error)) {
	data, err := fun(req.Context())
	if err != nil {
		api.Error(resp, err)
		return
	}
	if data != nil {
		api.Success(resp, data)
	}
}

func (a *API) onTenantRegion(resp http.ResponseWriter, req *http.Request,
	fun func(ctx context.Context, tenant, region string) (any, error),
) {
	a.on(resp, req, func(ctx context.Context) (any, error) {
		region, tenant := api.Path(req, "region", ""), api.Path(req, "tenant", "")
		return fun(ctx, tenant, region)
	})
}
