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

package node

import (
	"context"
	"fmt"

	"github.com/go-logr/logr"
	"golang.org/x/sync/errgroup"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	"k8s.io/client-go/tools/clientcmd"
	"kubegems.io/pai/pkg/apis/pai"
	"sigs.k8s.io/controller-runtime/pkg/client"
	liblog "xiaoshiai.cn/common/log"
)

type Options struct {
	NodeName string `json:"nodeName,omitempty"`
}

func NewDefaultOptions() *Options {
	return &Options{
		NodeName: "",
	}
}

type AnnotationAndLabels struct {
	Annotation map[string]string
	Labels     map[string]string
}

type NodeAnnotator interface {
	Process(ctx context.Context, update chan<- AnnotationAndLabels) error
}

type NodeAnnotatorFunc func(ctx context.Context, update chan<- AnnotationAndLabels) error

func (f NodeAnnotatorFunc) Process(ctx context.Context, update chan<- AnnotationAndLabels) error {
	return f(ctx, update)
}

func Run(ctx context.Context, options *Options) error {
	ctx = logr.NewContext(ctx, liblog.DefaultLogger)
	if options.NodeName == "" {
		return fmt.Errorf("nodename is empty")
	}
	cli, err := NewClient()
	if err != nil {
		return err
	}
	updater, err := NewNodeUpdater(cli, options.NodeName)
	if err != nil {
		return err
	}
	ans := []NodeAnnotator{
		NodeAnnotatorFunc(JuicefsCacheFunc),
		NewCPUInfoAnnotator(cli, options.NodeName),
	}
	return updater.Run(ctx, ans...)
}

type DefaultNodeUpdater struct {
	Client   client.Client
	NodeName string
	Changes  chan AnnotationAndLabels
}

func NewNodeUpdater(cli client.Client, nodename string) (*DefaultNodeUpdater, error) {
	return &DefaultNodeUpdater{
		Client:   cli,
		NodeName: nodename,
		Changes:  make(chan AnnotationAndLabels, 5),
	}, nil
}

func NewClient() (client.Client, error) {
	cfg, err := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(
		clientcmd.NewDefaultClientConfigLoadingRules(), nil).ClientConfig()
	if err != nil {
		return nil, err
	}
	return client.New(cfg, client.Options{})
}

func (d *DefaultNodeUpdater) Run(ctx context.Context, annotators ...NodeAnnotator) error {
	eg, ctx := errgroup.WithContext(ctx)
	for _, annotator := range annotators {
		eg.Go(func() error {
			return annotator.Process(ctx, d.Changes)
		})
	}
	eg.Go(func() error {
		return d.Consume(ctx)
	})
	return eg.Wait()
}

func (d *DefaultNodeUpdater) Consume(ctx context.Context) error {
	log := logr.FromContextOrDiscard(ctx).WithName("node-updater")
	for {
		select {
		case <-ctx.Done():
			return nil
		case an := <-d.Changes:
			log.V(5).Info("update node", "annotation", an.Annotation, "labels", an.Labels)
			node := &corev1.Node{}
			if err := d.Client.Get(ctx, client.ObjectKey{Name: d.NodeName}, node); err != nil {
				return err
			}
			original := node.DeepCopy()
			pai.MergeLabelsAnnotations(node, an.Labels, an.Annotation)
			if equality.Semantic.DeepEqual(original, node) {
				continue
			}
			log.Info("update node labels and annotations", "node", node.Name, "changes", an)
			if err := d.Client.Update(ctx, node); err != nil {
				return err
			}
		}
	}
}
