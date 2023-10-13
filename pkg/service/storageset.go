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
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/selection"
	"k8s.io/apimachinery/pkg/types"
	"kubegems.io/library/rest/response"
	"kubegems.io/pai/pkg/apis/pai"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	"kubegems.io/pai/pkg/controller"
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
type StorageSet struct {
	Base        `json:",inline"`
	FullName    string           `json:"fullName"` // full name is pai storage set name
	Source      string           `json:"source"`   // source is the name of the storage set that original from
	Kind        StorageSetKind   `json:"kind"`
	Region      string           `json:"region" validate:"required"`
	Tenant      string           `json:"tenant" validate:"required"`
	Config      StorageSetConfig `json:"config"`
	Public      bool             `json:"public"` // public storage set can be accessed by all users
	Downloaders Downloders       `json:"downloaders"`
	Status      StorageSetStatus `json:"status"`
}

type Downloders []paiv1beta1.StorageDownloaderState

func (d Downloders) ToDownloadersSpec(kind StorageSetKind) []paiv1beta1.StorageDownloader {
	downloaders := make([]paiv1beta1.StorageDownloader, len(d))
	for i, downloader := range d {
		cfg := downloader.Config.DeepCopy()
		if downloader.Kind == paiv1beta1.StorageDownloaderKindHuggingFace {
			switch kind {
			case StorageSetKindDataset:
				cfg["type"] = "dataset"
			case StorageSetKindModelset:
				cfg["type"] = "model"
			case StorageSetKindWorkspace:
				cfg["type"] = "space" // huggingface workspace is called space
			}
		}
		downloaders[i] = paiv1beta1.StorageDownloader{
			Name:   downloader.Name,
			Kind:   downloader.Kind,
			Config: paiv1beta1.StorageDownloaderConfig(cfg),
		}
	}
	return downloaders
}

func (d *Downloders) From(paiss *paiv1beta1.StorageSet) {
	// from spec
	downloaders := make([]paiv1beta1.StorageDownloaderState, len(paiss.Spec.Downloaders))
	for i := range paiss.Spec.Downloaders {
		downloaders[i] = paiv1beta1.StorageDownloaderState{
			StorageDownloader: *paiss.Spec.Downloaders[i].DeepCopy(),
		}
	}
	// form status
	for i := range paiss.Status.DownloaderStates {
		for j := range downloaders {
			if paiss.Status.DownloaderStates[i].Name == downloaders[j].Name {
				downloaders[j].StartTimestamp = paiss.Status.DownloaderStates[i].StartTimestamp
				downloaders[j].CompletionTimestamp = paiss.Status.DownloaderStates[i].CompletionTimestamp
				downloaders[j].Message = paiss.Status.DownloaderStates[i].Message
			}
		}
	}
	*d = downloaders
}

func (s StorageSet) ObjectName() string {
	if s.Tenant == "" {
		return s.FullName
	}
	return GenerateStorageSetName(string(s.Kind), s.Tenant, s.Name)
}

func (s StorageSet) To(paiss *paiv1beta1.StorageSet, ns string) {
	s.Base.To(paiss)
	annotations := paiss.GetAnnotations()
	if annotations == nil {
		annotations = map[string]string{}
	}
	newname := s.ObjectName()
	if newname != paiss.Name {
		annotations[pai.AnnotationOriginalName] = s.Name
	}
	paiss.SetAnnotations(annotations)
	paiss.Name, paiss.Namespace = newname, ns
	if s.Kind == StorageSetKindCodeset {
		paiss.Spec.Kind = paiv1beta1.StorageProviderKindGit
	} else {
		paiss.Spec.Kind = paiv1beta1.StorageProviderKindPersistentVolumeClaim
	}
	if len(s.Downloaders) == 0 {
		s.Downloaders = []paiv1beta1.StorageDownloaderState{
			{
				StorageDownloader: paiv1beta1.StorageDownloader{
					Name: "default",
					Kind: paiv1beta1.StorageDownloaderKindDefault,
					Config: paiv1beta1.StorageDownloaderConfig{
						"image":  "busybox:latest",
						"script": "echo 'DO NOT DELETEME' > DONT_DELETE_ME.txt",
					},
				},
			},
		}
	}
	paiss.Spec.Config = paiv1beta1.StorageProviderConfig(s.Config)
	paiss.Spec.Downloaders = s.Downloaders.ToDownloadersSpec(s.Kind)
	addlabels := map[string]string{
		pai.LabelTenant:           s.Tenant,
		pai.LabelStorageSetKind:   string(s.Kind),
		pai.LabelStorageSetsource: s.Source,
	}
	if s.Public {
		addlabels[pai.LabelShared] = "true"
	} else {
		delete(paiss.Labels, pai.LabelShared)
	}
	pai.MergeLabelsAnnotations(paiss, addlabels, nil)
}

