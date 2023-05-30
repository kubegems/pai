package api

import (
	"net/http"

	"github.com/containers/image/v5/docker/reference"
	liboci "kubegems.io/library/oci"
	"kubegems.io/library/rest/request"
	"kubegems.io/library/rest/response"
)

type TestImageAuthRequest struct {
	Image    string `json:"image"`
	Username string `json:"username"`
	Password string `json:"password"`
}

func (a *API) TestImageAuth(resp http.ResponseWriter, req *http.Request) {
	data := TestImageAuthRequest{}
	if err := request.Body(req, &data); err != nil {
		return
	}
	named, err := reference.ParseNormalizedNamed(data.Image)
	if err != nil {
		response.BadRequest(resp, err.Error())
		return
	}
	server := "https://" + reference.Domain(named)
	if err := liboci.Ping(req.Context(), server, liboci.WithAuth(data.Username, data.Password)); err != nil {
		response.BadRequest(resp, err.Error())
		return
	}
	response.OK(resp, "ok")
}
