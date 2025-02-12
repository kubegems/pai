package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"k8s.io/apimachinery/pkg/labels"
	route "kubegems.io/library/rest/api"
	"kubegems.io/library/rest/request"
	"kubegems.io/library/rest/response"
	"kubegems.io/pai/pkg/apis/pai"
	"kubegems.io/pai/pkg/service"
	"kubegems.io/pai/pkg/storage"
)

type JobTemplate = service.JobTemplate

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
			return a.service.GetJobTemplate(ctx, kind, request.Path(r, "name", ""))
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
			if err := a.service.UpdateJobTemplate(ctx, obj); err != nil {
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

var AllowdTemplateJobKinds = map[string]string{
	"modeling":  pai.JobKindModeling,
	"inference": pai.JobKindInference,
	"training":  pai.JobKindTraining,
	"llm":       pai.JobsKindLLM,
}

func (a *API) routeJobTemplateGroups() []*route.Group {
	groups := make([]*route.Group, 0, len(AllowdTemplateJobKinds))
	for routeKind, kind := range AllowdTemplateJobKinds {
		groups = append(groups, a.routeJobTemplateForKind(routeKind, kind))
	}
	return groups
}

func (a *API) routeJobTemplateForKind(routeKind string, kind string) *route.Group {
	return route.NewGroup("/"+routeKind).Tag("Job Template").
		AddRoutes(
			route.GET("").Doc("list JobTemplate").
				Parameters(pagesParams...).
				To(a.ListJobTemplate(kind)).
				Response([]JobTemplate{}),
			route.POST("").Doc("create JobTemplate").
				To(a.CreateJobTemplate(kind)).
				Parameters(
					route.BodyParameter("body", JobTemplate{})).
				Response(JobTemplate{}),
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

func (a *API) CreateTemplateJob(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a.onTenantRegion(w, r, func(ctx context.Context, tenant, region string) (any, error) {
			data := &TemplateJob{}
			if err := request.Body(r, data); err != nil {
				return nil, err
			}
			data.Kind = kind
			if err := a.service.CreateTemplateJob(ctx, region, data); err != nil {
				return nil, err
			}
			return data, nil
		})
	}
}

func (a *API) UpdateTemplateJob(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a.onTenantRegion(w, r, func(ctx context.Context, tenant, region string) (any, error) {
			data := &TemplateJob{}
			if err := request.Body(r, data); err != nil {
				return nil, err
			}
			name := request.Path(r, "name", "")
			if data.Name != name {
				return nil, fmt.Errorf("name in path [%s] not equal to name in body [%s]", name, data.Name)
			}
			data.Kind = kind
			if err := a.service.UpdateTemplateJob(ctx, region, data); err != nil {
				return nil, err
			}
			return data, nil
		})
	}
}

func (a *API) GetTemplateJob(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a.onTenantRegion(w, r, func(ctx context.Context, tenant, region string) (any, error) {
			name := request.Path(r, "name", "")
			return a.service.GetTemplateJob(ctx, region, tenant, name)
		})
	}
}

func (a *API) CreateTemplateJobEvaluation(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a.onTenantRegion(w, r, func(ctx context.Context, tenant, region string) (any, error) {
			name := request.Path(r, "name", "")
			job, err := a.service.GetJob(ctx, region, tenant, name)
			if err != nil {
				return nil, err
			}
			return a.service.CreateTemplateJobEvaluation(ctx, region, job)
		})
	}
}

func (a *API) GetTemplateJobEvaluation(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a.onTenantRegion(w, r, func(ctx context.Context, tenant, region string) (any, error) {
			name := request.Path(r, "name", "")
			job, err := a.service.GetJob(ctx, region, tenant, name)
			if err != nil {
				return nil, err
			}
			evaljob, err := a.service.GetTemplateJobEvaluation(ctx, region, job)
			if err != nil {
				return map[string]any{}, nil
			}
			return evaljob, nil
		})
	}
}

func (a *API) DeleteTemplateJobEvaluation(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a.onTenantRegion(w, r, func(ctx context.Context, tenant, region string) (any, error) {
			name := request.Path(r, "name", "")
			job, err := a.service.GetJob(ctx, region, tenant, name)
			if err != nil {
				return nil, err
			}
			if err := a.service.DeleteTemplateJobEvaluation(ctx, region, job); err != nil {
				return map[string]any{}, nil
			}
			return "ok", nil
		})
	}
}

type TemplateJob = service.TemplateJob

func (a *API) routeTenantRegionTemplateJobGroups() []*route.Group {
	groups := make([]*route.Group, 0, len(AllowdTemplateJobKinds))
	for routeKind, kind := range AllowdTemplateJobKinds {
		groups = append(groups, a.routeTemplateJob(routeKind, kind))
	}
	return groups
}

func (a *API) routeTemplateJob(routeKind string, kind string) *route.Group {
	return route.NewGroup("/"+routeKind+"-jobs").
		Tag("Create Job from JobTemplate").
		AddRoutes(
			route.POST("").Doc("create job from JobTemplate").
				To(a.CreateTemplateJob(kind)).
				Parameters(
					route.BodyParameter("body", TemplateJob{}),
				).
				Response(TemplateJob{}),
			route.PUT("/{name}").Doc("create job from JobTemplate").
				To(a.UpdateTemplateJob(kind)).
				Parameters(
					route.BodyParameter("body", TemplateJob{}),
				).
				Response(TemplateJob{}),
			route.GET("/{name}").Doc("get job template").
				To(a.GetTemplateJob(kind)).
				Response(TemplateJob{}),
			route.POST("/{name}/evaluation").Doc("create JobTemplate evaluation").
				To(a.CreateTemplateJobEvaluation(kind)).
				Response(TemplateJob{}),
			route.GET("/{name}/evaluation").Doc("Get JobTemplate evaluation").
				To(a.GetTemplateJobEvaluation(kind)).
				Response(TemplateJob{}),
			route.DELETE("/{name}/evaluation").Doc("Delete JobTemplate evaluation").
				To(a.DeleteTemplateJobEvaluation(kind)),
		)
}
