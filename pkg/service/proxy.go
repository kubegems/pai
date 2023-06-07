package service

import (
	"context"
	"net/http"
)

func (s *CoreService) Tansport(ctx context.Context, region string) (http.RoundTripper, error) {
	return s.c.Transport(region)
}