func (s *StorageSet) From(paiss *paiv1beta1.StorageSet) {
	// name from original name
	s.Base.From(paiss)
	if labels := paiss.Labels; labels != nil {
		s.Tenant = paiss.Labels[pai.LabelTenant]
		s.Kind = StorageSetKind(paiss.Labels[pai.LabelStorageSetKind])
		s.Public, _ = strconv.ParseBool(paiss.Labels[pai.LabelShared])
		// form name
		if s.Name == paiss.Name {
			s.Name = strings.TrimPrefix(paiss.Name, fmt.Sprintf("%s-%s-", s.Kind, s.Tenant))
		}
		s.Source = paiss.Labels[pai.LabelStorageSetsource]
	}
	s.Labels = paiss.Labels
	s.Annotations = paiss.Annotations
	s.Config = StorageSetConfig(paiss.Spec.Config)
	s.Downloaders.From(paiss)
	s.FullName = paiss.Name

	s.Status.Host = getMapString(paiss.Status.State.Status, controller.StorageSetStatusKeyS3Endpoint)
	s.Status.Username = getMapString(paiss.Status.State.Status, controller.StorageSetStatusKeyS3AccessKey)
	s.Status.Password = getMapString(paiss.Status.State.Status, controller.StorageSetStatusKeyS3SecretKey)
	s.Status.Bucket = getMapString(paiss.Status.State.Status, controller.StorageSetStatusKeyS3Bucket)
}

func getMapString(m map[string]string, k string) string {
	if m == nil {
		return ""
	}
	return m[k]
}

type StorageSetStatus struct {
	Host     string `json:"host"`
	Username string `json:"username"`
	Password string `json:"password"`
	Bucket   string `json:"bucket"`
}

type StorageSetConfig map[string]string

type ListOptions struct {
	Selector       labels.Selector
	Shared         bool
	ExcludeSources []string
	Source         string
}

func (m *CoreService) ListStorageSet(
	ctx context.Context, region string, tenant string, kind StorageSetKind, options ListOptions,
) ([]StorageSet, error) {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return nil, err
	}
	if kind == "" {
		return nil, fmt.Errorf("storageSet kind is required")
	}
	addedLabels := map[string]string{}
	if kind != "" {
		addedLabels[pai.LabelStorageSetKind] = string(kind)
	}
	if options.Shared {
		addedLabels[pai.LabelShared] = "true"
	}
	if tenant != "" {
		addedLabels[pai.LabelTenant] = tenant
	}
	if options.Source != "" {
		addedLabels[pai.LabelStorageSetsource] = options.Source
	}
	selector, err := addToSelector(options.Selector, addedLabels)
	if err != nil {
		return nil, err
	}
	if len(options.ExcludeSources) > 0 {
		ex, err := labels.NewRequirement(pai.LabelTenant, selection.NotIn, options.ExcludeSources)
		if err != nil {
			return nil, err
		}
		selector = selector.Add(*ex)
	}
	sslist := &paiv1beta1.StorageSetList{}
	if err := cli.List(ctx, sslist,
		client.InNamespace(m.options.Namespace),
		client.MatchingLabelsSelector{Selector: selector}); err != nil {
		return nil, err
	}
	list := []StorageSet{}
	for _, ss := range sslist.Items {
		s := StorageSet{Region: region, Tenant: tenant}
		s.From(&ss)
		list = append(list, s)
	}
	return list, nil
}

