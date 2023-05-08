package node

import (
	"context"

	"github.com/go-logr/logr"
	"kubegems.io/kubegems/pkg/log"
)

type Options struct {
	NodeName string `json:"nodeName,omitempty"`
}

func NewDefaultOptions() *Options {
	return &Options{
		NodeName: "",
	}
}

func Run(ctx context.Context, options *Options) error {
	ctx = logr.NewContext(ctx, log.LogrLogger)
	if err := RunNodeAnnotator(ctx, options.NodeName); err != nil {
		return err
	}
	<-ctx.Done()
	return nil
}
