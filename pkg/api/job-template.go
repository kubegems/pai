package api

import (
	"context"
	"errors"
	"net/http"

	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/kube-openapi/pkg/validation/spec"
	route "kubegems.io/library/rest/api"
	"kubegems.io/library/rest/request"
	"kubegems.io/library/rest/response"
	"kubegems.io/pai/pkg/apis/pai"
	"kubegems.io/pai/pkg/service"
	"kubegems.io/pai/pkg/storage"
)

type JobTemplate struct {
	Base   `json:",inline"`
	Kind   string `json:"kind,omitempty"`
	Config Config `json:"config,omitempty"`
}

type Config struct {
	Image           string      `json:"image,omitempty"`
	Schema          spec.Schema `json:"schema,omitempty"`
	CommandTemplate string      `json:"commandTemplate,omitempty"`
}

func (a *API) ListJobTemplate(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a.on(w, r, func(ctx context.Context) (any, error) {
			labelssel, err := labels.Parse(request.Query(r, "label-selector", labels.Everything().String()))
			if err != nil {
				return nil, err
			}
			total := int64(0)
			opts := []storage.ListOption{
				storage.WithLabelSelector(labelssel),
				storage.WithTotal(&total),
			}
			listopts := request.GetListOptions(r)
			opts = append(opts, storage.WithListOptions(listopts)...)
			list := []JobTemplate{}
			if err := a.service.Storage().
				On(service.CondEqual("kind", kind)).
				List(r.Context(), &list, opts...); err != nil {
				return nil, err
			}
			paged := response.Page[JobTemplate]{
				List:  list,
				Total: total,
				Page:  int64(listopts.Page),
				Size:  int64(listopts.Size),
			}
			return paged, nil
		})
	}
}

func (a *API) GetJobTemplate(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a.on(w, r, func(ctx context.Context) (any, error) {
			name := request.Path(r, "name", "")
			obj := &JobTemplate{}
			if err := a.service.Storage().
				On(service.CondEqual("kind", kind)).
				Get(ctx, name, obj); err != nil {
				return nil, err
			}
			return obj, nil
		})
	}
}

type PreviewJobTemplate struct {
	Command string `json:"command"`
}

func (a *API) PreviewJobTemplate(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a.on(w, r, func(ctx context.Context) (any, error) {
			values := &map[string]any{}
			if err := request.Body(r, values); err != nil {
				return nil, err
			}
			name := request.Path(r, "name", "")
			if name == "" {
				return nil, errors.New("name is required")
			}
			obj := &JobTemplate{}
			if err := a.service.Storage().
				On(service.CondEqual("kind", kind)).
				Get(ctx, name, obj); err != nil {
				return nil, err
			}
			template := obj.Config.CommandTemplate
			if template == "" {
				return "", nil
			}
			rendered, err := RunGoTemplate(ctx, template, values)
			if err != nil {
				return nil, err
			}
			return PreviewJobTemplate{Command: rendered}, nil
		})
	}
}

func (a *API) CreateJobTemplate(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a.on(w, r, func(ctx context.Context) (any, error) {
			obj := &JobTemplate{}
			if err := request.Body(r, obj); err != nil {
				return nil, err
			}
			if err := a.service.Storage().
				On(service.CondEqual("kind", kind)).
				Create(ctx, obj); err != nil {
				return nil, err
			}
			return obj, nil
		})
	}
}

func (a *API) UpdateJobTemplate(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a.on(w, r, func(ctx context.Context) (any, error) {
			name := request.Path(r, "name", "")
			if name == "" {
				return nil, errors.New("name is required")
			}
			obj := &JobTemplate{}
			if err := request.Body(r, obj); err != nil {
				return nil, err
			}
			if name != obj.GetName() {
				return nil, errors.New("name in path and body not match")
			}
			if err := a.service.Storage().
				On(service.CondEqual("kind", kind)).
				Update(ctx, obj); err != nil {
				return nil, err
			}
			return obj, nil
		})
	}
}

func (a *API) DeleteJobTemplate(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a.on(w, r, func(ctx context.Context) (any, error) {
			obj := &JobTemplate{}
			name := request.Path(r, "name", "")
			if name == "" {
				return nil, errors.New("name is required")
			}
			obj.SetName(name)
			if err := a.service.Storage().
				On(service.CondEqual("kind", kind)).
				Delete(ctx, obj); err != nil {
				return nil, err
			}
			return obj, nil
		})
	}
}

func (a *API) routeJobTemplateGroups() []*route.Group {
	allowdJobKinds := map[string]string{
		"training":  pai.JobKindTraining,
		"inference": pai.JobKindInference,
		"modeling":  pai.JobKindModeling,
	}
	groups := make([]*route.Group, 0, len(allowdJobKinds))
	for routeKind, kind := range allowdJobKinds {
		groups = append(groups, a.routeJobTemplateForKind(routeKind, kind))
	}
	return groups
}

func (a *API) routeJobTemplateForKind(routeKind string, kind string) *route.Group {
	return route.NewGroup("/"+routeKind).Tag("Job Template").
		AddRoutes(
			route.GET("").Doc("list JobTemplate").
				Parameters().
				To(a.ListJobTemplate(kind)).
				Response([]JobTemplate{}),
			route.POST("").Doc("create JobTemplate").
				To(a.CreateJobTemplate(kind)).
				Parameters(
					route.BodyParameter("body", JobTemplate{})).
				Response(JobTemplate{}),
			route.POST("/{name}:preview").Doc("create JobTemplate").
				To(a.PreviewJobTemplate(kind)).
				Parameters(
					route.BodyParameter("body", map[string]any{})).
				Response(PreviewJobTemplate{}),
			route.GET("/{name}").Doc("get JobTemplate").
				To(a.GetJobTemplate(kind)).
				Parameters(
					route.PathParameter("name", "JobTemplate name")).
				Response(JobTemplate{}),
			route.DELETE("/{name}").Doc("delete JobTemplate").
				To(a.DeleteJobTemplate(kind)).
				Parameters(
					route.PathParameter("name", "JobTemplate name")),
			route.PUT("/{name}").Doc("update JobTemplate").
				To(a.UpdateJobTemplate(kind)).
				Parameters(
					route.PathParameter("name", "JobTemplate name"),
					route.BodyParameter("body", JobTemplate{}),
				).
				Response(JobTemplate{}),
		)
}
