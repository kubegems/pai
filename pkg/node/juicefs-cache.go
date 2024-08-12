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
