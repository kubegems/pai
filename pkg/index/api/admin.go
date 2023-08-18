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
	"net/http"

	route "kubegems.io/library/rest/api"
	"kubegems.io/library/rest/request"
	"kubegems.io/library/rest/response"
	"kubegems.io/pai/pkg/index/repository"
)

func (m ModelsAPI) AdminListSources(resp http.ResponseWriter, req *http.Request) {
	listOptions := repository.ListSourceOptions{
		WithDisabled:    true,
		WithModelCounts: true,
	}
	list, err := m.SourcesRepository.List(req.Context(), listOptions)
	if err != nil {
		response.BadRequest(resp, err.Error())
		return
	}
	response.OK(resp, list)
}

func (m ModelsAPI) AdminGetSource(resp http.ResponseWriter, req *http.Request) {
	name := request.Path(req, "source", "")
	getsourceopt := repository.GetSourceOptions{
		WithDisabled: true,
		WithCounts:   true,
		WithAuth:     true,
	}
	if source, err := m.SourcesRepository.Get(req.Context(), name, getsourceopt); err != nil {
		response.BadRequest(resp, err.Error())
	} else {
		response.OK(resp, source)
	}
}

type SimpleModel struct {
	// nolint: tagliatelle
	ID        string   `json:"id,omitempty" bson:"_id,omitempty"`
	Name      string   `json:"name"`
	Tags      []string `json:"tags"`
	Intro     string   `json:"intro"`
	Recomment int      `json:"recomment"` // number of recomment votes
	Disabled  bool     `json:"disabled"`
}

func (m ModelsAPI) AdminListModel(resp http.ResponseWriter, req *http.Request) {
	ctx := req.Context()
	kind, err := GetKind(req)
	if err != nil {
		response.Error(resp, err)
		return
	}
	listOptions := repository.ModelListOptions{
		CommonListOptions: ParseCommonListOptions(req),
		Tags:              request.Query(req, "tags", []string{}),
		Framework:         request.Query(req, "framework", ""),
		Source:            request.Path(req, "source", ""),
		License:           request.Query(req, "license", ""),
		Task:              request.Query(req, "task", ""),
		WithDisabled:      true,
	}
	list, err := m.ModelRepository.List(ctx, kind, listOptions)
	if err != nil {
		response.BadRequest(resp, err.Error())
		return
	}
	// ignore total count error
	total, _ := m.ModelRepository.Count(ctx, kind, listOptions)
	response.OK(resp, response.Page[repository.ModelWithAddtional]{
		List:  list,
		Total: total,
		Page:  listOptions.Page,
		Size:  listOptions.Size,
	})
}

func (m ModelsAPI) AdminUpdateModel(resp http.ResponseWriter, req *http.Request) {
	model := &repository.Model{}
	if err := request.Body(req, model); err != nil {
		response.BadRequest(resp, err.Error())
		return
	}
	source, kind, name, err := DecodeSourceModelName(req)
	if err != nil {
		response.Error(resp, err)
		return
	}
	model.Source, model.Name = source, name
	if err := m.ModelRepository.Update(req.Context(), kind, model); err != nil {
		response.BadRequest(resp, err.Error())
		return
	}
	response.OK(resp, model)
}

func (m *ModelsAPI) AdminDeleteModel(resp http.ResponseWriter, req *http.Request) {
	source, kind, name, err := DecodeSourceModelName(req)
	if err != nil {
		response.Error(resp, err)
		return
	}
	if err := m.ModelRepository.Delete(req.Context(), source, kind, name); err != nil {
		response.BadRequest(resp, err.Error())
		return
	}
	response.OK(resp, "ok")
}

// nolint: funlen
func (m *ModelsAPI) registerAdminRoute() *route.Group {
	return route.
		NewGroup("/admin").Tag("admin").
		AddSubGroup(
			// source
			route.NewGroup("/sources").AddRoutes(
				route.POST("check").To(m.CheckSource).Doc("check source").
					Parameters(
						route.BodyParameter("source", repository.Source{}),
					),
				route.GET("").To(m.AdminListSources).Doc("list sources").
					Response([]repository.SourceWithAddtional{}),
				route.GET("/{source}").To(m.AdminGetSource).Doc("get source").
					Parameters(route.PathParameter("source", "source name")).
					Response(repository.SourceWithAddtional{}),
				route.POST("").To(m.CreateSource).Doc("add source").
					Parameters(
						route.BodyParameter("source", repository.Source{}),
					),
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
			// source selector
			route.NewGroup("/sources/{source}/selector").
				Parameters(route.PathParameter("source", "source name")).
				AddRoutes(
					route.GET("").To(m.ListSelectors).Doc("list selector"),
					route.GET("/{kind}").To(m.ListSelectors).Doc("list selector").Parameters(
						route.PathParameter("kind", "kind"),
					),
				),
			// source model
			route.
				NewGroup("/sources/{source}/{kind}").
				Parameters(
					route.PathParameter("source", "source name"),
					route.PathParameter("kind", "kind of resource").In("models", "datasets"),
				).
				AddRoutes(
					route.GET("").To(m.AdminListModel).Doc("list models").
						Parameters(
							route.QueryParameter("tags", "tags").Optional(),
							route.QueryParameter("framework", "framework").Optional(),
							route.QueryParameter("license", "license").Optional(),
							route.QueryParameter("task", "task").Optional(),
							route.QueryParameter("search", "search keyword").Optional(),
						).
						Parameters(pagesParams...).
						Response(response.Page[repository.ModelWithAddtional]{}),
					route.PUT("/{model}").To(m.AdminUpdateModel).Doc("update model").Parameters(
						route.PathParameter("model", "model name"),
						route.BodyParameter("body", SimpleModel{}),
					),
					route.DELETE("/{model}").To(m.AdminDeleteModel).Doc("delete model").Parameters(
						route.PathParameter("model", "model name"),
					),
				),
		)
}
