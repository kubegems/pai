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

package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sync"

	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	pluginsv1beta1 "kubegems.io/pai/pkg/apis/plugins/v1beta1"
	"kubegems.io/pai/pkg/regions"
	"kubegems.io/pai/pkg/storage"
	"kubegems.io/pai/pkg/tools/httpproxy"
	"sigs.k8s.io/controller-runtime/pkg/client"
	batch "volcano.sh/apis/pkg/apis/batch/v1alpha1"
	vschd "volcano.sh/apis/pkg/apis/scheduling/v1beta1"
	"xiaoshiai.cn/common/errors"
)

var LocalScheme = runtime.NewScheme()

func AddToschema(schema *runtime.Scheme) {
	_ = clientgoscheme.AddToScheme(schema)
	_ = pluginsv1beta1.AddToScheme(schema)
	_ = batch.AddToScheme(schema)
	_ = vschd.AddToScheme(schema)
	_ = paiv1beta1.AddToScheme(schema)
}

func init() {
	AddToschema(LocalScheme)
}

type RegionClients interface {
	ClientOf(region string) (client.Client, error)
	RawClientOf(clusterName string) (client.Client, error)
	ListClusters(ctx context.Context) ([]string, error)
	GetTenant(ctx context.Context, name string) (*Tenant, error)
	Transport(region string) (http.RoundTripper, error)
}

var _ RegionClients = &KubegemsClients{}

type KubegemsClients struct {
	KubegemsAddr string
	regionsStore storage.Storage

	regionCache    sync.Map
	transportCache map[string]http.RoundTripper
	mu             sync.Mutex
}

func NewKubegemsClients(addr string, store storage.Storage) *KubegemsClients {
	baseaddr := addr
	return &KubegemsClients{
		KubegemsAddr:   baseaddr,
		regionsStore:   store,
		transportCache: map[string]http.RoundTripper{},
	}
}

func (k *KubegemsClients) GetTenant(ctx context.Context, name string) (*Tenant, error) {
	return &Tenant{
		Base: Base{
			Name:        name,
			Description: fmt.Sprintf("tenant %s from kubegems", name),
		},
	}, nil
}

func (k *KubegemsClients) RawClientOf(clusterName string) (client.Client, error) {
	if clusterName == "" {
		return nil, fmt.Errorf("cluster name is empty")
	}
	regionaddr := k.KubegemsAddr + "/internal/agents/" + clusterName
	u, err := url.Parse(regionaddr)
	if err != nil {
		return nil, err
	}
	cli := regions.NewTypedClient(&regions.ClientOptions{Addr: u}, LocalScheme)
	return cli, nil
}

func (k *KubegemsClients) ClientOf(region string) (client.Client, error) {
	if val, ok := k.regionCache.Load(region); ok {
		// nolint:forcetypeassert
		return val.(client.Client), nil
	}
	regiondata := &Region{}
	if err := k.regionsStore.Get(context.Background(), region, regiondata); err != nil {
		return nil, err
	}
	cli, err := k.RawClientOf(regiondata.ClusterName)
	if err != nil {
		return nil, err
	}
	k.regionCache.Store(region, cli)
	return cli, nil
}

func (k *KubegemsClients) ListClusters(ctx context.Context) ([]string, error) {
	regionaddr := k.KubegemsAddr + "/internal/clusters"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, regionaddr, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, errors.NewCustomError(resp.StatusCode, errors.StatusReasonUnknown, http.StatusText(resp.StatusCode))
	}
	body := &Response[[]string]{}
	if err := json.NewDecoder(resp.Body).Decode(body); err != nil {
		return nil, fmt.Errorf("decode clusters response body: %w", err)
	}
	return body.Data, err
}

type Response[T any] struct {
	Data T `json:"data"`
}

func (k *KubegemsClients) Transport(region string) (http.RoundTripper, error) {
	k.mu.Lock()
	t, ok := k.transportCache[region]
	k.mu.Unlock()

	if ok {
		return t, nil
	}

	k.mu.Lock()
	defer k.mu.Unlock()

	// double check
	if t, ok = k.transportCache[region]; ok {
		return t, nil
	}

	regiondata := &Region{}
	if err := k.regionsStore.Get(context.Background(), region, regiondata); err != nil {
		return nil, err
	}
	regionaddr := k.KubegemsAddr + "/internal/agents/" + regiondata.ClusterName
	u, err := url.Parse(regionaddr)
	if err != nil {
		return nil, err
	}
	u.Path += "/internal/proxy"
	ptp := &httpproxy.Client{Server: u}

	k.transportCache[region] = ptp
	return ptp, nil
}
