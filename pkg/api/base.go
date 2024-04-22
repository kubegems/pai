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
	"strings"
	"time"

	"golang.org/x/exp/slices"
	"kubegems.io/library/rest/api"
	"kubegems.io/library/rest/request"
	"kubegems.io/library/rest/response"
	"kubegems.io/pai/pkg/service"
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
		setter.SetCreator(api.UsernameFromContext(ctx))
	}
}

type NameTimed = service.NameTimed

func PageBase[T NameTimed](r *http.Request, list []T) response.Page[T] {
	options := request.GetListOptions(r)
	if options.Sort == "" {
		options.Sort = DefaultSort
	}
	return response.PageFromListOptions(list, options,
		func(t T) string { return t.GetName() },
		func(t T) time.Time { return t.GetCreatedAt() })
}

func PageBaseOptions[T NameTimed](list []T, options request.ListOptions) response.Page[T] {
	return response.PageFromListOptions(list, options,
		func(t T) string { return t.GetName() },
		func(t T) time.Time { return t.GetCreatedAt() })
}

func PageBaseSort[T NameTimed](list []T, options request.ListOptions, sortfun func(a, b T) int) response.Page[T] {
	getname := func(job T) string { return job.GetName() }
	filter := response.SearchNameFunc(options.Search, getname)
	return response.PageFrom(list, options.Page, options.Size, filter, sortfun)
}

func SortBase[T NameTimed](r *http.Request, list []T) []T {
	options := request.GetListOptions(r)
	if options.Sort == "" {
		options.Sort = DefaultSort
	}
	slices.SortFunc(list, response.SortByFunc(options.Sort,
		func(t T) string { return t.GetName() },
		func(t T) time.Time { return t.GetCreatedAt() }))
	return list
}

func (a *API) on(resp http.ResponseWriter, req *http.Request, fun func(ctx context.Context) (any, error)) {
	data, err := fun(req.Context())
	if err != nil {
		response.Error(resp, err)
	}
	if data != nil {
		response.OK(resp, data)
	}
}

func (a *API) onsskind(resp http.ResponseWriter, req *http.Request,
	fun func(ctx context.Context, kind string) (any, error),
) {
	kind := request.Path(req, "kind", "")
	if kind == "" {
		response.Error(resp, fmt.Errorf("kind is empty"))
		return
	}
	allowdKinds := []string{
		"codesets",
		"datasets",
		"workspaces",
		"modelsets",
	}
	if !slices.Contains(allowdKinds, kind) {
		response.Error(resp, fmt.Errorf("kind %s not allowed, allowed: %v", kind, allowdKinds))
		return
	}
	singularKind := strings.TrimSuffix(kind, "s")
	a.on(resp, req, func(ctx context.Context) (any, error) {
		return fun(ctx, singularKind)
	})
}
