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
	r := strings.NewReplacer(
		"(R)", "",
		"(TM)", "",
		"(", "",
		")", "",
		",", "",
	)
	return r.Replace(s)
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