func addToSelector(selector labels.Selector, kvs map[string]string) (labels.Selector, error) {
	if selector == nil {
		selector = labels.NewSelector()
	}
	for k, v := range kvs {
		r, err := labels.NewRequirement(k, selection.Equals, []string{v})
		if err != nil {
			return selector, err
		}
		selector = selector.Add(*r)
	}
	return selector, nil
}

func (m *CoreService) GetStorageSet(ctx context.Context, ss *StorageSet) error {
	if err := staticCheckStorageSet(ss); err != nil {
		return err
	}
	cli, err := m.c.ClientOf(ss.Region)
	if err != nil {
		return err
	}
	storageset := &paiv1beta1.StorageSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:      ss.ObjectName(),
			Namespace: m.options.Namespace,
		},
	}
	if err := cli.Get(ctx, client.ObjectKeyFromObject(storageset), storageset); err != nil {
		return err
	}
	ss.From(storageset)
	return nil
}

type StorageSetOptions struct {
	CreatePvc bool
}

func (m *CoreService) ApplyStorageSet(ctx context.Context, ss *StorageSet) error {
	if err := staticCheckStorageSet(ss); err != nil {
		return err
	}
	if err := makeSureVirtualTenant(ctx, m, ss.Region, ss.Tenant); err != nil {
		return err
	}
	return applyPaiStorageSet(ctx, m, ss)
}

func (m *CoreService) RefreshStorageSetDownloaders(ctx context.Context, ss *StorageSet) error {
	cli, err := m.c.ClientOf(ss.Region)
	if err != nil {
		return err
	}
	storageset := &paiv1beta1.StorageSet{ObjectMeta: metav1.ObjectMeta{
		Name:      ss.ObjectName(),
		Namespace: m.options.Namespace,
	}}
	// clean downloaderStates
	patch := client.RawPatch(
		types.MergePatchType,
		[]byte(`{"status":{"downloaderStates":null}}`),
	)
	return cli.Status().Patch(ctx, storageset, patch)
}

func (m *CoreService) DeleteStorageSet(ctx context.Context, ss *StorageSet) error {
	if err := staticCheckStorageSet(ss); err != nil {
		return err
	}
	return removePaiStorageSet(ctx, m, ss)
}

func staticCheckStorageSet(ss *StorageSet) error {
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

func applyPaiStorageSet(ctx context.Context, m *CoreService, ss *StorageSet) error {
	cli, err := m.c.ClientOf(ss.Region)
	if err != nil {
		return err
	}
	storageset := &paiv1beta1.StorageSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:      ss.ObjectName(),
			Namespace: m.options.Namespace,
		},
	}
	if _, err := controllerutil.CreateOrUpdate(ctx, cli, storageset, func() error {
		ss.To(storageset, m.options.Namespace)
		return nil
	}); err != nil {
		return err
	}
	return nil
}

func removePaiStorageSet(ctx context.Context, m *CoreService, ss *StorageSet) error {
	cli, err := m.c.ClientOf(ss.Region)
	if err != nil {
		return err
	}
	storageset := &paiv1beta1.StorageSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:      ss.ObjectName(),
			Namespace: m.options.Namespace,
		},
	}
	return client.IgnoreNotFound(cli.Delete(ctx, storageset))
}

func GenerateStorageSetName(kind, tenant, name string) string {
	return EncodeToK8sName(fmt.Sprintf("%s-%s-%s", kind, tenant, name))
}

// make sure virtual tenant exists on region,we need tenant cr to set up storage gateway
func makeSureVirtualTenant(ctx context.Context, m *CoreService, region, tenant string) error {
	for _, vt := range []string{
		"huggingface",
		"modelx",
	} {
		if vt == tenant {
			return m.CheckSyncRegionVirtualTenant(ctx, region, tenant)
		}
	}
	return nil
}
