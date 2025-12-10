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

package service

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"kubegems.io/pai/pkg/apis/pai"
)

func TestParseHamiNodeDCUAnnotations(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected []DCUDevice
	}{
		{
			name:  "parse 4 DCU devices",
			input: "DCU-0,4,65520,100,DCU-K100 AI,0,true:DCU-1,4,65520,100,DCU-K100 AI,0,true:DCU-2,4,65520,100,DCU-K100 AI,0,true:DCU-3,4,65520,100,DCU-K100 AI,0,true:",
			expected: []DCUDevice{
				{ID: 0, UUID: "DCU-0", Count: 4, Memory: 65520, Cores: 100, Type: "DCU-K100 AI", Numa: 0, Health: true},
				{ID: 1, UUID: "DCU-1", Count: 4, Memory: 65520, Cores: 100, Type: "DCU-K100 AI", Numa: 0, Health: true},
				{ID: 2, UUID: "DCU-2", Count: 4, Memory: 65520, Cores: 100, Type: "DCU-K100 AI", Numa: 0, Health: true},
				{ID: 3, UUID: "DCU-3", Count: 4, Memory: 65520, Cores: 100, Type: "DCU-K100 AI", Numa: 0, Health: true},
			},
		},
		{
			name:  "parse mixed health status",
			input: "DCU-0,4,65520,100,DCU-K100 AI,0,true:DCU-1,4,65520,100,DCU-K100 AI,0,false:",
			expected: []DCUDevice{
				{ID: 0, UUID: "DCU-0", Count: 4, Memory: 65520, Cores: 100, Type: "DCU-K100 AI", Numa: 0, Health: true},
				{ID: 1, UUID: "DCU-1", Count: 4, Memory: 65520, Cores: 100, Type: "DCU-K100 AI", Numa: 0, Health: false},
			},
		},
		{
			name:     "empty string",
			input:    "",
			expected: nil,
		},
		{
			name:     "no colon separator",
			input:    "DCU-0,4,65520,100,DCU-K100 AI,0,true",
			expected: nil,
		},
		{
			name:     "invalid format - missing fields",
			input:    "DCU-0,4,65520:",
			expected: []DCUDevice{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ParseHamiNodeDCUAnnotations(tt.input)
			if tt.expected == nil {
				if result != nil {
					t.Errorf("expected nil, got %v", result)
				}
				return
			}
			if len(result) != len(tt.expected) {
				t.Errorf("expected %d devices, got %d", len(tt.expected), len(result))
				return
			}
			for i, exp := range tt.expected {
				if result[i].UUID != exp.UUID {
					t.Errorf("device %d: expected UUID %s, got %s", i, exp.UUID, result[i].UUID)
				}
				if result[i].Count != exp.Count {
					t.Errorf("device %d: expected Count %d, got %d", i, exp.Count, result[i].Count)
				}
				if result[i].Memory != exp.Memory {
					t.Errorf("device %d: expected Memory %d, got %d", i, exp.Memory, result[i].Memory)
				}
				if result[i].Cores != exp.Cores {
					t.Errorf("device %d: expected Cores %d, got %d", i, exp.Cores, result[i].Cores)
				}
				if result[i].Type != exp.Type {
					t.Errorf("device %d: expected Type %s, got %s", i, exp.Type, result[i].Type)
				}
				if result[i].Numa != exp.Numa {
					t.Errorf("device %d: expected Numa %d, got %d", i, exp.Numa, result[i].Numa)
				}
				if result[i].Health != exp.Health {
					t.Errorf("device %d: expected Health %v, got %v", i, exp.Health, result[i].Health)
				}
			}
		})
	}
}

