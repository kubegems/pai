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
	"errors"
	"fmt"
	"io"
	"net/http"

	"go.mongodb.org/mongo-driver/mongo"
	"kubegems.io/library/rest/request"
	"kubegems.io/library/rest/response"
	"kubegems.io/pai/pkg/index/repository"
)

func (m *ModelsAPI) ListSelectors(resp http.ResponseWriter, req *http.Request) {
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
		WithDisabled:      true,
	}
	selectors, err := m.ModelRepository.ListSelectors(req.Context(), kind, listOptions)
	if err != nil {
		response.BadRequest(resp, err.Error())
		return
	}
	response.OK(resp, selectors)
}

type SourceWithSyncStatus struct {
	repository.SourceWithAddtional `json:",inline"`
}

func (m *ModelsAPI) GetSource(resp http.ResponseWriter, req *http.Request) {
	getsourceopt := repository.GetSourceOptions{
		WithCounts: request.Query(req, "count", false),
	}
	name := request.Path(req, "source", "")
	source, err := m.SourcesRepository.Get(req.Context(), name, getsourceopt)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			response.NotFound(resp, err.Error())
		} else {
			response.BadRequest(resp, err.Error())
		}
		return
	}
	response.OK(resp, &SourceWithSyncStatus{
		SourceWithAddtional: *source,
	})
}

func (m *ModelsAPI) ListSources(resp http.ResponseWriter, req *http.Request) {
	listOptions := repository.ListSourceOptions{}
	list, err := m.SourcesRepository.List(req.Context(), listOptions)
	if err != nil {
		response.BadRequest(resp, err.Error())
		return
	}
	response.OK(resp, list)
}

func (m ModelsAPI) UpdateSource(resp http.ResponseWriter, req *http.Request) {
	source := &repository.Source{}
	if err := request.Body(req, source); err != nil {
		response.BadRequest(resp, err.Error())
		return
	}
	source.Name = request.Path(req, "source", "")
	if err := m.SourcesRepository.Update(req.Context(), source); err != nil {
		response.BadRequest(resp, err.Error())
		return
	}
	response.OK(resp, source)
}

func (m ModelsAPI) DeleteSource(resp http.ResponseWriter, req *http.Request) {
	source := &repository.Source{
		Name: request.Path(req, "source", ""),
	}
	if err := m.SourcesRepository.Delete(req.Context(), source); err != nil {
		response.BadRequest(resp, err.Error())
		return
	}
	response.OK(resp, source)
}

func (m ModelsAPI) CreateSource(resp http.ResponseWriter, req *http.Request) {
	source := &repository.Source{}
	if err := request.Body(req, source); err != nil {
		response.BadRequest(resp, err.Error())
		return
	}
	// check
	if err := checkSource(req.Context(), source); err != nil {
		response.BadRequest(resp, err.Error())
		return
	}
	if err := m.SourcesRepository.Create(req.Context(), source); err != nil {
		response.BadRequest(resp, err.Error())
		return
	}
	response.OK(resp, source)
}

func (m ModelsAPI) CheckSource(resp http.ResponseWriter, req *http.Request) {
	source := &repository.Source{}
	if err := request.Body(req, source); err != nil {
		response.BadRequest(resp, err.Error())
		return
	}
	if err := checkSource(req.Context(), source); err != nil {
		response.BadRequest(resp, err.Error())
		return
	}
	response.OK(resp, source)
}

func checkSource(ctx context.Context, source *repository.Source) error {
	if source.Kind == repository.SourceKindModelx {
		// check modelx source
		return checkModelxConnection(ctx, source.Address, source.Auth.Token)
	}
	return nil
}

func checkModelxConnection(ctx context.Context, addr string, token string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, addr, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		// nolint: gomnd
		bosystr, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("unexpected status code %d,body: %s", resp.StatusCode, string(bosystr))
	}
	return nil
}
