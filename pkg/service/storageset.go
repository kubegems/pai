package service

import (
	"context"
	"encoding/json"
	"net/http"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	v1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/pointer"
	"kubegems.io/kubegems/pkg/utils/httputil/response"
	"kubegems.io/pai/pkg/storage"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

type StorageSetKind string

const (
	StorageSetKindDataset   StorageSetKind = "dataset"
	StorageSetKindModelset  StorageSetKind = "modelset"
	StorageSetKindWorkspace StorageSetKind = "workspace"
	StorageSetKindCodeset   StorageSetKind = "codeset"
	StorageSetKindOutput    StorageSetKind = "output"
)

// StorageSetConfigIface 存储类型配置接口
type StorageSetConfigIface interface {
	InitDataContainerSpec() *v1.Container
}

// StorageSet 为所有的存储类型对象提供统一的文件浏览器和数据初始化功能
// Dataset, Modelset, Codeset, Workspace 等都继承自StorageSet
// StorageSet 本身不会被创建，只是作为其他对象的"基类"存在
// 可以通过StorageSet的方法为其他对象启动文件浏览器和数据初始化job
type StorageSet[T StorageSetConfigIface, F any] struct {
	Base   `json:",inline"`
	Kind   StorageSetKind      `json:"kind"`
	Region string              `json:"region" validate:"required"`
	Tenant string              `json:"tenant" validate:"required"`
	Labels map[string]string   `json:"labels"`
	Config StorageSetConfig[T] `json:"config"`
	Status StorageSetStatus[F] `json:"status"`
}

type StorageSetStatus[T any] struct {
	Status   T      `json:",inline"`
	PVCName  string `json:"pvcName"` // 对应的pvc名字
	Host     string `json:"host"`
	Username string `json:"username"`
	Password string `json:"password"`
}

type StorageSetConfig[F any] struct {
	Config   F                 `json:",inline"` // json can't handle inline on generic type
	Capacity resource.Quantity `json:"capacity" validate:"required,disksize"`
}

func (c StorageSetConfig[T]) MarshalJSON() ([]byte, error) {
	raw, err := json.Marshal(c.Config)
	if err != nil {
		return nil, err
	}
	var tmp map[string]any
	if err := json.Unmarshal(raw, &tmp); err != nil {
		return nil, err
	}
	tmp["capacity"] = c.Capacity.String()
	return json.Marshal(tmp)
}

func (c *StorageSetConfig[T]) UnmarshalJSON(data []byte) error {
	var tmp map[string]any
	if err := json.Unmarshal(data, &tmp); err != nil {
		return err
	}
	if capstr, ok := tmp["capacity"].(string); ok {
		quantity, err := resource.ParseQuantity(capstr)
		if err != nil {
			return err
		}
		c.Capacity = quantity
		delete(tmp, "capacity")
	}
	return json.Unmarshal(data, &c.Config)
}

// pvcName StorageSet对应的pvc名字
func (ss *StorageSet[T, F]) GeneratedPVCName() string {
	return ss.Tenant + "-" + string(ss.Kind) + "-" + ss.Name
}

func ListStorageSet[T StorageSetConfigIface, F any](ctx context.Context, m *CoreService,
	region string, tenant string, kind StorageSetKind,
	opts storage.ListOptions,
) ([]StorageSet[T, F], int64, error) {
	list, total := []StorageSet[T, F]{}, int64(0)
	if err := m.onRT(region, tenant).On(CondEqual("kind", string(kind))).ListWithTotal(ctx, &list, &total); err != nil {
		return nil, total, err
	}
	return list, total, nil
}

func GetStorageSet[T StorageSetConfigIface, F any](ctx context.Context, m *CoreService, ss *StorageSet[T, F]) error {
	if err := staticCheckStorageSet(ss); err != nil {
		return err
	}
	region, tenant, kind, name := ss.Region, ss.Tenant, ss.Kind, ss.Name
	return m.onRT(region, tenant).On(CondEqual("kind", string(kind))).Get(ctx, name, ss)
}

type StorageSetOptions struct {
	CreatePvc bool
}

func CreateStorageSet[T StorageSetConfigIface, F any](ctx context.Context, m *CoreService, ss *StorageSet[T, F],
	options StorageSetOptions,
) error {
	if err := staticCheckStorageSet(ss); err != nil {
		return err
	}
	region, tenant, kind, name := ss.Region, ss.Tenant, ss.Kind, ss.Name
	if err := m.CheckRegionTenant(ctx, region, tenant); err != nil {
		return err
	}
	if options.CreatePvc {
		if err := applyStorageSetPvc(ctx, m, ss); err != nil {
			return err
		}
	}
	if err := RunInitDataJob(ctx, m, ss); err != nil {
		return err
	}
	return m.onRT(region, tenant).On(CondEqual("kind", string(kind))).Create(ctx, name, ss)
}

func UpdateStorageSet[T StorageSetConfigIface, F any](ctx context.Context, m *CoreService, ss *StorageSet[T, F],
	options StorageSetOptions,
) error {
	if err := staticCheckStorageSet(ss); err != nil {
		return err
	}
	region, tenant, kind, name := ss.Region, ss.Tenant, ss.Kind, ss.Name
	if err := m.CheckRegionTenant(ctx, region, tenant); err != nil {
		return err
	}
	if options.CreatePvc {
		if err := applyStorageSetPvc(ctx, m, ss); err != nil {
			return err
		}
	}
	return m.onRT(region, tenant).On(CondEqual("kind", string(kind))).Update(ctx, name, ss)
}

func DeleteStorageSet[T StorageSetConfigIface, F any](ctx context.Context, m *CoreService, ss *StorageSet[T, F]) error {
	if err := staticCheckStorageSet(ss); err != nil {
		return err
	}
	if err := GetStorageSet(ctx, m, ss); err != nil {
		return err
	}
	if err := removeStorageSetPvc(ctx, m, ss); err != nil {
		return err
	}
	return m.onRT(ss.Region, ss.Tenant).On(CondEqual("kind", string(ss.Kind))).Delete(ctx, ss.Name, ss)
}

func staticCheckStorageSet[T StorageSetConfigIface, F any](ss *StorageSet[T, F]) error {
	if ss == nil {
		return response.NewStatusErrorMessage(http.StatusBadRequest, "storageset is required")
	}
	region, tenant, kind, name := ss.Region, ss.Tenant, ss.Kind, ss.Name
	if kind == "" {
		return response.NewStatusErrorMessage(http.StatusBadRequest, "storageset kind is required")
	}
	if region == "" {
		return response.NewStatusErrorMessage(http.StatusBadRequest, "storageset region is required")
	}
	if tenant == "" {
		return response.NewStatusErrorMessage(http.StatusBadRequest, "storageset tenant is required")
	}
	if name == "" {
		return response.NewStatusErrorMessage(http.StatusBadRequest, "storageset name is required")
	}
	return nil
}

func (ss *StorageSet[StorageSetConfigIface, F]) GetJob(namespace string) *batchv1.Job {
	job := ss.genEmptyJob()
	container := ss.Config.Config.InitDataContainerSpec()
	if container == nil {
		return nil
	}
	job.Spec.Template.Spec.Containers = append(job.Spec.Template.Spec.Containers, *container)
	job.Spec.Template.Spec.Volumes = append(job.Spec.Template.Spec.Volumes, ss.pvcVolume())
	job.SetName(JobPrefixInitCodeSet + ss.Name)
	job.SetNamespace(namespace)
	return job
}

func (ss *StorageSet[StorageSetConfigIface, F]) GetPersistentVolumeClaim() *v1.PersistentVolumeClaim {
	pvc := &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{
			Name: ss.GeneratedPVCName(),
		},
		Spec: corev1.PersistentVolumeClaimSpec{
			AccessModes: []corev1.PersistentVolumeAccessMode{
				corev1.ReadWriteMany,
			},
			Resources: corev1.ResourceRequirements{
				Requests: corev1.ResourceList{
					corev1.ResourceStorage: ss.Config.Capacity,
				},
			},
			StorageClassName: pointer.String(TenantStorageClassName(ss.Tenant)),
		},
	}
	return pvc
}

