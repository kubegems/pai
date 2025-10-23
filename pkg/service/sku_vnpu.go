package service

import (
	"context"
	"fmt"
	"os"
	"sync"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"kubegems.io/pai/pkg/apis/pai"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"
)

// ConfigLoader 接口用于加载配置数据
type ConfigLoader interface {
	LoadConfig(ctx context.Context) ([]byte, error)
}

// K8sConfigLoader 从 Kubernetes ConfigMap 加载配置
type K8sConfigLoader struct {
	cli       client.Client
	namespace string
	name      string
	key       string
}

func NewK8sConfigLoader(cli client.Client, namespace, name, key string) *K8sConfigLoader {
	return &K8sConfigLoader{
		cli:       cli,
		namespace: namespace,
		name:      name,
		key:       key,
	}
}

func (l *K8sConfigLoader) LoadConfig(ctx context.Context) ([]byte, error) {
	cm := &corev1.ConfigMap{}
	if err := l.cli.Get(ctx, client.ObjectKey{Namespace: l.namespace, Name: l.name}, cm); err != nil {
		return nil, err
	}
	if data, ok := cm.Data[l.key]; ok {
		return []byte(data), nil
	}
	return []byte{}, nil
}

// StaticConfigLoader 从静态数据加载配置 (用于测试)
type StaticConfigLoader struct {
	data []byte
}

func NewStaticConfigLoader(data []byte) *StaticConfigLoader {
	return &StaticConfigLoader{data: data}
}

func (l *StaticConfigLoader) LoadConfig(ctx context.Context) ([]byte, error) {
	return l.data, nil
}

// HAMIConfigAccessor 从hami configmap中获取vnpu的配置信息
// 由于这个配置是不常变动的，所以本地缓存一份，每10分钟重新拉取一次
type HAMIConfigAccessor struct {
	loader       ConfigLoader
	lastFetch    int64
	cachedConfig *HAMIDeviceConfig
	lock         sync.RWMutex
	disabled     bool
}

func NewHamiConfigAccessor() *HAMIConfigAccessor {
	disabled := os.Getenv("HAMI_DISABLED") == "yes"
	return &HAMIConfigAccessor{
		loader:       nil, // will be created on first use
		lastFetch:    0,
		lock:         sync.RWMutex{},
		cachedConfig: nil,
		disabled:     disabled,
	}
}

// NewHamiConfigAccessorWithLoader 使用自定义 loader 创建 accessor (用于测试)
func NewHamiConfigAccessorWithLoader(loader ConfigLoader, disabled bool) *HAMIConfigAccessor {
	return &HAMIConfigAccessor{
		loader:       loader,
		lastFetch:    0,
		lock:         sync.RWMutex{},
		cachedConfig: nil,
		disabled:     disabled,
	}
}

type HAMIVNPUTemplate struct {
	Name   string `yaml:"name"`
	Memory int    `yaml:"memory"`
	AICore int    `yaml:"aiCore"`
}
type HAMIVNPUConfig struct {
	ChipName           string             `yaml:"chipName"`
	CommonWord         string             `yaml:"commonWord"`
	ResourceName       string             `yaml:"resourceName"`
	ResourceMemoryName string             `yaml:"resourceMemoryName"`
	MemoryAllocatable  int                `yaml:"memoryAllocatable"`
	MemoryCapacity     int                `yaml:"memoryCapacity"`
	AICore             int                `yaml:"aiCore"`
	Templates          []HAMIVNPUTemplate `yaml:"templates"`
}
type HAMIDeviceConfig struct {
	VNPUs []HAMIVNPUConfig `yaml:"vnpus"`
}

// ParseConfig 解析配置数据 (可导出用于测试)
func (a *HAMIConfigAccessor) ParseConfig(data []byte) (*HAMIDeviceConfig, error) {
	configs := &HAMIDeviceConfig{}
	if len(data) > 0 {
		if err := yaml.Unmarshal(data, configs); err != nil {
			return nil, err
		}
	}
	return configs, nil
}

