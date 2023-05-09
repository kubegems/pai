package service

import (
	"context"

	batchv1 "k8s.io/api/batch/v1"
	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// TODO: 这些镜像地址应该从配置文件中读取 或者是 编译时注入
const (
	FileBrowserImage             = "harbor.cloudminds.com/library/filebrowser"
	InitDataFromHuggingfaceImage = "harbor.cloudminds.com/library/inithuggingface"
	InitDataFromURLImage         = "harbor.cloudminds.com/library/initdataurl"
	InitCodeRepoImage            = "harbor.cloudminds.com/library/initrepo"

	EnvKeyJobType          = "PAI_JOB_TYPE"
	EnvKeyHuggingfaceKind  = "PAI_HF_KIND"
	EnvKeyHuggingfaceName  = "PAI_HF_NAME"
	EnvKeyHuggingfaceRev   = "PAI_HF_REV"
	EnvKeyHuggingfaceToken = "PAI_HF_TOKEN"
	EnvKeyDataURL          = "PAI_DATA_URL"
	EnvKeyDataFMT          = "PAI_DATA_FMT"
	EnvKeyRepoURL          = "PAI_REPO_URL"
	EnvKeyRepoREV          = "PAI_REPO_REV"
	EnvKeyRepoUser         = "PAI_REPO_USER"
	EnvKeyRepoPass         = "PAI_REPO_PASS"

	// 数据初始化job使用以下固定的卷名字和路径
	CommonDataVolumeName = "pai-datas"
	CommonDataVolumePath = "/datas"

	// job中固定的容器名字
	ContainerNameInitRepo        = "init-repo"
	ContainerNameInitHuggingface = "init-from-hg"
	ContainerNameInitURL         = "init-from-url"
	ContainerNameBrowser         = "file-browser"

	// job的名字前缀
	JobPrefixInitCodeSet  = "job-init-code-"
	JobPrefixInitDataSet  = "job-init-dataset-"
	JobPrefixInitModelSet = "job-init-model-"

	// service 名字前缀
	ServicePreifxBrwoser = "browser-svc-"

	// pod名字前缀
	PodNamePrefixBrowser = "browser-po-"

	// pvc名字前缀
	PVCNamePrefix = "pvc-"

	// Selector label
	PAIBrowserSelectorPvc = "kubegems.io/pai-storage-pvc"
)

// commonResource 为所有的job设置的资源限制
var commonResource v1.ResourceRequirements = v1.ResourceRequirements{
	Limits: v1.ResourceList{
		v1.ResourceCPU:    resource.MustParse("500m"),
		v1.ResourceMemory: resource.MustParse("500Mi"),
	},
	Requests: v1.ResourceList{
		v1.ResourceCPU:    resource.MustParse("500m"),
		v1.ResourceMemory: resource.MustParse("500Mi"),
	},
}

type Labels map[string]string

// StorageSet 为所有的存储类型对象提供统一的文件浏览器和数据初始化功能
// Dataset, Modelset, Codeset, Workspace 等都继承自StorageSet
// StorageSet 本身不会被创建，只是作为其他对象的"基类"存在
// 可以通过StorageSet的方法为其他对象启动文件浏览器和数据初始化job
type StorageSet struct {
	Base     `json:",inline"`
	Region   string `json:"region" validate:"required"`
	Tenant   string `json:"tenant" validate:"required"`
	Capacity string `json:"capacity" validate:"required,disksize"`
	Labels   Labels `json:"labels"`
}

func (s *StorageSet) GetTenant() string {
	return s.Tenant
}

func (s *StorageSet) GetRegion() string {
	return s.Region
}

func (s *StorageSet) SetRegionTenantName(region, tenant, name string) {
	s.Region = region
	s.Tenant = tenant
	s.Name = name
}

type StoreObject interface {
	GetTenant() string
	GetRegion() string
	genInitDataJob() *batchv1.Job
}

// RunInitDataJob 为指定的storageset启动数据初始化job
func (m *CoreService) RunInitDataJob(ctx context.Context, storeObj StoreObject) error {
	// TODO: 对接k8s api
	return nil
	cli, err := m.c.ClientOf(storeObj.GetRegion())
	if err != nil {
		return err
	}
	job := storeObj.genInitDataJob()
	return cli.Create(ctx, job)
}

// 为指定storageset启动文件浏览器服务
func (ss *StorageSet) RunFileBrowser(ctx context.Context, cli client.Client) error {
	// TODO
	// 1. create the pod
	// 2. create the service
	// 3. create the ingress ?
	run, err := ss.IsFileBrowserExist(ctx, cli)
	if err != nil {
		return err
	}
	if run {
		return nil
	}

	cli.Create(ctx, ss.browserPod())
	cli.Create(ctx, ss.browserService())
	return nil
}

// StopFileBrowser 停止指定storageset的文件浏览器服务
func (ss *StorageSet) StopFileBrowser(ctx context.Context, cli client.Client) error {
	if err := cli.Delete(ctx, ss.browserPod()); err != nil {
		return err
	}
	if err := cli.Delete(ctx, ss.browserService()); err != nil {
		return err
	}
	return nil
}

// IsFileBrowserExist 检查指定storageset的文件浏览器服务是否存在
func (ss *StorageSet) IsFileBrowserExist(ctx context.Context, cli client.Client) (bool, error) {
	if err := cli.Get(ctx, types.NamespacedName{Namespace: ss.podName()}, &v1.Pod{}); err != nil {
		if errors.IsNotFound(err) {
			return false, nil
		}
		return false, err
	}
	if err := cli.Get(ctx, types.NamespacedName{Namespace: ss.serviceName()}, &v1.Service{}); err != nil {
		if errors.IsNotFound(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// pvcName StorageSet对应的pvc名字
func (ss *StorageSet) pvcName() string {
	return PVCNamePrefix + ss.Name
}

// pvcVolume storageSet在使用的时候对应的卷声明
func (ss *StorageSet) pvcVolume() v1.Volume {
	return v1.Volume{
		Name: CommonDataVolumeName,
		VolumeSource: v1.VolumeSource{
			PersistentVolumeClaim: &v1.PersistentVolumeClaimVolumeSource{
				ClaimName: ss.pvcName(),
			},
		},
	}
}

// labels 存储类型的标签
func (ss *StorageSet) labels() map[string]string {
	return map[string]string{
		PAIBrowserSelectorPvc: ss.pvcName(),
	}
}

// podName 为文件浏览器服务创建的pod名字
func (ss *StorageSet) podName() string {
	return PodNamePrefixBrowser + ss.Name
}

// browserService 为文件浏览器服务创建的service名字
func (ss *StorageSet) serviceName() string {
	return ServicePreifxBrwoser + ss.Name
}

// browserContainer 为文件浏览器服务创建的容器
func (ss *StorageSet) browserContainer() v1.Container {
	return v1.Container{
		Name:      ContainerNameBrowser,
		Image:     FileBrowserImage,
		Resources: commonResource,
		VolumeMounts: []v1.VolumeMount{
			{
				Name:      CommonDataVolumeName,
				MountPath: CommonDataVolumePath,
			},
		},
	}
}

// browserPod 为文件浏览器服务创建的pod
func (ss *StorageSet) browserPod() *v1.Pod {
	browserPod := &v1.Pod{
		Spec: v1.PodSpec{
			Containers: []v1.Container{
				ss.browserContainer(),
			},
			Volumes: []v1.Volume{ss.pvcVolume()},
		},
	}
	browserPod.SetName(ss.podName())
	browserPod.SetLabels(ss.labels())
	return browserPod
}

// brwoserService 为文件浏览器服务创建的service
func (ss *StorageSet) browserService() *v1.Service {
	browserSvc := &v1.Service{
		Spec: v1.ServiceSpec{
			Ports: []v1.ServicePort{
				{
					Name:       "http",
					Protocol:   v1.ProtocolTCP,
					Port:       8080,
					TargetPort: intstr.FromInt(8080),
				},
			},
			Selector: ss.labels(),
		},
	}
	browserSvc.SetName(ss.serviceName())
	return browserSvc
}

// genInitDataJob 生成初始化数据的job模版
func (ss *StorageSet) genEmptyJob() *batchv1.Job {
	var one int32 = 1
	return &batchv1.Job{
		Spec: batchv1.JobSpec{
			Parallelism:  &one,
			Completions:  &one,
			BackoffLimit: &one,
			Template: v1.PodTemplateSpec{
				Spec: v1.PodSpec{
					Containers: []v1.Container{},
					Volumes:    []v1.Volume{},
				},
			},
		},
	}
}
