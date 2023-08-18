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
	SyncService       *SyncService
}

func NewModelsAPI(ctx context.Context, db *mongo.Database) (*ModelsAPI, error) {
	sources := repository.NewSourcesRepository(db)
	models := repository.NewModelsRepository(db)
	api := &ModelsAPI{
		ModelRepository:   models,
		CommentRepository: repository.NewCommentsRepository(db),
		SourcesRepository: sources,
		SyncService:       NewSyncService(sources, models),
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

var pagesParams = []route.Param{
	route.QueryParameter("page", "page number").Optional(),
	route.QueryParameter("size", "page size").Optional(),
	route.QueryParameter("sort", "sort by field").Optional(),
	route.QueryParameter("order", "sort order").Optional(),
}

// nolint funlen
func (m *ModelsAPI) RegisterRoute(rg *route.Group) {
	rg.AddSubGroup(
		m.registerAdminRoute(),
		route.NewGroup("/sources").Tag("sources").
			AddRoutes(
				route.GET("").To(m.ListSources).Doc("List sources").Response([]repository.Source{}),
				route.POST("check").To(m.CheckSource).Doc("check source").
					Parameters(route.BodyParameter("source", repository.Source{})),
				route.POST("").To(m.CreateSource).Doc("add source").
					Parameters(route.BodyParameter("source", repository.Source{})),
				route.GET("/{source}").To(m.GetSource).Doc("Get source").
					Parameters(route.PathParameter("source", "Source name")).Response(SourceWithSyncStatus{}),
				route.PUT("/{source}").To(m.UpdateSource).Doc("update source").
					Parameters(
						route.PathParameter("source", "source name"),
						route.BodyParameter("source", repository.Source{}),
					).
					Response(repository.Source{}),
				route.DELETE("/{source}").To(m.DeleteSource).Doc("delete source").
					Parameters(route.PathParameter("source", "source name")).
					Response(repository.Source{}),
			),
		// source models
		route.NewGroup("/sources/{source}").Tag("sources").Parameters(route.PathParameter("source", "model source name")).AddSubGroup(
			// source sync
			route.NewGroup("/sync").Parameters(
				route.QueryParameter("kind", "sync kind").In("models", "datasets").Optional(),
			).AddRoutes(
				route.GET("").To(m.SyncStatus).Doc("sync status").Response(SyncStatus{}),
				route.POST("").To(m.StartSync).Doc("start sync"),
				route.DELETE("").To(m.StopSync).Doc("stop sync"),
			),
			route.NewGroup("/selectors").AddRoutes(
				route.GET("").To(m.ListSelectors).Doc("List selectors").
					Response(repository.Selectors{}),
				route.GET("/{kind}").To(m.ListSelectors).Doc("Get selector of kind").
					Response(repository.Selectors{}),
			),
			route.NewGroup("/{kind}").Tag("models").
				Parameters(route.PathParameter("kind", "kind of resource").In("models", "datasets")).
				AddRoutes(
					route.PUT("").To(m.ApplyModel).
						Parameters(route.BodyParameter("body", repository.Model{})).
						Doc("create or update model info"),
					route.GET("").
						To(m.ListModels).
						Parameters(pagesParams...).
						Doc("list models").
						Parameters(
							route.QueryParameter("framework", "framework name").Optional(),
							route.QueryParameter("license", "license name").Optional(),
							route.QueryParameter("search", "search name").Optional(),
							route.QueryParameter("tags", "filter models contains all tags").Optional(),
							route.QueryParameter("task", "task").Optional(),
							route.QueryParameter("framework", "framework").Optional(),
							route.QueryParameter("recomment", "is recomment").Optional(),
							route.QueryParameter("sort",
								`sort string, eg: "-name,-creationtime",
									 "name,-creationtime"the '-' prefix means descending,otherwise ascending"`,
							).Optional(),
						).
						Response([]repository.Model{}),
					route.GET("/{model}").To(m.GetModel).Doc("get model").
						Parameters(route.PathParameter("model", "model name, base64 encoded name string")).
						Response(repository.Model{}),
				).
				AddSubGroup(
					route.NewGroup("/{model}").
						Parameters(route.PathParameter("model", "model name, base64 encoded name string")).AddSubGroup(
						// model sync
						route.NewGroup("/sync").AddRoutes(
							route.POST("").To(m.SyncModel).Doc("sync model"),
						),
						// model ratings
						route.NewGroup("/rating").AddRoutes(
							route.GET("").To(m.GetRating).Doc("get model rating").Response(repository.Rating{}),
						),
						// model versions
						route.NewGroup("/versions").AddRoutes(
							route.GET("").To(m.ListVersions).Doc("list versions").Response([]repository.ModelVersion{}),
							route.GET("/{version}").To(m.GetVersion).Doc("get version").Response(repository.ModelVersion{}),
						),
						// models comments
						route.NewGroup("/comments").AddRoutes(
							route.GET("").To(m.ListComments).
								Doc("list comments").
								Response([]repository.Comment{}).
								Parameters(pagesParams...).
								Parameters(
									route.QueryParameter("reply", "reply id,list comments reply to the id").Optional(),
									route.QueryParameter("withReplies", "with replies in list result").Optional().DataType("boolean"),
									route.QueryParameter("withRepliesCount", "with replies count in list result").Optional().DataType("boolean"),
								),
							route.POST("").To(m.CreateComment).Doc("create comment").Parameters(
								route.BodyParameter("comment", repository.Comment{}).Desc(
									"To add a comment,keep field 'replyTo' empty;"+
										"To add a reply comment,set field 'replyTo.rootID' to the comment id;"+
										"To add a reply to reply,set field 'replyTo.rootID'"+
										" to the top comment id and field 'replyTo.id' to the reply id.",
								),
							),
							route.PUT("/{comment}").To(m.UpdateComment).Doc("update comment").Parameters(
								route.PathParameter("comment", "comment id"),
								route.BodyParameter("comment", repository.Comment{}),
							),
							route.DELETE("/{comment}").To(m.DeleteComment).Doc("delete comment").Parameters(
								route.PathParameter("comment", "comment id"),
							),
						),
					),
				),
		),
	)
}
