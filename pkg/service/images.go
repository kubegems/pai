package service

import (
	"context"

	"kubegems.io/pai/pkg/storage"
)

type Image struct {
	Base      `json:",inline"`
	Tenant    string      `json:"tenant"` // tenant name, empty means public
	Image     string      `json:"image"`
	Public    bool        `json:"public"`    // public framework to all tenants
	Framework string      `json:"framework"` // framework name, e.g. tensorflow, pytorch, etc.
	For       ImageFor    `json:"for"`       // image used for what, e.g. job, notebook, etc.
	Config    ImageConfig `json:"config"`    // optional config for image
}

type ImageFor JobKind

const (
	ImageForAll      ImageFor = ImageFor("")
	ImageForModeling ImageFor = ImageFor(JobKindModeling)
	ImageForTraining ImageFor = ImageFor(JobKindTraining)
)

type ImageConfig struct {
	Annotations map[string]string `json:"annotations,omitempty"`
	Ports       []ImagePort       `json:"ports,omitempty"`
	Tags        []string          `json:"tags,omitempty"`
}

type ImagePort struct {
	Name string `json:"name,omitempty"`
	Port int32  `json:"port,omitempty"`
}

type ListImagesOptions struct {
	Public    bool
	For       JobKind
	Framework string
}

func (m *CoreService) ListImages(ctx context.Context, tenant string, options ListImagesOptions) ([]Image, error) {
	conds := []storage.Condition{}
	if options.Public {
		conds = append(conds, CondEqual("public", true))
	} else {
		conds = append(conds, CondEqual("tenant", tenant))
	}
	if options.For != "" {
		conds = append(conds, CondIn("for", ImageForAll, string(options.For)))
	}
	if options.Framework != "" {
		conds = append(conds, CondEqual("framework", options.Framework))
	}
	list := []Image{}
	if err := m.s.On(conds...).List(ctx, &list); err != nil {
		return nil, err
	}
	return list, nil
}

func (m *CoreService) ApplyImages(ctx context.Context, tenant string, framework *Image) error {
	framework.Tenant = tenant
	if framework.For == "" {
		framework.For = ImageForAll
	}
	return applyStorage(ctx, m.s.On(CondEqual("tenant", tenant)), framework.Name, framework)
}

func (m *CoreService) DeleteImages(ctx context.Context, tenant, name string) error {
	return m.s.On(CondEqual("tenant", tenant)).Delete(ctx, name, &Image{})
}

func (m *CoreService) GetImage(ctx context.Context, tenant, name string) (*Image, error) {
	image := &Image{}
	if err := m.s.On(CondEqual("tenant", tenant)).Get(ctx, name, image); err != nil {
		return nil, err
	}
	return image, nil
}
