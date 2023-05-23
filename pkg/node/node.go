package node

import (
	"context"

	"github.com/go-logr/logr"
	liblog "kubegems.io/library/log"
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
	ctx = logr.NewContext(ctx, liblog.Logger)
	if err := RunNodeAnnotator(ctx, options.NodeName); err != nil {
		return err
	}
	<-ctx.Done()
	return nil
}
