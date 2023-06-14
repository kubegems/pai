package api

import (
	"context"
	"fmt"
	"net/http"

	"go.mongodb.org/mongo-driver/mongo"
	route "kubegems.io/library/rest/api"
	"kubegems.io/library/rest/request"
	"kubegems.io/pai/pkg/index/repository"
)

type ModelsAPI struct {
	ModelRepository   *repository.ModelsRepository
	CommentRepository *repository.CommentsRepository
	SourcesRepository *repository.SourcesRepository
}

func NewModelsAPI(ctx context.Context, db *mongo.Database) (*ModelsAPI, error) {
	sources := repository.NewSourcesRepository(db)
	models := repository.NewModelsRepository(db)
	api := &ModelsAPI{
		ModelRepository:   models,
		CommentRepository: repository.NewCommentsRepository(db),
		SourcesRepository: sources,
	}
	if err := api.InitSchemas(ctx); err != nil {
		return nil, fmt.Errorf("init schemas: %v", err)
	}
	return api, nil
}

func (m *ModelsAPI) InitSchemas(ctx context.Context) error {
	if err := m.SourcesRepository.InitSchema(ctx); err != nil {
		return err
	}
	if err := m.ModelRepository.InitSchema(ctx); err != nil {
		return err
	}
	if err := m.CommentRepository.InitSchema(ctx); err != nil {
		return err
	}
	return nil
}

func ParseCommonListOptions(r *http.Request) repository.CommonListOptions {
	listopts := request.GetListOptions(r)
	return repository.CommonListOptions{
		Page:   int64(listopts.Page),
		Size:   int64(listopts.Size),
		Sort:   listopts.Sort,
		Search: request.Query(r, "search", ""),
	}
}

func (m *ModelsAPI) RegisterRoute(rg *route.Group) {
	rg.AddSubGroup(
		// admin
		m.registerAdminRoute(),
		route.NewGroup("/sources").Tag("sources").
			AddRoutes(
				route.GET("").To(m.ListSources).Doc("List sources").Response([]repository.Source{}),
				route.GET("/{source}").To(m.GetSource).Doc("Get source").
					Parameters(route.PathParameter("source", "Source name")).Response(SourceWithSyncStatus{}),
				route.GET("/{source}/selectors").To(m.ListSelectors).Doc("List selectors").Response([]repository.Selectors{}),
			),
		// source models
		route.NewGroup("/sources/{source}").Parameters(route.PathParameter("source", "model source name")).AddSubGroup(
			route.NewGroup("/models").Tag("models").AddRoutes(
				route.PUT("").To(m.ApplyModel).
					Parameters(route.BodyParameter("body", repository.Model{})).
					Doc("create or update model info"),
				route.GET("").
					To(m.ListModels).
					Paged().Doc("list models").
					Parameters(
						route.QueryParameter("framework", "framework name").Optional(),
						route.QueryParameter("license", "license name").Optional(),
						route.QueryParameter("search", "search name").Optional(),
						route.QueryParameter("tags", "filter models contains all tags").Optional(),
						route.QueryParameter("task", "task").Optional(),
						route.QueryParameter("framework", "framework").Optional(),
						route.QueryParameter("sort",
							`sort string, eg: "-name,-creationtime",
									 "name,-creationtime"the '-' prefix means descending,otherwise ascending"`,
						).Optional(),
					).
					Response([]repository.Model{}),
				route.GET("/{model}").To(m.GetModel).Doc("get model").
					Parameters(route.PathParameter("model", "model name, base64 encoded name string")).
					Response(repository.Model{}),
				// models ratings
				route.GET("/{model}/rating").To(m.GetRating).Doc("get model rating").
					Parameters(route.PathParameter("model", "model name, base64 encoded name string")).
					Response(repository.Rating{}),
			).AddSubGroup(
				route.NewGroup("/{model}").
					Parameters(route.PathParameter("model", "model name, base64 encoded name string")).AddRoutes(
					// model versions
					route.GET("/versions").To(m.ListVersions).Doc("list versions").Response([]repository.ModelVersion{}),
					route.GET("/versions/{version}").To(m.GetVersion).Doc("get version").Response(repository.ModelVersion{}),
				).AddSubGroup(
					// models comments
					m.registerCommentsRoute()),
			),
		),
	)
}
