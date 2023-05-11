package node

import (
	"context"
	"fmt"
	"strings"

	"github.com/go-logr/logr"
	"github.com/klauspost/cpuid/v2"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/tools/clientcmd"
	"kubegems.io/pai/pkg/apis/pai"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func encodeCPUModelName(raw string) string {
	var parts []string
	for _, part := range strings.Split(raw, " ") {
		part = strings.TrimSpace(part)
		part = removeBettwenBrackets(part)
		if strings.Contains(part, "@") {
			break
		}
		if part != "" {
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, "-")
}

func getCPUInfo() (map[string]string, map[string]string) {
	return map[string]string{
			pai.LabelFeatureCPUModelName: encodeCPUModelName(cpuid.CPU.BrandName),
		}, map[string]string{
			pai.AnnotationFeatureCPUModelNameRaw: cpuid.CPU.BrandName,
		}
}

func removeBettwenBrackets(s string) string {
	return strings.Split(s, "(")[0]
}

func RunNodeAnnotator(ctx context.Context, nodename string) error {
	if nodename == "" {
		return fmt.Errorf("nodename is empty")
	}
	cpuinfolabels, cpuintoannotations := getCPUInfo()
	log := logr.FromContextOrDiscard(ctx)
	log.Info("get cpuinfo", "labels", cpuinfolabels, "annotations", cpuintoannotations)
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
	pai.MergeLabelsAnnotations(node, cpuinfolabels, cpuintoannotations)
	log.Info("update node labels", "node name", node.Name)
	return cli.Update(ctx, node)
}
