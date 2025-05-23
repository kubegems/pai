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

	"github.com/containers/image/v5/docker"
	"github.com/containers/image/v5/docker/reference"
	"github.com/containers/image/v5/types"
	"kubegems.io/pai/pkg/service"
	"xiaoshiai.cn/common/rest/api"
	route "xiaoshiai.cn/common/rest/api"
)

type TestImageAuthRequest struct {
	Image    string `json:"image"`
	Username string `json:"username"`
	Password string `json:"password"`
}

func (a *API) TestImageAuth(resp http.ResponseWriter, req *http.Request) {
	data := TestImageAuthRequest{}
	if err := api.Body(req, &data); err != nil {
		return
	}
	if err := CheckDockerLogin(req.Context(), data.Image, data.Username, data.Password); err != nil {
		api.BadRequest(resp, err.Error())
		return
	}
	api.Success(resp, "ok")
}

func CheckDockerLogin(ctx context.Context, image string, username, password string) error {
	named, err := reference.ParseNormalizedNamed(image)
	if err != nil {
		return err
	}
	sys := &types.SystemContext{DockerInsecureSkipTLSVerify: types.OptionalBoolTrue}
	return docker.CheckAuth(ctx, sys, username, password, reference.Domain(named))
}

type GoTemplateRequest struct {
	Template string      `json:"template"`
	Data     interface{} `json:"data"`
}

func GoTemplate(w http.ResponseWriter, r *http.Request) {
	data := GoTemplateRequest{}
	if err := api.Body(r, &data); err != nil {
		return
	}
	rendered, err := service.RunGoTemplate(r.Context(), data.Template, data.Data)
	if err != nil {
		api.BadRequest(w, err.Error())
	} else {
		api.Success(w, rendered)
	}
}

func (a *API) routeTools() api.Group {
	return route.NewGroup("/tools").Tag("Tools").Route(
		route.POST("/test-image-auth").Doc("test image auth").
			Param(
				route.BodyParam("body", TestImageAuthRequest{}),
			).
			To(a.TestImageAuth).
			Response("ok"),
		route.POST("/go-template").Doc("render go templates").
			To(GoTemplate).
			Param(
				route.BodyParam("body", GoTemplateRequest{}),
			).Response("rendered", ""),
		route.GET("/sources").Doc("get pip and conda sources").
			To(PipAndCondaSources).
			Param(
				route.QueryParam("kind", "list shared storageset").In("pip", "conda"),
			).Response(map[string][]string{}),
	)
}

func PipAndCondaSources(w http.ResponseWriter, r *http.Request) {
	kind := api.Query(r, "kind", "")
	if kind == "" {
		api.Error(w, fmt.Errorf("kind is required"))
		return
	}
	switch kind {
	case "pip":
		api.Success(w, pipSources)
	case "conda":
		api.Success(w, condaSources)
	default:
		api.Error(w, fmt.Errorf("kind %s is not supported", kind))
	}
}

var condaSources = map[string][]string{
	"tsinghua": {
		"https://mirrors.tuna.tsinghua.edu.cn/anaconda/pkgs/free/",
		"https://mirrors.tuna.tsinghua.edu.cn/anaconda/pkgs/main/",
		"https://mirrors.tuna.tsinghua.edu.cn/anaconda/pkgs/r/",
	},
	"bfsu": {
		"https://mirrors.bfsu.edu.cn/anaconda/pkgs/free/",
		"https://mirrors.bfsu.edu.cn/anaconda/pkgs/main/",
		"https://mirrors.bfsu.edu.cn/anaconda/pkgs/r/",
	},
	"ustc": {
		"https://mirrors.ustc.edu.cn/anaconda/pkgs/main/",
		"https://mirrors.ustc.edu.cn/anaconda/pkgs/free/",
		"https://mirrors.ustc.edu.cn/anaconda/pkgs/r/",
	},
}

var pipSources = map[string][]string{
	"tsinghua": {"https://pypi.tuna.tsinghua.edu.cn/simple/"},
	"aliyun":   {"https://mirrors.aliyun.com/pypi/simple/"},
	"tencent":  {"http://mirrors.cloud.tencent.com/pypi/simple/"},
	"163":      {"https://mirrors.163.com/pypi/simple/"},
}