func applyStorageSetPvc[T StorageSetConfigIface, F any](ctx context.Context, m *CoreService, ss *StorageSet[T, F]) error {
	rt, err := m.GetRegionTenant(ctx, ss.Region, ss.Tenant)
	if err != nil {
		return err
	}
	pvc := ss.GetPersistentVolumeClaim()
	pvc.SetNamespace(m.options.Namespace)
	ss.Status.PVCName = pvc.Name
	cli, err := m.c.ClientOf(ss.Region)
	if err != nil {
		return err
	}

	exists := pvc.DeepCopy()
	if _, err := controllerutil.CreateOrUpdate(ctx, cli, exists, func() error {
		// only update storage size
		exists.Spec.Resources.Requests.Storage().Set(pvc.Spec.Resources.Requests.Storage().Value())
		return nil
	}); err != nil {
		return err
	}
	// apply ingress
	applyer := &StorageApplyer{
		namespace: m.options.StoragNamespace,
		client:    cli,
	}
	meta, err := applyer.applyStorageSetIngress(ctx, ss.Tenant, ss.GeneratedPVCName())
	if err != nil {
		return err
	}
	ss.Status.Host, ss.Status.Username, ss.Status.Password = meta.S3Addr, rt.Config.AccessKey, rt.Config.SecretKey
	return nil
}

func removeStorageSetPvc[T StorageSetConfigIface, F any](ctx context.Context, m *CoreService, ss *StorageSet[T, F]) error {
	cli, err := m.c.ClientOf(ss.Region)
	if err != nil {
		return err
	}
	pvcname := ss.Status.PVCName
	if pvcname == "" {
		pvcname = ss.GeneratedPVCName()
	}
	pvc := &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{
		Name:      pvcname,
		Namespace: m.options.Namespace,
	}}
	if err := cli.Delete(ctx, pvc); err != nil {
		if !apierrors.IsNotFound(err) {
			return err
		}
	}
	applyer := &StorageApplyer{
		namespace: m.options.StoragNamespace,
		client:    cli,
	}
	return applyer.removeStorageSetIngress(ctx, ss.Tenant, ss.GeneratedPVCName())
}
