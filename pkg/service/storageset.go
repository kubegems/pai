package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"golang.org/x/exp/maps"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"kubegems.io/kubegems/pkg/utils/httputil/response"
	"kubegems.io/pai/pkg/apis/pai"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	"kubegems.io/pai/pkg/storage"
	"sigs.k8s.io/controller-runtime/pkg/client"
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

// StorageSet 为所有的存储类型对象提供统一的文件浏览器和数据初始化功能
// Dataset, Modelset, Codeset, Workspace 等都继承自StorageSet
// StorageSet 本身不会被创建，只是作为其他对象的"基类"存在
// 可以通过StorageSet的方法为其他对象启动文件浏览器和数据初始化job
type StorageSet[T any, F any] struct {
	Base `json:",inline"`
	// FullName string              `json:"fullName"` // full name is pai storage set name
	Kind   StorageSetKind      `json:"kind"`
	Region string              `json:"region" validate:"required"`
	Tenant string              `json:"tenant" validate:"required"`
	Labels map[string]string   `json:"labels"`
	Config StorageSetConfig[T] `json:"config"`
	Status StorageSetStatus[F] `json:"status"`
}

func (s StorageSet[T, F]) To(paiss *paiv1beta1.StorageSet, ns string) {
	s.Base.To(paiss)
	paiss.Name = GenerateStorageSetName(string(s.Kind), s.Tenant, s.Name)
	paiss.Namespace = ns
	paiss.Spec.Capacity = s.Config.Capacity
	paiss.Spec.IsVirtual = s.Kind == StorageSetKindCodeset
	pai.MergeLabelsAnnotations(paiss,
		map[string]string{
			pai.LabelTenant:         s.Tenant,
			pai.LabelStorageSetKind: string(s.Kind),
		},
		nil,
	)
}

func (s *StorageSet[T, F]) From(paiss *paiv1beta1.StorageSet) {
	s.Base.From(paiss)
	s.Tenant = paiss.Labels[pai.LabelTenant]
	s.Config.Capacity = paiss.Spec.Capacity
	s.Kind = StorageSetKind(paiss.Labels[pai.LabelStorageSetKind])
}

type StorageSetStatus[T any] struct {
	Status   T      `json:",inline"`
	Host     string `json:"host"`
	Username string `json:"username"`
	Password string `json:"password"`
	Bucket   string `json:"bucket"`
}

type StorageSetConfig[F any] struct {
	Config   F                 `json:",inline"` // json can't handle inline on generic type
	Capacity resource.Quantity `json:"capacity"`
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
		if capstr != "" {
			quantity, err := resource.ParseQuantity(capstr)
			if err != nil {
				c.Capacity = resource.Quantity{Format: resource.BinarySI}
			} else {
				c.Capacity = quantity
			}
			delete(tmp, "capacity")
		}
	}
	return json.Unmarshal(data, &c.Config)
}

func ListStorageSet[T any, F any](ctx context.Context, m *CoreService,
	region string, tenant string, kind StorageSetKind,
	opts storage.ListOptions,
) ([]StorageSet[T, F], int64, error) {
	list, total := []StorageSet[T, F]{}, int64(0)
	if err := m.onRT(region, tenant).On(CondEqual("kind", string(kind))).ListWithTotal(ctx, &list, &total); err != nil {
		return nil, total, err
	}
	return list, total, nil
}

func GetStorageSet[T any, F any](ctx context.Context, m *CoreService, ss *StorageSet[T, F]) error {
	if err := staticCheckStorageSet(ss); err != nil {
		return err
	}
	region, tenant, kind, name := ss.Region, ss.Tenant, ss.Kind, ss.Name
	if err := m.onRT(region, tenant).On(CondEqual("kind", string(kind))).Get(ctx, name, ss); err != nil {
		return err
	}
	if err := getPaiStorageSet(ctx, m, ss); err != nil {
		return err
	}
	return nil
}

type StorageSetOptions struct {
	CreatePvc bool
}

