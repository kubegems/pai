// Copyright 2025 The Kubegems Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package api

import (
	"context"
	"net/http"
	"path"
	"strings"

	"kubegems.io/pai/pkg/service"
	"xiaoshiai.cn/common/errors"
	"xiaoshiai.cn/common/rest/api"
)

type PermissionAction string

const (
	// It is recommended to use the ActionRead and ActionWrite constants when granting permissions.
	ActionRead  PermissionAction = "get,list,watch"                      // read is a combination of get, list and watch
	ActionWrite PermissionAction = "get,list,watch,create,update,remove" // if you have write, you have read as well
	// The following constants are provided for convenience.
	ActionCreate      PermissionAction = "create"
	ActionUpdate      PermissionAction = "update"
	ActionPatch       PermissionAction = "patch"
	ActionRemove      PermissionAction = "remove"
	ActionRemoveBatch PermissionAction = "removeBatch"
	ActionList        PermissionAction = "list"
	ActionGet         PermissionAction = "get"
	ActionWatch       PermissionAction = "watch"
	ActionUnknown     PermissionAction = ""
)

func DefaultResourceAttrExtractor(prefix string) ResourceAttrExtractor {
	// plural
	MethodActionMapPlural := map[string]PermissionAction{
		"GET":    ActionList,
		"POST":   ActionCreate,
		"DELETE": ActionRemoveBatch,
	}

	// singular plural
	MethodActionMapSingular := map[string]PermissionAction{
		"GET":    ActionGet,
		"PUT":    ActionUpdate,
		"DELETE": ActionRemove,
		"PATCH":  ActionPatch,
	}
	return func(r *http.Request) (ResourceAttr, error) {
		reqpath := strings.TrimPrefix(path.Clean(r.URL.Path), prefix)
		// e.g. /zoos/{id}/animals/{name}:feed -> /zoos/{id}/animals/{name},feed
		resourcepath, action := func(p string) (string, string) {
			if i := strings.LastIndex(p, ":"); i < 0 {
				return p, ""
			} else {
				return p[:i], p[i+1:]
			}
		}(reqpath)
		parts := strings.Split(resourcepath, "/")
		if action == "" {
			if len(parts)%2 != 0 {
				parts = append(parts, "")
				action = string(MethodActionMapPlural[r.Method])
			} else {
				action = string(MethodActionMapSingular[r.Method])
			}
		}
		resources := []PermissionResource{}
		for i := 0; i < len(parts); i += 2 {
			resources = append(resources, PermissionResource{parts[i], parts[i+1]})
		}
		return ResourceAttr{Action: action, Resources: resources, Method: r.Method, Path: reqpath}, nil
	}
}

type ResourceAttr struct {
	Action    string               `json:"action,omitempty"`
	Resources []PermissionResource `json:"resources,omitempty"`
	Method    string               `json:"method,omitempty"`
	Path      string               `json:"path,omitempty"`
}

type PermissionResource struct {
	Resource string `json:"resource,omitempty"`
	Name     string `json:"name,omitempty"`
}

// example:
// HasPermission("alice", PermissionFromMethodPath("GET","/regions/region1/tenants/tenant1"))
// HasPermission("alice", "regions:region1:tenants:tenant1:read")

// HasPermission("alice", PermissionFromMethodPath("GET","/regions"))
// HasPermission("alice", "regions:read")
type PermissionChecker func(ctx context.Context, subject string, attr ResourceAttr) (bool, error)

type ResourceAttrExtractor func(r *http.Request) (ResourceAttr, error)

type SubjectExtractor func(r *http.Request) (string, error)

type AuthortizationFilterOptions struct {
	PermissionChecker PermissionChecker
	ResourceExtractor ResourceAttrExtractor
	SubjectExtractor  SubjectExtractor
	NoAuthPatterns    []string
}

func DefaultSubjectExtractor() SubjectExtractor {
	return func(r *http.Request) (string, error) {
		return service.UsernameFromContext(r.Context()), nil
	}
}

func NewAuthortizationFilter(options AuthortizationFilterOptions) api.Filter {
	if options.SubjectExtractor == nil {
		options.SubjectExtractor = DefaultSubjectExtractor()
	}
	if options.ResourceExtractor == nil {
		options.ResourceExtractor = DefaultResourceAttrExtractor("")
	}
	if options.PermissionChecker == nil {
		options.PermissionChecker = func(ctx context.Context, subject string, attr ResourceAttr) (bool, error) {
			return true, nil
		}
	}
	return api.FilterFunc(func(w http.ResponseWriter, r *http.Request, next http.Handler) {
		for _, pattern := range options.NoAuthPatterns {
			if match, _ := path.Match(pattern, r.URL.Path); match {
				next.ServeHTTP(w, r)
				return
			}
		}
		attr, err := options.ResourceExtractor(r)
		if err != nil {
			InternalServerError(w, err)
			return
		}
		subject, err := options.SubjectExtractor(r)
		if err != nil {
			InternalServerError(w, err)
			return
		}
		if ok, err := options.PermissionChecker(r.Context(), subject, attr); err != nil {
			InternalServerError(w, err)
		} else if !ok {
			api.Forbidden(w, "no permission")
		}
	})
}

func InternalServerError(w http.ResponseWriter, err error) {
	api.Error(w, errors.NewInternalError(err))
}
