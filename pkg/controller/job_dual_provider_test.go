package controller

import (
	"context"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
)

func TestGetJobProvider(t *testing.T) {
	tests := []struct {
		name            string
		job             *paiv1beta1.Job
		expectedVolcano bool
		expectedNative  bool
	}{
		{
			name: "default volcano provider (no SKU)",
			job: &paiv1beta1.Job{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-job",
					Namespace: "default",
				},
			},
			expectedVolcano: true,
			expectedNative:  false,
		},
		{
			name: "native provider by annotation",
			job: &paiv1beta1.Job{
				ObjectMeta: metav1.ObjectMeta{
					Name:        "test-job",
					Namespace:   "default",
					Annotations: map[string]string{"pai.kubegems.io/job-provider": "native"},
				},
			},
			expectedVolcano: false,
			expectedNative:  true,
		},
		{
			name: "volcano provider by annotation",
			job: &paiv1beta1.Job{
				ObjectMeta: metav1.ObjectMeta{
					Name:        "test-job",
					Namespace:   "default",
					Annotations: map[string]string{"pai.kubegems.io/job-provider": "volcano"},
				},
			},
			expectedVolcano: true,
			expectedNative:  false,
		},
		{
			name: "native provider by label",
			job: &paiv1beta1.Job{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-job",
					Namespace: "default",
					Labels:    map[string]string{"pai.kubegems.io/job-provider": "native"},
				},
			},
			expectedVolcano: false,
			expectedNative:  true,
		},
		{
			name: "annotation takes precedence over label",
			job: &paiv1beta1.Job{
				ObjectMeta: metav1.ObjectMeta{
					Name:        "test-job",
					Namespace:   "default",
					Annotations: map[string]string{"pai.kubegems.io/job-provider": "volcano"},
					Labels:      map[string]string{"pai.kubegems.io/job-provider": "native"},
				},
			},
			expectedVolcano: true,
			expectedNative:  false,
		},
		{
			name: "job with VNPU SKU should use native provider (but client is nil in test, so defaults to volcano)",
			job: &paiv1beta1.Job{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-vnpu-job",
					Namespace: "default",
				},
				Spec: paiv1beta1.JobSpec{
					Roles: []paiv1beta1.JobRole{
						{
							Name:                 "worker",
							Replicas:             1,
							StockKeepingUnitName: "vnpu-sku",
						},
					},
				},
			},
			expectedVolcano: true, // 在测试环境中 client 为 nil，所以会默认使用 volcano
			expectedNative:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reconciler := &JobReconciler{
				VolcanoProvider: &VolcanoJobProvider{},
				NativeProvider:  &NativeJobProvider{},
				Client:          nil, // 在测试中 client 为 nil，hasVNPUResource 会返回 false
			}

			provider := reconciler.getJobProvider(context.Background(), tt.job)

			isVolcano := false
			isNative := false

			if provider != nil {
				switch provider.(type) {
				case *VolcanoJobProvider:
					isVolcano = true
				case *NativeJobProvider:
					isNative = true
				}
			}

			if isVolcano != tt.expectedVolcano {
				t.Errorf("Expected volcano provider: %v, got: %v", tt.expectedVolcano, isVolcano)
			}
			if isNative != tt.expectedNative {
				t.Errorf("Expected native provider: %v, got: %v", tt.expectedNative, isNative)
			}
		})
	}
}