func TestGetVDCUResources(t *testing.T) {
	tests := []struct {
		name           string
		node           corev1.Node
		expectedLen    int
		expectedName   string
		expectedMemory int64
		expectedCores  string
	}{
		{
			name: "node with vDCU register annotation",
			node: corev1.Node{
				ObjectMeta: metav1.ObjectMeta{
					Name: "test-node",
					Annotations: map[string]string{
						pai.AnnotationHamiDCURegister: "DCU-0,4,65520,100,DCU-K100 AI,0,true:DCU-1,4,65520,100,DCU-K100 AI,0,true:",
					},
				},
			},
			expectedLen:    1, // aggregated by type
			expectedName:   "DCU-K100 AI",
			expectedMemory: 65520,
			expectedCores:  "100",
		},
		{
			name: "node with vDCU register and product label",
			node: corev1.Node{
				ObjectMeta: metav1.ObjectMeta{
					Name: "test-node",
					Labels: map[string]string{
						pai.LabelHygonDCUProductName: "Hygon-DCU-K100",
					},
					Annotations: map[string]string{
						pai.AnnotationHamiDCURegister: "DCU-0,4,65520,100,DCU-K100 AI,0,true:",
					},
				},
			},
			expectedLen:    1,
			expectedName:   "Hygon-DCU-K100", // label takes precedence
			expectedMemory: 65520,
			expectedCores:  "100",
		},
		{
			name: "node without annotation",
			node: corev1.Node{
				ObjectMeta: metav1.ObjectMeta{
					Name: "test-node",
				},
			},
			expectedLen: 0,
		},
		{
			name: "node with unhealthy devices only",
			node: corev1.Node{
				ObjectMeta: metav1.ObjectMeta{
					Name: "test-node",
					Annotations: map[string]string{
						pai.AnnotationHamiDCURegister: "DCU-0,4,65520,100,DCU-K100 AI,0,false:DCU-1,4,65520,100,DCU-K100 AI,0,false:",
					},
				},
			},
			expectedLen: 0, // unhealthy devices are filtered out
		},
		{
			name: "node with mixed health devices",
			node: corev1.Node{
				ObjectMeta: metav1.ObjectMeta{
					Name: "test-node",
					Annotations: map[string]string{
						pai.AnnotationHamiDCURegister: "DCU-0,4,65520,100,DCU-K100 AI,0,true:DCU-1,4,65520,100,DCU-K100 AI,0,false:",
					},
				},
			},
			expectedLen:    1,
			expectedName:   "DCU-K100 AI",
			expectedMemory: 65520,
			expectedCores:  "100",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := GetVDCUResources(tt.node)
			if len(result) != tt.expectedLen {
				t.Errorf("expected %d resources, got %d", tt.expectedLen, len(result))
				return
			}
			if tt.expectedLen > 0 {
				res := result[0]
				if res.Name != tt.expectedName {
					t.Errorf("expected name %s, got %s", tt.expectedName, res.Name)
				}
				if res.ResourceQuantity.Value() != tt.expectedMemory {
					t.Errorf("expected memory %d, got %d", tt.expectedMemory, res.ResourceQuantity.Value())
				}
				if res.ResourceName != pai.HygonVDCUMemoryResourceName {
					t.Errorf("expected resource name %s, got %s", pai.HygonVDCUMemoryResourceName, res.ResourceName)
				}
				if res.Annotations[pai.AnnotationVDCUCoresSize] != tt.expectedCores {
					t.Errorf("expected cores annotation %s, got %s", tt.expectedCores, res.Annotations[pai.AnnotationVDCUCoresSize])
				}
			}
		})
	}
}

func TestApplyResourceNameVDCU(t *testing.T) {
	opts := &ListSKUOptions{}
	opts.ApplyResourceName("vdcu")

	found := false
	for _, res := range opts.IncludeResources {
		if res == pai.HygonVDCUMemoryResourceName {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected vdcu to include %s resource", pai.HygonVDCUMemoryResourceName)
	}
}

func TestApplyResourceNameCPUExcludesVDCU(t *testing.T) {
	opts := &ListSKUOptions{}
	opts.ApplyResourceName("cpu")

	found := false
	for _, res := range opts.ExcludeResources {
		if res == pai.HygonVDCUMemoryResourceName {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected cpu to exclude %s resource", pai.HygonVDCUMemoryResourceName)
	}
}

func TestSkuFilterDCU(t *testing.T) {
	// 测试 DCU 过滤逻辑
	tests := []struct {
		name       string
		resources  []SKUResource
		filterName string
		expected   bool
	}{
		{
			name: "CPU only SKU should NOT match dcu filter",
			resources: []SKUResource{
				{ResourceName: "cpu"},
				{ResourceName: "memory"},
			},
			filterName: "dcu",
			expected:   false,
		},
		{
			name: "DCU SKU should match dcu filter",
			resources: []SKUResource{
				{ResourceName: "cpu"},
				{ResourceName: "memory"},
				{ResourceName: pai.HygonDCUResourceName},
			},
			filterName: "dcu",
			expected:   true,
		},
		{
			name: "GPU SKU should NOT match dcu filter",
			resources: []SKUResource{
				{ResourceName: "cpu"},
				{ResourceName: "memory"},
				{ResourceName: pai.NvdiaGPUResourceName},
			},
			filterName: "dcu",
			expected:   false,
		},
		{
			name: "vDCU SKU should NOT match dcu filter",
			resources: []SKUResource{
				{ResourceName: "cpu"},
				{ResourceName: "memory"},
				{ResourceName: pai.HygonVDCUMemoryResourceName},
			},
			filterName: "dcu",
			expected:   false,
		},
		{
			name: "vDCU SKU should match vdcu filter",
			resources: []SKUResource{
				{ResourceName: "cpu"},
				{ResourceName: "memory"},
				{ResourceName: pai.HygonVDCUMemoryResourceName},
			},
			filterName: "vdcu",
			expected:   true,
		},
		{
			name: "CPU only SKU should match cpu filter",
			resources: []SKUResource{
				{ResourceName: "cpu"},
				{ResourceName: "memory"},
			},
			filterName: "cpu",
			expected:   true,
		},
		{
			name: "DCU SKU should NOT match cpu filter",
			resources: []SKUResource{
				{ResourceName: "cpu"},
				{ResourceName: "memory"},
				{ResourceName: pai.HygonDCUResourceName},
			},
			filterName: "cpu",
			expected:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := &ListSKUOptions{}
			opts.ApplyResourceName(tt.filterName)

			result := SkuFilter(tt.resources, opts.FilterDeviceNames, opts.IncludeResources, opts.ExcludeResources)
			if result != tt.expected {
				t.Errorf("SkuFilter with %s filter: expected %v, got %v\n  includes: %v\n  excludes: %v",
					tt.filterName, tt.expected, result, opts.IncludeResources, opts.ExcludeResources)
			}
		})
	}
}
