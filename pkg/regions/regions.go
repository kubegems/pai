package regions

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"kubegems.io/kubegems/pkg/utils/httputil/response"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var LocalScheme = runtime.NewScheme()

func AddToschema(schema *runtime.Scheme) {
	_ = clientgoscheme.AddToScheme(schema)
}

func init() {
	AddToschema(LocalScheme)
}

type Clients interface {
	ClientOf(region string) (client.Client, error)
	ListClusters(ctx context.Context) ([]string, error)
}

var _ Clients = &KubegemsClients{}

type KubegemsClients struct {
	KubegemsAddr string
}

func NewKubegemsClients(addr string) *KubegemsClients {
	baseaddr := addr
	return &KubegemsClients{KubegemsAddr: baseaddr}
}

func (k *KubegemsClients) ClientOf(region string) (client.Client, error) {
	regionaddr := k.KubegemsAddr + "/internal/agents/" + region
	u, err := url.Parse(regionaddr)
	if err != nil {
		return nil, err
	}
	cli := NewTypedClient(&ClientOptions{Addr: u}, LocalScheme)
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
		return nil, response.NewStatusErrorMessage(resp.StatusCode, http.StatusText(resp.StatusCode))
	}
	var clusters []string
	body := &response.Response{Data: &clusters}
	if err := json.NewDecoder(resp.Body).Decode(body); err != nil {
		return nil, fmt.Errorf("decode clusters response body: %w", err)
	}
	return clusters, err
}
