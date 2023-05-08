package node

import (
	"context"
	"fmt"

	"github.com/go-logr/logr"
	"github.com/klauspost/cpuid/v2"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/tools/clientcmd"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	AnnotationFeatureCPUModelName = "feature.node.pai.kubegems.io/cpu.model_name"
)

func getCPUInfo() map[string]string {
	return map[string]string{
		AnnotationFeatureCPUModelName: cpuid.CPU.BrandName,
	}
}

func SetNodeAnnotations(node *corev1.Node, kvs map[string]string) {
	if node.Annotations == nil {
		node.Annotations = map[string]string{}
	}
	for k, v := range kvs {
		node.Annotations[k] = v
	}
}

func GetNodeAnnotations(node *corev1.Node, key string) string {
	if node.Annotations == nil {
		return ""
	}
	return node.Annotations[key]
}

func RunNodeAnnotator(ctx context.Context, nodename string) error {
	if nodename == "" {
		return fmt.Errorf("nodename is empty")
	}
	cpuinfokvs := getCPUInfo()

	log := logr.FromContextOrDiscard(ctx)
	log.Info("get cpuinfo", "cpuinfo", cpuinfokvs)
	cfg, err := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(
		clientcmd.NewDefaultClientConfigLoadingRules(), nil).ClientConfig()
	if err != nil {
		return err
	}
	cli, err := client.New(cfg, client.Options{})
	if err != nil {
		return err
	}
	node := &corev1.Node{}
	if err := cli.Get(ctx, client.ObjectKey{Name: nodename}, node); err != nil {
		return err
	}
	SetNodeAnnotations(node, cpuinfokvs)
	log.Info("update node annotations", "node name", node.Name)
	return cli.Update(ctx, node)
}
