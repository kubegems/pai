package regions

import "sigs.k8s.io/controller-runtime/pkg/client"

type Clients interface {
	ClientOf(region string) (client.Client, error)
}

type KubegemsClients struct {
	KubegemsAddr string
}

func NewKubegemsClients(addr string) *KubegemsClients {
	return &KubegemsClients{
		KubegemsAddr: addr,
	}
}

func (k *KubegemsClients) ClientOf(region string) (client.Client, error) {
	return nil, nil
}
