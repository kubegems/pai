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

package node

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v3/disk"
	"kubegems.io/pai/pkg/apis/pai"
)

func JuicefsCacheFunc(ctx context.Context, update chan<- AnnotationAndLabels) error {
	tim := time.NewTimer(0)
	prev := AnnotationAndLabels{}
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tim.C:
			newinfo := getCacheInfo(ctx)
			// skip if no change
			if !reflect.DeepEqual(prev, newinfo) {
				update <- newinfo
			}
			tim.Reset(10 * time.Second)
		}
	}
}

func getCacheInfo(ctx context.Context) AnnotationAndLabels {
	an := AnnotationAndLabels{
		Labels: map[string]string{
			pai.LabelFeatureCacheMountStatus: "false",
		},
	}
	diskPart, err := disk.PartitionsWithContext(ctx, true)
	if err != nil {
		return an
	}

	for _, part := range diskPart {
		// ignore insensitivity
		if strings.EqualFold(part.Mountpoint, "/var/jfsCache") {
			diskUsed, err := disk.UsageWithContext(ctx, part.Mountpoint)
			if err != nil {
				return an
			}
			an.Labels[pai.LabelFeatureCacheMountStatus] = "true"
			an.Labels[pai.LabelFeatureCacheMountSize] = fmt.Sprintf("%d", diskUsed.Total/1024/1024/1024)
			break
		}
	}
	return an
}