func (a *HAMIConfigAccessor) fetch(ctx context.Context, cli client.Client) (*HAMIDeviceConfig, error) {
	// 创建 loader (如果还没有创建)
	if a.loader == nil {
		namespace := os.Getenv("HAMI_NAMESPACE")
		if namespace == "" {
			namespace = "hami-system"
		}
		name := os.Getenv("HAMI_SCHEDULER_DEVICE_CM_NAME")
		if name == "" {
			name = "hami-scheduler-device"
		}
		key := os.Getenv("HAMI_SCHEDULER_DEVICE_KEY")
		if key == "" {
			key = "device-config.yaml"
		}
		a.loader = NewK8sConfigLoader(cli, namespace, name, key)
	}

	data, err := a.loader.LoadConfig(ctx)
	if err != nil {
		return nil, err
	}
	configs, err := a.ParseConfig(data)
	if err != nil {
		return nil, err
	}
	a.lock.Lock()
	a.cachedConfig = configs
	a.lastFetch = metav1.Now().Unix()
	a.lock.Unlock()
	return configs, nil
}

func (a *HAMIConfigAccessor) getConfig(ctx context.Context, cli client.Client) (*HAMIDeviceConfig, error) {
	a.lock.RLock()
	cached := a.cachedConfig
	lastFetch := a.lastFetch
	a.lock.RUnlock()
	if cached != nil && metav1.Now().Unix()-lastFetch < 600 {
		return cached, nil
	}
	return a.fetch(ctx, cli)
}

// ProcessVNPUSKUs 处理配置生成 SKU 资源列表 (可导出用于测试)
func (a *HAMIConfigAccessor) ProcessVNPUSKUs(cfg *HAMIDeviceConfig, node corev1.Node) []SKUResource {
	if node.Status.Capacity == nil {
		return nil
	}
	var results []SKUResource
	for _, vnpu := range cfg.VNPUs {
		resname := corev1.ResourceName(vnpu.ResourceName)
		total := node.Status.Capacity.Name(resname, resource.DecimalSI)
		if total.IsZero() {
			continue
		}
		totalMemoryQty := resource.MustParse(fmt.Sprintf("%d", vnpu.MemoryCapacity))
		memoryResname := corev1.ResourceName(vnpu.ResourceMemoryName)
		choices := []string{}
		for _, template := range vnpu.Templates {
			choices = append(choices, fmt.Sprintf("%d", template.Memory))
		}
		instance := SKUResource{
			Name:             vnpu.ResourceName,
			ResourceName:     memoryResname,
			ResourceQuantity: totalMemoryQty,
			Choices:          choices,
		}
		if labels := node.Labels; labels != nil {
			if product, ok := labels[pai.LabelHuaweiNPUProductName]; ok {
				if instance.Name == "" {
					instance.Name = product
				}
				instance.Labels = map[string]string{pai.LabelHuaweiNPUProductName: product}
			}
		}
		results = append(results, instance)
	}
	return results
}

func (a *HAMIConfigAccessor) GetVnpuSKUs(ctx context.Context, cli client.Client, node corev1.Node) []SKUResource {
	if a.disabled {
		return nil
	}
	cfg, err := a.getConfig(ctx, cli)
	if err != nil {
		return nil
	}
	return a.ProcessVNPUSKUs(cfg, node)
}

func (a *HAMIConfigAccessor) GetVNPUResources(ctx context.Context, cli client.Client) []corev1.ResourceName {
	if a.disabled {
		return nil
	}
	cfg, err := a.getConfig(ctx, cli)
	if err != nil {
		return nil
	}
	vnpuResources := []corev1.ResourceName{}
	for _, vnpu := range cfg.VNPUs {
		vnpuResources = append(vnpuResources, corev1.ResourceName(vnpu.ResourceMemoryName))
	}
	return vnpuResources
}
