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

package httpproxy

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"testing"
)

func TestClient_RoundTrip(t *testing.T) {
	targetserver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("hello: " + r.URL.Path))
	}))
	defer targetserver.Close()

	proxyserver := httptest.NewServer(&Server{Prefix: "/v1/proxy"})
	defer proxyserver.Close()

	proxyserverurl, err := url.Parse(proxyserver.URL + "/v1/proxy")
	if err != nil {
		t.Errorf("url.Parse() error = %v", err)
		return
	}

	cli := http.Client{
		Transport: Client{Server: proxyserverurl},
	}
	resp, err := cli.Post(targetserver.URL+"/v1/hello", "text/plain", bytes.NewReader([]byte("hello")))
	if err != nil {
		t.Errorf("Client.Do() error = %v", err)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("Client.Do() StatusCode = %v", resp.StatusCode)
		return
	}
	dump, err := httputil.DumpResponse(resp, true)
	if err != nil {
		t.Errorf("httputil.DumpResponse() error = %v", err)
		return
	}
	t.Logf("dump = %s", dump)
}
