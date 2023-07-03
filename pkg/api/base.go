package api

import (
	"context"
	"net/http"
	"time"

	"golang.org/x/exp/slices"
	"kubegems.io/library/rest/auth"
	"kubegems.io/library/rest/request"
	"kubegems.io/library/rest/response"
	"kubegems.io/pai/pkg/service"
)

const DefaultSort = "time-"

type Base service.Base

func SetCreatorFromContext(ctx context.Context, into any) {
	if crator, ok := into.(interface{ GetCreator() string }); ok {
		if crator.GetCreator() != "" {
			return
		}
	}
	if setter, ok := into.(interface{ SetCreator(string) }); ok {
		setter.SetCreator(auth.UsernameFromContext(ctx))
	}
}

type NameTimed interface {
	GetName() string
	GetTime() time.Time
}

var _ NameTimed = service.Base{}

func PageBase[T NameTimed](r *http.Request, list []T) response.Page[T] {
	options := request.GetListOptions(r)
	if options.Sort == "" {
		options.Sort = DefaultSort
	}
	return response.PageFromListOptions(list, options,
		func(t T) string { return t.GetName() },
		func(t T) time.Time { return t.GetTime() })
}

func PageBaseOptions[T NameTimed](list []T, options request.ListOptions) response.Page[T] {
	return response.PageFromListOptions(list, options,
		func(t T) string { return t.GetName() },
		func(t T) time.Time { return t.GetTime() })
}

func PageBaseSort[T NameTimed](list []T, options request.ListOptions, sortfun func(a, b T) bool) response.Page[T] {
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
		func(t T) time.Time { return t.GetTime() }))
	return list
}
