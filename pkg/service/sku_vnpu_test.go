package service

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"kubegems.io/pai/pkg/apis/pai"
)

// TestParseConfig 测试 YAML 解析功能
func TestParseConfig(t *testing.T) {
	tests := []struct {
		name     string
		yamlData string
		wantErr  bool
		validate func(*testing.T, *HAMIDeviceConfig)
	}{
		{
			name: "valid config with Ascend 910B2",
			yamlData: `
vnpus:
  - chipName: "Ascend910B2"
    commonWord: "Ascend910B"
    resourceName: "huawei.com/Ascend910B2"
    resourceMemoryName: "huawei.com/Ascend910B2-memory"
    memoryAllocatable: 65536
    memoryCapacity: 65536
    aiCore: 64
    templates:
      - name: "1c8g"
        memory: 8192
        aiCore: 1
      - name: "2c16g"
        memory: 16384
        aiCore: 2
      - name: "4c32g"
        memory: 32768
        aiCore: 4
`,
			wantErr: false,
			validate: func(t *testing.T, cfg *HAMIDeviceConfig) {
				if len(cfg.VNPUs) != 1 {
					t.Errorf("expected 1 VNPU, got %d", len(cfg.VNPUs))
				}
				if cfg.VNPUs[0].ChipName != "Ascend910B2" {
					t.Errorf("expected ChipName 'Ascend910B2', got '%s'", cfg.VNPUs[0].ChipName)
				}
				if cfg.VNPUs[0].MemoryCapacity != 65536 {
					t.Errorf("expected MemoryCapacity 65536, got %d", cfg.VNPUs[0].MemoryCapacity)
				}
				if len(cfg.VNPUs[0].Templates) != 3 {
					t.Errorf("expected 3 templates, got %d", len(cfg.VNPUs[0].Templates))
				}
			},
		},
		{
			name: "valid config with multiple vnpus - 910B2 and 910B3",
			yamlData: `
vnpus:
  - chipName: "Ascend910B2"
    commonWord: "Ascend910B"
    resourceName: "huawei.com/Ascend910B2"
    resourceMemoryName: "huawei.com/Ascend910B2-memory"
    memoryAllocatable: 65536
    memoryCapacity: 65536
    aiCore: 64
    templates:
      - name: "1c8g"
        memory: 8192
        aiCore: 1
      - name: "4c32g"
        memory: 32768
        aiCore: 4
  - chipName: "Ascend910B3"
    commonWord: "Ascend910B"
    resourceName: "huawei.com/Ascend910B3"
    resourceMemoryName: "huawei.com/Ascend910B3-memory"
    memoryAllocatable: 65536
    memoryCapacity: 65536
    aiCore: 64
    templates:
      - name: "1c8g"
        memory: 8192
        aiCore: 1
      - name: "2c16g"
        memory: 16384
        aiCore: 2
      - name: "8c64g"
        memory: 65536
        aiCore: 8
`,
			wantErr: false,
			validate: func(t *testing.T, cfg *HAMIDeviceConfig) {
				if len(cfg.VNPUs) != 2 {
					t.Errorf("expected 2 VNPUs, got %d", len(cfg.VNPUs))
				}
				if cfg.VNPUs[0].ChipName != "Ascend910B2" {
					t.Errorf("expected first ChipName 'Ascend910B2', got '%s'", cfg.VNPUs[0].ChipName)
				}
				if cfg.VNPUs[1].ChipName != "Ascend910B3" {
					t.Errorf("expected second ChipName 'Ascend910B3', got '%s'", cfg.VNPUs[1].ChipName)
				}
			},
		},
		{
			name:     "empty config",
			yamlData: `vnpus: []`,
			wantErr:  false,
			validate: func(t *testing.T, cfg *HAMIDeviceConfig) {
				if len(cfg.VNPUs) != 0 {
					t.Errorf("expected 0 VNPUs, got %d", len(cfg.VNPUs))
				}
			},
		},
		{
			name:     "invalid yaml",
			yamlData: `invalid: yaml: content: [`,
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			accessor := NewHamiConfigAccessorWithLoader(nil, false)
			cfg, err := accessor.ParseConfig([]byte(tt.yamlData))

			if (err != nil) != tt.wantErr {
				t.Errorf("ParseConfig() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if !tt.wantErr && tt.validate != nil {
				tt.validate(t, cfg)
			}
		})
	}
}

