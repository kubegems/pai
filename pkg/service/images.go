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

package service

import (
	"context"
	"encoding/base64"
	"net/http"

	"golang.org/x/exp/maps"
	"k8s.io/apimachinery/pkg/labels"
	"kubegems.io/library/rest/response"
	"kubegems.io/pai/pkg/apis/pai"
	"kubegems.io/pai/pkg/storage"
)

type Image struct {
	Base   `json:",inline"`
	Tenant string      `json:"tenant"` // tenant name, empty means public
	Image  string      `json:"image"`
	Public bool        `json:"public"` // public framework to all tenants
	Config ImageConfig `json:"config"` // optional config for image
}

type ImageAuth struct {
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
}

func (a ImageAuth) Base64BasicAuthString() string {
	return base64.StdEncoding.EncodeToString([]byte(a.Username + ":" + a.Password))
}

type ImageConfig struct {
	ImageAuth ImageAuth   `json:"auth,omitempty"`
	Ports     []ImagePort `json:"ports,omitempty"`
	Tags      []string    `json:"tags,omitempty"`
}

type ImagePort struct {
	Name string `json:"name,omitempty"`
	Port int32  `json:"port,omitempty"`
}

type ListImagesOptions struct {
	Public   bool
	Selector labels.Selector
}

type ImageSelector struct {
	Name   string   `json:"name"`   // selector key
	Values []string `json:"values"` // available values for this selector
}

func (m *CoreService) ListImageSelector(ctx context.Context,
	tenant string, options ListImagesOptions,
) ([]ImageSelector, error) {
	conds := []storage.Condition{}
	if tenant != "" {
		conds = append(conds, CondEqual("tenant", tenant))
	}
	if options.Public {
		conds = append(conds, CondEqual("public", true))
	}
	list := []Image{}
	if err := m.s.On(conds...).List(ctx, &list,
		storage.WithLabelSelector(options.Selector),
		storage.WithFields("labels"),
	); err != nil {
		return nil, err
	}
	labels := map[string]map[string]struct{}{}
	for _, image := range list {
		for k, v := range image.Labels {
			if _, ok := labels[k]; !ok {
				labels[k] = map[string]struct{}{}
			}
			labels[k][v] = struct{}{}
		}
	}
	selectors := make([]ImageSelector, 0, len(labels))
	for k, v := range labels {
		selectors = append(selectors, ImageSelector{
			Name:   k,
			Values: maps.Keys(v),
		})
	}
	return selectors, nil
}

func (m *CoreService) ListImages(ctx context.Context, tenant string, options ListImagesOptions) ([]Image, error) {
	conds := []storage.Condition{}
	conds = append(conds, CondEqual("tenant", tenant))
	if options.Public {
		conds = append(conds, CondEqual("public", true))
	}
	list := []Image{}
	if err := m.s.On(conds...).List(ctx, &list, storage.WithLabelSelector(options.Selector)); err != nil {
		return nil, err
	}
	return list, nil
}

func (m *CoreService) ApplyImages(ctx context.Context, tenant string, framework *Image) error {
	framework.Tenant = tenant
	if framework.Public {
		if framework.Config.ImageAuth.Password != "" {
			return response.NewStatusErrorMessage(http.StatusBadRequest, "public image should not have auth info")
		}
		delete(framework.Annotations, pai.AnnotationImageAuth)
	}
	if framework.Annotations == nil {
		framework.Annotations = map[string]string{}
	}
	if framework.Config.ImageAuth.Password != "" {
		framework.Annotations[pai.AnnotationImageAuth] = framework.Config.ImageAuth.Base64BasicAuthString()
	}
	return applyStorage(ctx, m.s.On(CondEqual("tenant", tenant)), framework)
}

func (m *CoreService) DeleteImages(ctx context.Context, tenant, name string) error {
	return m.s.On(CondEqual("tenant", tenant)).Delete(ctx, &Image{Base: Base{Name: name}})
}

func (m *CoreService) GetImage(ctx context.Context, tenant, name string) (*Image, error) {
	image := &Image{}
	if err := m.s.On(CondEqual("tenant", tenant)).Get(ctx, name, image); err != nil {
		return nil, err
	}
	return image, nil
}
