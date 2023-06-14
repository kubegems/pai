package api

import (
	"errors"
	"net/http"

	"go.mongodb.org/mongo-driver/mongo"
	"kubegems.io/library/rest/request"
	"kubegems.io/library/rest/response"
	"kubegems.io/pai/pkg/index/repository"
)

func (m *ModelsAPI) ListSelectors(resp http.ResponseWriter, req *http.Request) {
	listOptions := repository.ModelListOptions{
		CommonListOptions: ParseCommonListOptions(req),
		Tags:              request.Query(req, "tags", []string{}),
		Framework:         request.Query(req, "framework", ""),
		Source:            request.Path(req, "source", ""),
	}
	selectors, err := m.ModelRepository.ListSelectors(req.Context(), listOptions)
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
