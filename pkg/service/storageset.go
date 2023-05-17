package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"golang.org/x/exp/maps"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/selection"
	"kubegems.io/kubegems/pkg/utils/httputil/response"
	"kubegems.io/pai/pkg/apis/pai"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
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
	labels := map[string]string{}
	maps.Copy(labels, s.Labels)
	maps.Copy(labels, map[string]string{
		pai.LabelTenant:         s.Tenant,
		pai.LabelStorageSetKind: string(s.Kind),
	})
	pai.MergeLabelsAnnotations(paiss, labels, nil)
}

func (s *StorageSet[T, F]) From(paiss *paiv1beta1.StorageSet) {
	s.Base.From(paiss)
	s.Kind = StorageSetKind(paiss.Labels[pai.LabelStorageSetKind])
	s.Tenant = paiss.Labels[pai.LabelTenant]
	s.Name = SplitStorageSetName(string(s.Kind), s.Tenant, paiss.Name)
	s.Config.Capacity = paiss.Spec.Capacity
	s.Labels = paiss.Labels
	if s3 := paiss.Status.S3; s3 != nil {
		s.Status.Host = s3.Endpoint
		s.Status.Username = s3.AccessKey
		s.Status.Password = s3.SecretKey
		s.Status.Bucket = s3.Bucket
	}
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
	selector labels.Selector,
) ([]StorageSet[T, F], error) {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return nil, err
	}
	if selector == nil {
		selector = labels.NewSelector()
	}
	selector, err = addToSelector(selector, map[string]string{
		pai.LabelStorageSetKind: string(kind),
		pai.LabelTenant:         tenant,
	})
	if err != nil {
		return nil, err
	}
	sslist := &paiv1beta1.StorageSetList{}
	if err := cli.List(ctx, sslist,
		client.InNamespace(m.options.Namespace),
		client.MatchingLabelsSelector{Selector: selector}); err != nil {
		return nil, err
	}
	list := []StorageSet[T, F]{}
	for _, ss := range sslist.Items {
		s := StorageSet[T, F]{Region: region, Tenant: tenant}
		s.From(&ss)
		list = append(list, s)
	}
	return list, nil
}

func addToSelector(selector labels.Selector, kvs map[string]string) (labels.Selector, error) {
	for k, v := range kvs {
		r, err := labels.NewRequirement(k, selection.Equals, []string{v})
		if err != nil {
			return selector, err
		}
		selector = selector.Add(*r)
	}
	return selector, nil
}

func GetStorageSet[T any, F any](ctx context.Context, m *CoreService, ss *StorageSet[T, F]) error {
	if err := staticCheckStorageSet(ss); err != nil {
		return err
	}
	cli, err := m.c.ClientOf(ss.Region)
	if err != nil {
		return err
	}
	storageset := &paiv1beta1.StorageSet{}
	ss.To(storageset, m.options.Namespace)
	if err := client.IgnoreNotFound(cli.Get(ctx, client.ObjectKeyFromObject(storageset), storageset)); err != nil {
		return err
	}
	ss.From(storageset)
	return nil
}

type StorageSetOptions struct {
	CreatePvc bool
}

func CreateStorageSet[T any, F any](ctx context.Context, m *CoreService, ss *StorageSet[T, F]) error {
	if err := staticCheckStorageSet(ss); err != nil {
		return err
	}
	return applyPaiStorageSet(ctx, m, ss)
}

func UpdateStorageSet[T any, F any](ctx context.Context, m *CoreService, ss *StorageSet[T, F]) error {
	if err := staticCheckStorageSet(ss); err != nil {
		return err
	}
	return applyPaiStorageSet(ctx, m, ss)
}

func DeleteStorageSet[T any, F any](ctx context.Context, m *CoreService, ss *StorageSet[T, F]) error {
	if err := staticCheckStorageSet(ss); err != nil {
		return err
	}
	return removePaiStorageSet(ctx, m, ss)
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

func applyPaiStorageSet[T any, F any](ctx context.Context, m *CoreService, ss *StorageSet[T, F]) error {
	cli, err := m.c.ClientOf(ss.Region)
	if err != nil {
		return err
	}
	storageset := &paiv1beta1.StorageSet{}
	ss.To(storageset, m.options.Namespace)
	if _, err := controllerutil.CreateOrUpdate(ctx, cli, storageset, func() error {
		ss.To(storageset, m.options.Namespace)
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
	storageset := &paiv1beta1.StorageSet{}
	ss.To(storageset, m.options.Namespace)
	return client.IgnoreNotFound(cli.Delete(ctx, storageset))
}

func GenerateStorageSetName(kind, tenant, name string) string {
	return fmt.Sprintf("%s-%s-%s", kind, tenant, name)
}

func SplitStorageSetName(kind, tenant, fullname string) string {
	return strings.TrimPrefix(fullname, fmt.Sprintf("%s-%s-", kind, tenant))
}
