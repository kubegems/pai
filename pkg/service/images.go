package service

import (
	"context"
	"encoding/base64"
	"net/http"

	"k8s.io/apimachinery/pkg/labels"
	"kubegems.io/library/rest/response"
	"kubegems.io/pai/pkg/apis/pai"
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
	ImageForAll       ImageFor = ImageFor("")
	ImageForModeling  ImageFor = ImageFor(JobKindModeling)
	ImageForTraining  ImageFor = ImageFor(JobKindTraining)
	ImageForInference ImageFor = ImageFor(JobKindInference)
)

type ImageAuth struct {
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
}

func (a ImageAuth) Base64BasicAuthString() string {
	return base64.StdEncoding.EncodeToString([]byte(a.Username + ":" + a.Password))
}

type ImageConfig struct {
	Annotations map[string]string `json:"annotations,omitempty"`
	ImageAuth   ImageAuth         `json:"auth,omitempty"`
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
	Selector  labels.Selector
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
	if err := m.s.On(conds...).List(ctx, &list, storage.WithLabelSelector(options.Selector)); err != nil {
		return nil, err
	}
	return list, nil
}

func (m *CoreService) ApplyImages(ctx context.Context, tenant string, framework *Image) error {
	framework.Tenant = tenant
	if framework.For == "" {
		framework.For = ImageForAll
	}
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
