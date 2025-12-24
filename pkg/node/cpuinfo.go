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
	"reflect"
	"strings"
	"time"

	"github.com/go-logr/logr"
	"github.com/klauspost/cpuid/v2"
	corev1 "k8s.io/api/core/v1"
	"kubegems.io/pai/pkg/apis/pai"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type CPUInfoAnnotator struct {
	Client   client.Client
	Nodename string
}

func NewCPUInfoAnnotator(client client.Client, nodename string) *CPUInfoAnnotator {
	return &CPUInfoAnnotator{
		Client:   client,
		Nodename: nodename,
	}
}

func (a *CPUInfoAnnotator) Process(ctx context.Context, changes chan<- AnnotationAndLabels) error {
	tim := time.NewTimer(0)
	prev := AnnotationAndLabels{}
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tim.C:
			newinfo := a.getCpuInfo(ctx)
			// skip if no change
			if !reflect.DeepEqual(prev, newinfo) {
				changes <- newinfo
			}
			tim.Reset(30 * time.Minute)
		}
	}
}

func (a *CPUInfoAnnotator) getCpuInfo(ctx context.Context) AnnotationAndLabels {
	log := logr.FromContextOrDiscard(ctx).WithName("cpuinfo")
	brandname := cpuid.CPU.BrandName
	log.Info("cpu brand name from cpuid", "brand name", brandname)
	if brandname == "" {
		brandname = a.getPredefinedCPUName(ctx)
		log.Info("cpu brand name from predefined", "brand name", brandname)
	}
	if brandname == "" {
		log.Info("cpu brand name not exists, fallback to vendor string", "vendor string", cpuid.CPU.VendorString)
		brandname = cpuid.CPU.VendorString
	}
	if brandname == "" {
		log.Info("cpu brand name not exists, fallback to generic")
		brandname = "Generic"
	}
	return AnnotationAndLabels{
		Annotation: map[string]string{
			pai.AnnotationFeatureCPUModelNameRaw: brandname,
		},
		Labels: map[string]string{
			pai.LabelFeatureCPUModelName: encodeCPUModelName(brandname),
		},
	}
}

func (a *CPUInfoAnnotator) getPredefinedCPUName(ctx context.Context) string {
	log := logr.FromContextOrDiscard(ctx).WithName("cpuinfo")
	node := &corev1.Node{}
	if err := a.Client.Get(ctx, client.ObjectKey{Name: a.Nodename}, node); err != nil {
		log.Error(err, "get node failed")
		return ""
	}
	labels := node.GetLabels()
	if len(labels) == 0 {
		log.Info("node labels not exists")
		return ""
	}
	predefined := labels[pai.LabelFeatureCPUPreModelName]
	if predefined == "" {
		log.Info("predefined cpu model name not exists")
		return ""
	}
	log.Info("use predefined cpu model name", "name", predefined)
	return predefined
}

func encodeCPUModelName(raw string) string {
	// 1. Remove frequency info (anything after @)
	if idx := strings.Index(raw, "@"); idx != -1 {
		raw = raw[:idx]
	}

	// 2. Remove common noise
	noise := strings.NewReplacer(
		"(R)", "",
		"(TM)", "",
		"(tm)", "",
		"®", "",
		"™", "",
	)
	raw = noise.Replace(raw)

	// 3. Replace non-alphanumeric characters with '-' and collapse
	var builder strings.Builder
	lastIsDash := false
	isAlphaNum := func(r rune) bool {
		return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
	}

	for _, r := range raw {
		// K8s label values allow [a-z0-9A-Z], '.', '_', '-'
		if isAlphaNum(r) || r == '.' || r == '_' {
			builder.WriteRune(r)
			lastIsDash = false
		} else {
			if builder.Len() > 0 && !lastIsDash {
				builder.WriteRune('-')
				lastIsDash = true
			}
		}
	}

	result := builder.String()
	// 4. Trim separators from ends
	result = strings.Trim(result, "-._")

	// 5. Truncate to 63 characters
	if len(result) > 63 {
		result = result[:63]
		// Ensure it doesn't end with a separator after truncation
		result = strings.TrimRight(result, "-._")
	}

	return result
}