func CreateStorageSet[T any, F any](ctx context.Context, m *CoreService, ss *StorageSet[T, F]) error {
	if err := staticCheckStorageSet(ss); err != nil {
		return err
	}
	region, tenant, kind, name := ss.Region, ss.Tenant, ss.Kind, ss.Name
	if err := m.CheckRegionTenant(ctx, region, tenant); err != nil {
		return err
	}
	if err := applyPaiStorageSet(ctx, m, ss); err != nil {
		return err
	}
	return m.onRT(region, tenant).On(CondEqual("kind", string(kind))).Create(ctx, name, ss)
}

func UpdateStorageSet[T any, F any](ctx context.Context, m *CoreService, ss *StorageSet[T, F]) error {
	if err := staticCheckStorageSet(ss); err != nil {
		return err
	}
	region, tenant, kind, name := ss.Region, ss.Tenant, ss.Kind, ss.Name
	if err := m.CheckRegionTenant(ctx, region, tenant); err != nil {
		return err
	}
	if err := applyPaiStorageSet(ctx, m, ss); err != nil {
		return err
	}
	return m.onRT(region, tenant).On(CondEqual("kind", string(kind))).Update(ctx, name, ss)
}

func DeleteStorageSet[T any, F any](ctx context.Context, m *CoreService, ss *StorageSet[T, F]) error {
	if err := staticCheckStorageSet(ss); err != nil {
		return err
	}
	if err := removePaiStorageSet(ctx, m, ss); err != nil {
		return err
	}
	return m.onRT(ss.Region, ss.Tenant).On(CondEqual("kind", string(ss.Kind))).Delete(ctx, ss.Name, ss)
}

func staticCheckStorageSet[T any, F any](ss *StorageSet[T, F]) error {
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

func getPaiStorageSet[T any, F any](ctx context.Context, m *CoreService, ss *StorageSet[T, F]) error {
	storageset := &paiv1beta1.StorageSet{}
	cli, err := m.c.ClientOf(ss.Region)
	if err != nil {
		return err
	}
	name, namespace := GenerateStorageSetName(ss.Tenant, string(ss.Kind), ss.Name), m.options.Namespace
	if err := client.IgnoreNotFound(
		cli.Get(ctx, client.ObjectKey{Name: name, Namespace: namespace}, storageset)); err != nil {
		return err
	}
	ss.Config.Capacity = storageset.Spec.Capacity
	if s3 := storageset.Status.S3; s3 != nil {
		ss.Status.Host = s3.Endpoint
		ss.Status.Username = s3.AccessKey
		ss.Status.Password = s3.SecretKey
		ss.Status.Bucket = s3.Bucket
	}
	return nil
}

func applyPaiStorageSet[T any, F any](ctx context.Context, m *CoreService, ss *StorageSet[T, F]) error {
	storageset := &paiv1beta1.StorageSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:      GenerateStorageSetName(ss.Tenant, string(ss.Kind), ss.Name),
			Namespace: m.options.Namespace,
			Labels: map[string]string{
				pai.LabelTenant:         ss.Tenant, // used in controller
				pai.LabelStorageSetKind: string(ss.Kind),
			},
		},
		Spec: paiv1beta1.StorageSetSpec{
			Capacity:  ss.Config.Capacity,
			IsVirtual: ss.Kind == StorageSetKindCodeset,
		},
	}
	cli, err := m.c.ClientOf(ss.Region)
	if err != nil {
		return err
	}
	exists := storageset.DeepCopy()
	if _, err := controllerutil.CreateOrUpdate(ctx, cli, exists, func() error {
		exists.Spec = storageset.Spec
		maps.Copy(exists.Labels, storageset.Labels)
		maps.Copy(exists.Annotations, storageset.Annotations)
		return nil
	}); err != nil {
		return err
	}
	return nil
}

func removePaiStorageSet[T any, F any](ctx context.Context, m *CoreService, ss *StorageSet[T, F]) error {
	cli, err := m.c.ClientOf(ss.Region)
	if err != nil {
		return err
	}
	ssname := GenerateStorageSetName(ss.Tenant, string(ss.Kind), ss.Name)
	paiss := &paiv1beta1.StorageSet{ObjectMeta: metav1.ObjectMeta{Name: ssname, Namespace: m.options.Namespace}}
	return client.IgnoreNotFound(cli.Delete(ctx, paiss))
}

func GenerateStorageSetName(kind, tenant, name string) string {
	return fmt.Sprintf("%s-%s-%s", kind, tenant, name)
}
