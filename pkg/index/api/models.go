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
	"encoding/base64"
	"net/http"
	"net/url"

	"kubegems.io/library/rest/request"
	"kubegems.io/library/rest/response"
	"kubegems.io/pai/pkg/index/repository"
)

func GetKind(req *http.Request) (string, error) {
	kind := request.Path(req, "kind", "")
	switch kind {
	case repository.KindDataset, repository.KindModel:
		return kind, nil
	default:
		return kind, response.NewStatusErrorMessage(http.StatusBadRequest, "invalid kind")
	}
}

func DecodeSourceKind(req *http.Request) (string, string, error) {
	source := request.Path(req, "source", "")
	kind, err := GetKind(req)
	if err != nil {
		return source, kind, err
	}
	return source, kind, nil
}

func DecodeSourceModelName(req *http.Request) (string, string, string, error) {
	name := request.Path(req, "model", "")
	source, kind, err := DecodeSourceKind(req)
	if err != nil {
		return source, kind, name, err
	}
	// model name may contains '/' so we b64encode model name at frontend
	if decoded, err := base64.StdEncoding.DecodeString(name); err == nil {
		name = string(decoded)
	}
	if decodedname, _ := url.PathUnescape(name); decodedname != "" {
		name = decodedname
	}
	return source, kind, name, nil
}

type ModelResponse struct {
	repository.Model
	Rating   repository.Rating `json:"rating"`
	Versions []string          `json:"versions"` // not used
}

func (m *ModelsAPI) ListModels(resp http.ResponseWriter, req *http.Request) {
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
		WithRating:        request.Query(req, "withRating", true),
		License:           request.Query(req, "license", ""),
		Task:              request.Query(req, "task", ""),
		Recomment:         request.Query(req, "recomment", false),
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

func (m *ModelsAPI) GetModel(resp http.ResponseWriter, req *http.Request) {
	source, kind, name, err := DecodeSourceModelName(req)
	if err != nil {
		response.Error(resp, err)
		return
	}
	model, err := m.ModelRepository.Get(req.Context(), source, kind, name, false)
	if err != nil {
		response.BadRequest(resp, err.Error())
		return
	}
	response.OK(resp, model)
}

func (m *ModelsAPI) DeleteModel(resp http.ResponseWriter, req *http.Request) {
	source, kind, name, err := DecodeSourceModelName(req)
	if err != nil {
		response.Error(resp, err)
		return
	}
	if err := m.ModelRepository.Delete(req.Context(), source, kind, name); err != nil {
		response.BadRequest(resp, err.Error())
		return
	}
	response.OK(resp, nil)
}

func (m *ModelsAPI) ListVersions(resp http.ResponseWriter, req *http.Request) {
	source, kind, name, err := DecodeSourceModelName(req)
	if err != nil {
		response.Error(resp, err)
		return
	}
	versions, err := m.ModelRepository.ListVersions(req.Context(), source, kind, name)
	if err != nil {
		response.BadRequest(resp, err.Error())
		return
	}
	response.OK(resp, versions)
}

func (m *ModelsAPI) GetVersion(resp http.ResponseWriter, req *http.Request) {
	source, kind, name, err := DecodeSourceModelName(req)
	if err != nil {
		response.Error(resp, err)
		return
	}
	version := request.Path(req, "version", "")
	model, err := m.ModelRepository.GetVersion(req.Context(), source, kind, name, version)
	if err != nil {
		response.BadRequest(resp, err.Error())
		return
	}
	response.OK(resp, model)
}

func (m *ModelsAPI) ApplyModel(resp http.ResponseWriter, req *http.Request) {
	kind, err := GetKind(req)
	if err != nil {
		response.Error(resp, err)
		return
	}
	model := &repository.Model{}
	if err := request.Body(req, model); err != nil {
		response.BadRequest(resp, err.Error())
		return
	}
	if model.Name == "" || model.Source == "" || len(model.Versions) == 0 {
		response.BadRequest(resp, "name, source and versions are required")
		return
	}
	if err := m.ModelRepository.CreateOrUpdateFromSync(req.Context(), kind, model); err != nil {
		response.BadRequest(resp, err.Error())
		return
	}
	response.OK(resp, model)
}
