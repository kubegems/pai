package api

import (
	"context"
	"net/http"
	"time"

	"kubegems.io/library/rest/auth"
	"kubegems.io/library/rest/request"
	"kubegems.io/library/rest/response"
	"kubegems.io/pai/pkg/service"
)

type Base service.Base

func SetCreatorFromContext(ctx context.Context, into any) {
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
		options.Sort = "name"
	}
	return response.PageFromListOptions(list, options,
		func(job T) string { return job.GetName() },
		func(job T) time.Time { return job.GetTime() })
}
