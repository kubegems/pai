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

// 所有的codeset modelset workspace 等存储类型对象都继承自StorageSet
// Storage 提供统一的文件浏览器，内容初始化Job 管理

// todo： 这些repo放到内存中，允许运行时curl修改
const (
	FileBrowserImage             = "harbor.cloudminds.com/library/filebrowser"
	InitDataFromHuggingfaceImage = "harbor.cloudminds.com/library/inithuggingface"
	InitDataFromURLImage         = "harbor.cloudminds.com/library/initdataurl"
	InitCodeRepoImage            = "harbor.cloudminds.com/library/initrepo"
)

type StorageSet struct {
	Base     `json:",inline"`
	Region   string            `json:"region" validate:"required"`
	Tenant   string            `json:"tenant" validate:"required"`
	Capacity string            `json:"capacity" validate:"required,disksize"`
	Labels   map[string]string `json:"labels"`
	Status   string            `json:"status"`
}

func (s *StorageSet) GetTenant() string {
	return s.Tenant
}

func (s *StorageSet) GetRegion() string {
	return s.Region
}

type StoreObject interface {
	GetTenant() string
	GetRegion() string
	genInitDataJob() *batchv1.Job
}

func (m *CoreService) RunInitDataJob(ctx context.Context, storeObj StoreObject) error {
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

func (ss *StorageSet) StopFileBrowser(ctx context.Context, cli client.Client) error {
	if err := cli.Delete(ctx, ss.browserPod()); err != nil {
		return err
	}
	if err := cli.Delete(ctx, ss.browserService()); err != nil {
		return err
	}
	return nil
}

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

func (ss *StorageSet) pvcName() string {
	return "pvc-" + ss.Name
}

func (ss *StorageSet) pvcVolume() v1.Volume {
	return v1.Volume{
		Name: "datas",
		VolumeSource: v1.VolumeSource{
			PersistentVolumeClaim: &v1.PersistentVolumeClaimVolumeSource{
				ClaimName: ss.pvcName(),
			},
		},
	}
}

func (ss *StorageSet) labels() map[string]string {
	return map[string]string{
		"gems-pai-storage": ss.Name,
	}
}

func (ss *StorageSet) podName() string {
	return "browser-" + ss.Name
}

func (ss *StorageSet) serviceName() string {
	return "browser-svc-" + ss.Name
}

func (ss *StorageSet) browserContainer() v1.Container {
	return v1.Container{
		Name:  "browser",
		Image: FileBrowserImage,
		Resources: v1.ResourceRequirements{
			Limits: v1.ResourceList{
				v1.ResourceCPU:    resource.MustParse("500m"),
				v1.ResourceMemory: resource.MustParse("500Mi"),
			},
			Requests: v1.ResourceList{
				v1.ResourceCPU:    resource.MustParse("500m"),
				v1.ResourceMemory: resource.MustParse("500Mi"),
			},
		},
		VolumeMounts: []v1.VolumeMount{
			{
				Name:      "datas",
				MountPath: "/datas",
			},
		},
	}
}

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

func (ss *StorageSet) genEmptyJob() *batchv1.Job {
	return &batchv1.Job{
		Spec: batchv1.JobSpec{
			Template: v1.PodTemplateSpec{
				Spec: v1.PodSpec{
					Containers: []v1.Container{},
					Volumes:    []v1.Volume{},
				},
			},
		},
	}
}