// TestProcessVNPUSKUs 测试数据处理逻辑
func TestProcessVNPUSKUs(t *testing.T) {
	tests := []struct {
		name     string
		config   *HAMIDeviceConfig
		node     corev1.Node
		expected int // expected number of SKU resources
		validate func(*testing.T, []SKUResource)
	}{
		{
			name: "node with Ascend 910B2",
			config: &HAMIDeviceConfig{
				VNPUs: []HAMIVNPUConfig{
					{
						ChipName:           "Ascend910B2",
						ResourceName:       "huawei.com/Ascend910B2",
						ResourceMemoryName: "huawei.com/Ascend910B2-memory",
						MemoryCapacity:     65536,
						Templates: []HAMIVNPUTemplate{
							{Name: "1c8g", Memory: 8192, AICore: 1},
							{Name: "2c16g", Memory: 16384, AICore: 2},
							{Name: "4c32g", Memory: 32768, AICore: 4},
						},
					},
				},
			},
			node: corev1.Node{
				ObjectMeta: metav1.ObjectMeta{
					Name: "test-node-910b2",
					Labels: map[string]string{
						pai.LabelHuaweiNPUProductName: "huawei-Ascend910",
					},
				},
				Status: corev1.NodeStatus{
					Capacity: corev1.ResourceList{
						corev1.ResourceName("huawei.com/Ascend910B2"): resource.MustParse("8"),
					},
				},
			},
			expected: 1,
			validate: func(t *testing.T, resources []SKUResource) {
				if len(resources) != 1 {
					t.Errorf("expected 1 resource, got %d", len(resources))
					return
				}
				res := resources[0]
				if res.Name != "huawei-Ascend910" {
					t.Errorf("expected Name 'huawei-Ascend910', got '%s'", res.Name)
				}
				if res.ResourceName != "huawei.com/Ascend910B2-memory" {
					t.Errorf("expected ResourceName 'huawei.com/Ascend910B2-memory', got '%s'", res.ResourceName)
				}
				if len(res.Choices) != 3 {
					t.Errorf("expected 3 choices, got %d", len(res.Choices))
				}
				expectedChoices := []string{"8192", "16384", "32768"}
				for i, choice := range res.Choices {
					if choice != expectedChoices[i] {
						t.Errorf("expected choice[%d] '%s', got '%s'", i, expectedChoices[i], choice)
					}
				}
			},
		},
		{
			name: "node with Ascend 910B3",
			config: &HAMIDeviceConfig{
				VNPUs: []HAMIVNPUConfig{
					{
						ChipName:           "Ascend910B3",
						ResourceName:       "huawei.com/Ascend910B3",
						ResourceMemoryName: "huawei.com/Ascend910B3-memory",
						MemoryCapacity:     65536,
						Templates: []HAMIVNPUTemplate{
							{Name: "1c8g", Memory: 8192, AICore: 1},
							{Name: "8c64g", Memory: 65536, AICore: 8},
						},
					},
				},
			},
			node: corev1.Node{
				ObjectMeta: metav1.ObjectMeta{
					Name: "test-node-910b3",
					Labels: map[string]string{
						pai.LabelHuaweiNPUProductName: "huawei-Ascend910",
					},
				},
				Status: corev1.NodeStatus{
					Capacity: corev1.ResourceList{
						corev1.ResourceName("huawei.com/Ascend910B3"): resource.MustParse("8"),
					},
				},
			},
			expected: 1,
			validate: func(t *testing.T, resources []SKUResource) {
				if len(resources) != 1 {
					t.Errorf("expected 1 resource, got %d", len(resources))
					return
				}
				res := resources[0]
				if res.Name != "huawei-Ascend910" {
					t.Errorf("expected Name 'huawei-Ascend910', got '%s'", res.Name)
				}
				if len(res.Choices) != 2 {
					t.Errorf("expected 2 choices, got %d", len(res.Choices))
				}
			},
		},
		{
			name: "node without matching resources",
			config: &HAMIDeviceConfig{
				VNPUs: []HAMIVNPUConfig{
					{
						ChipName:           "Ascend910",
						ResourceName:       "huawei.com/Ascend910",
						ResourceMemoryName: "huawei.com/Ascend910-memory",
						MemoryCapacity:     32768,
						Templates:          []HAMIVNPUTemplate{},
					},
				},
			},
			node: corev1.Node{
				ObjectMeta: metav1.ObjectMeta{
					Name: "test-node",
				},
				Status: corev1.NodeStatus{
					Capacity: corev1.ResourceList{
						corev1.ResourceCPU: resource.MustParse("32"),
					},
				},
			},
			expected: 0,
		},
		{
			name: "node with nil capacity",
			config: &HAMIDeviceConfig{
				VNPUs: []HAMIVNPUConfig{
					{
						ChipName:     "Ascend910",
						ResourceName: "huawei.com/Ascend910",
					},
				},
			},
			node: corev1.Node{
				ObjectMeta: metav1.ObjectMeta{
					Name: "test-node",
				},
				Status: corev1.NodeStatus{
					Capacity: nil,
				},
			},
			expected: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			accessor := NewHamiConfigAccessorWithLoader(nil, false)
			resources := accessor.ProcessVNPUSKUs(tt.config, tt.node)

			if len(resources) != tt.expected {
				t.Errorf("expected %d resources, got %d", tt.expected, len(resources))
			}

			if tt.validate != nil {
				tt.validate(t, resources)
			}
		})
	}
}

