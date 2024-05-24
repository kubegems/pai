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
	"time"

	"github.com/go-logr/logr"
	"github.com/klauspost/cpuid/v2"
	"github.com/shirou/gopsutil/v3/disk"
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

	annotationAndLabelsChan := make(chan *annotationAndLabels, 5)
	go func() {
		annotationAndLabelsChan <- &annotationAndLabels{
			annotation: map[string]string{
				pai.AnnotationFeatureCPUModelNameRaw: cpuid.CPU.BrandName,
			},
			labels: map[string]string{
				pai.LabelFeatureCPUModelName: encodeCPUModelName(cpuid.CPU.BrandName),
			},
		}
	}()
	go func() {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		defer close(annotationAndLabelsChan)
		for range ticker.C {
			annotationAndLabelsChan <- getCacheInfo(ctx)
		}
	}()
	cfg, err := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(
		clientcmd.NewDefaultClientConfigLoadingRules(), nil).ClientConfig()
	if err != nil {
		return err
	}
	cli, err := client.New(cfg, client.Options{})
	if err != nil {
		return err
	}
	return action(ctx, cli, nodename, annotationAndLabelsChan)
}

type annotationAndLabels struct {
	annotation map[string]string
	labels     map[string]string
}

func fillCPUModelNameWithPredefinedLabel(ctx context.Context, node *corev1.Node) {
	log := logr.FromContextOrDiscard(ctx)
	if v, exist := node.Labels[pai.LabelFeatureCPUModelName]; exist && v != "" {
		log.Info("cpu model name already exists", "cpu model name", v)
		return
	}
	pre, exist := node.Labels[pai.LabelFeatureCPUPreModelName]
	if !exist || pre == "" {
		log.Info("predefined cpu model name not exists", "predefined cpu model name", pre)
		return
	}
	log.Info("fill cpu model name with predefined label", "predefined cpu model name", pre)
	node.Labels[pai.LabelFeatureCPUModelName] = encodeCPUModelName(pre)
}

func action(ctx context.Context, cli client.Client, nodename string, annotation <-chan *annotationAndLabels) error {
	log := logr.FromContextOrDiscard(ctx)
	for an := range annotation {
		log.Info("get ", "labels", an.labels, "annotations", an.annotation)
		node := &corev1.Node{}
		if err := cli.Get(ctx, client.ObjectKey{Name: nodename}, node); err != nil {
			return err
		}
		pai.MergeLabelsAnnotations(node, an.labels, an.annotation)
		fillCPUModelNameWithPredefinedLabel(ctx, node)
		if err := cli.Update(ctx, node); err != nil {
			log.Info("update failed:", "err", err)
			return err
		}
	}
	return nil
}

func getCacheInfo(ctx context.Context) *annotationAndLabels {
	an := &annotationAndLabels{
		labels: map[string]string{
			pai.LabelFeatureCacheMountStatus: "false",
		},
	}
	diskPart, err := disk.PartitionsWithContext(ctx, true)
	if err != nil {
		return an
	}

	for _, part := range diskPart {
		//ignore insensitivity
		if strings.EqualFold(part.Mountpoint, "/var/jfsCache") {
			diskUsed, err := disk.UsageWithContext(ctx, part.Mountpoint)
			if err != nil {
				return an
			}
			an.labels[pai.LabelFeatureCacheMountStatus] = "true"
			an.labels[pai.LabelFeatureCacheMountSize] = fmt.Sprintf("%d", diskUsed.Total/1024/1024/1024)
			break
		}
	}
	return an
}
