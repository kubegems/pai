package api

import (
	"context"

	"kubegems.io/library/rest/auth"
	"kubegems.io/pai/pkg/service"
)

type Base service.Base

func SetCreatorFromContext(ctx context.Context, into any) {
	if setter, ok := into.(interface{ SetCreator(string) }); ok {
		setter.SetCreator(auth.UsernameFromContext(ctx))
	}
}