// TestStaticConfigLoader 测试静态配置加载器
func TestStaticConfigLoader(t *testing.T) {
	yamlData := `
vnpus:
  - chipName: "Ascend910B2"
    commonWord: "Ascend910B"
    resourceName: "huawei.com/Ascend910B2"
    resourceMemoryName: "huawei.com/Ascend910B2-memory"
    memoryAllocatable: 65536
    memoryCapacity: 65536
    aiCore: 64
    templates:
      - name: "1c8g"
        memory: 8192
        aiCore: 1
      - name: "2c16g"
        memory: 16384
        aiCore: 2
      - name: "4c32g"
        memory: 32768
        aiCore: 4
`

	loader := NewStaticConfigLoader([]byte(yamlData))
	accessor := NewHamiConfigAccessorWithLoader(loader, false)

	node := corev1.Node{
		ObjectMeta: metav1.ObjectMeta{
			Name: "test-node-910b2",
			Labels: map[string]string{
				pai.LabelHuaweiNPUProductName: "huawei-Ascend910",
			},
		},
		Status: corev1.NodeStatus{
			Capacity: corev1.ResourceList{
				corev1.ResourceName("huawei.com/Ascend910B2"): resource.MustParse("8"),
			},
		},
	}

	ctx := context.Background()
	resources := accessor.GetVnpuSKUs(ctx, nil, node)

	if len(resources) != 1 {
		t.Errorf("expected 1 resource, got %d", len(resources))
	}

	if len(resources) > 0 {
		if resources[0].Name != "huawei-Ascend910" {
			t.Errorf("expected resource name 'huawei-Ascend910', got '%s'", resources[0].Name)
		}
		if len(resources[0].Choices) != 3 {
			t.Errorf("expected 3 choices, got %d", len(resources[0].Choices))
		}
	}
}

// TestStaticConfigLoaderWith910B3 测试 910B3 配置
func TestStaticConfigLoaderWith910B3(t *testing.T) {
	yamlData := `
vnpus:
  - chipName: "Ascend910B3"
    commonWord: "Ascend910B"
    resourceName: "huawei.com/Ascend910B3"
    resourceMemoryName: "huawei.com/Ascend910B3-memory"
    memoryAllocatable: 65536
    memoryCapacity: 65536
    aiCore: 64
    templates:
      - name: "1c8g"
        memory: 8192
        aiCore: 1
      - name: "2c16g"
        memory: 16384
        aiCore: 2
      - name: "8c64g"
        memory: 65536
        aiCore: 8
`

	loader := NewStaticConfigLoader([]byte(yamlData))
	accessor := NewHamiConfigAccessorWithLoader(loader, false)

	node := corev1.Node{
		ObjectMeta: metav1.ObjectMeta{
			Name: "test-node-910b3",
			Labels: map[string]string{
				pai.LabelHuaweiNPUProductName: "huawei-Ascend910",
			},
		},
		Status: corev1.NodeStatus{
			Capacity: corev1.ResourceList{
				corev1.ResourceName("huawei.com/Ascend910B3"): resource.MustParse("8"),
			},
		},
	}

	ctx := context.Background()
	resources := accessor.GetVnpuSKUs(ctx, nil, node)

	if len(resources) != 1 {
		t.Errorf("expected 1 resource, got %d", len(resources))
	}

	if len(resources) > 0 {
		if resources[0].Name != "huawei-Ascend910" {
			t.Errorf("expected resource name 'huawei-Ascend910', got '%s'", resources[0].Name)
		}
		if len(resources[0].Choices) != 3 {
			t.Errorf("expected 3 choices, got %d", len(resources[0].Choices))
		}
	}
}

// TestDisabledAccessor 测试禁用状态
func TestDisabledAccessor(t *testing.T) {
	loader := NewStaticConfigLoader([]byte(`vnpus: []`))
	accessor := NewHamiConfigAccessorWithLoader(loader, true) // disabled = true

	node := corev1.Node{
		Status: corev1.NodeStatus{
			Capacity: corev1.ResourceList{
				corev1.ResourceCPU: resource.MustParse("32"),
			},
		},
	}

	ctx := context.Background()
	resources := accessor.GetVnpuSKUs(ctx, nil, node)

	if len(resources) != 0 {
		t.Errorf("expected 0 resources for disabled accessor, got %d", len(resources))
	}
}
