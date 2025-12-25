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

	"github.com/go-logr/logr"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/selection"
	"kubegems.io/library/rest/response"
	"kubegems.io/pai/pkg/apis/pai"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	"kubegems.io/pai/pkg/controller"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

type StorageSetKind string

const (
	StorageSetKindDataset   StorageSetKind = pai.LabelStorageSetKindDataSet
	StorageSetKindModelset  StorageSetKind = pai.LabelStorageSetKindModelSet
	StorageSetKindWorkspace StorageSetKind = pai.LabelStorageSetKindWorkspace
	StorageSetKindCodeset   StorageSetKind = pai.LabelStorageSetKindCodeSet
	StorageSetKindConda     StorageSetKind = pai.LabelStorageSetKindConda
	StorageSetKindOutput    StorageSetKind = "output"
)

// StorageSet 为所有的存储类型对象提供统一的文件浏览器和数据初始化功能
// Dataset, Modelset, Codeset, Workspace 等都继承自StorageSet
// StorageSet 本身不会被创建，只是作为其他对象的"基类"存在
// 可以通过StorageSet的方法为其他对象启动文件浏览器和数据初始化job
type StorageSet struct {
	Base            `json:",inline"`
	FullName        string           `json:"fullName"` // full name is pai storage set name
	Source          string           `json:"source"`   // source is the name of the storage set that original from
	Kind            StorageSetKind   `json:"kind"`
	Region          string           `json:"region" validate:"required"`
	Tenant          string           `json:"tenant" validate:"required"`
	Config          StorageSetConfig `json:"config"`
	Public          bool             `json:"public"` // public storage set can be accessed by all users
	Downloaders     Downloaders      `json:"downloaders"`
	Status          StorageSetStatus `json:"status"`
	StorageProvider string           `json:"storageProvider"` // storageset的provider,目前可以为"","juicefs","cephfs"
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
	paiss.Spec.Config = paiv1beta1.StorageProviderConfig(s.Config)
	paiss.Spec.Downloaders = s.Downloaders.ToDownloadersSpec(s.Kind)
	addlabels := map[string]string{
		pai.LabelTenant:             s.Tenant,
		pai.LabelStorageSetKind:     string(s.Kind),
		pai.LabelStorageSetsource:   s.Source,
		pai.LabelStorageSetProvider: s.StorageProvider,
	}
	if s.Public {
		addlabels[pai.LabelShared] = "true"
	} else {
		delete(paiss.Labels, pai.LabelShared)
	}
	pai.MergeLabelsAnnotations(paiss, addlabels, nil)
}

func (s *StorageSet) FromWithOptions(paiss *paiv1beta1.StorageSet, withCridential bool) {
	s.From(paiss)
	if withCridential {
		s.Status.ReadOnlyUserName = getMapString(paiss.Status.State.Status, controller.StorageSetStatusKeyReadOnlyAccessKey)
		s.Status.ReadOnlyPassword = getMapString(paiss.Status.State.Status, controller.StorageSetStatusKeyReadOnlySecretKey)
		s.Status.ReadWriteUserName = getMapString(paiss.Status.State.Status, controller.StorageSetStatusKeyReadWriteAccessKey)
		s.Status.ReadWritePassword = getMapString(paiss.Status.State.Status, controller.StorageSetStatusKeyReadWriteSecretKey)
	}
}

func (s *StorageSet) From(paiss *paiv1beta1.StorageSet) {
	// name from original name
	s.Base.From(paiss)
	if labels := paiss.Labels; labels != nil {
		s.Tenant = paiss.Labels[pai.LabelTenant]
		s.Kind = StorageSetKind(paiss.Labels[pai.LabelStorageSetKind])
		s.Public, _ = strconv.ParseBool(paiss.Labels[pai.LabelShared])
		s.StorageProvider = paiss.Labels[pai.LabelStorageSetProvider]
		// form name
		if s.Name == paiss.Name {
			s.Name = strings.TrimPrefix(paiss.Name, fmt.Sprintf("%s-%s-", s.Kind, s.Tenant))
		}
		s.Source = paiss.Labels[pai.LabelStorageSetsource]
	}
	s.Labels = paiss.Labels
	s.Annotations = paiss.Annotations
	s.Config = StorageSetConfig(paiss.Spec.Config)
	s.Downloaders = parseStorageSetDownloaders(paiss, s)

	s.FullName = paiss.Name
	s.Status.Bucket = getMapString(paiss.Status.State.Status, controller.StorageSetStatusKeyS3Bucket)
	s.Status.Host = getMapString(paiss.Status.State.Status, controller.StorageSetStatusKeyS3Endpoint)
}

func getMapString(m map[string]string, k string) string {
	if m == nil {
		return ""
	}
	return m[k]
}

type StorageSetStatus struct {
	Host              string             `json:"host"`
	ReadOnlyUserName  string             `json:"readOnlyUserName"`
	ReadOnlyPassword  string             `json:"readOnlyPassword"`
	ReadWriteUserName string             `json:"readWriteUserName"`
	ReadWritePassword string             `json:"readWritePassword"`
	Bucket            string             `json:"bucket"`
	Size              uint64             `json:"size"`
	ObjectsCount      uint64             `json:"objectsCount"`
	Clients           []StorageSetClient `json:"clients"`
}

type StorageSetClient struct {
	Client       string `json:"client"`       // 关联的客户端
	ReferenceJob string `json:"referenceJob"` // 关联的job
	Type         string `json:"type"`         // 类型
	RunningTime  string `json:"runningTime"`  // 运行时间
	Namespace    string `json:"namespace"`
}

type StorageSetConfig map[string]string

type ListOptions struct {
	Selector       labels.Selector
	Tenant         string
	Shared         bool
	ExcludeSources []string
	Source         string

	// contains s3 credential in the storage set list
	WithS3Credential bool
	// contains statistics in the storage set list
	WithStatistics bool
}

// nolint: funlen
func (m *CoreService) ListStorageSet(
	ctx context.Context, region string, kind StorageSetKind, options ListOptions,
) ([]StorageSet, error) {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return nil, err
	}
	transport, err := m.c.Transport(region)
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
	if options.Tenant != "" {
		addedLabels[pai.LabelTenant] = options.Tenant
	}
	if options.Source != "" {
		addedLabels[pai.LabelStorageSetsource] = options.Source
	}
	selector, err := addToSelector(options.Selector, addedLabels)
	if err != nil {
		return nil, err
	}
	if len(options.ExcludeSources) > 0 {
		ex, err := labels.NewRequirement(pai.LabelStorageSetsource, selection.NotIn, options.ExcludeSources)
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
	var statistics map[string]UsageInfo
	if options.WithStatistics {
		tenantStatistics, err := getCacheUsageFactory(ctx, cli, transport, region, options.Tenant, "", m.options.Namespace)
		if err != nil {
			// ignore statistics error
			logr.FromContextOrDiscard(ctx).Error(err, "tenant statistics")
		} else {
			statistics = tenantStatistics
		}
	}
	list := []StorageSet{}
	for i := range sslist.Items {
		ss := &sslist.Items[i]
		s := StorageSet{Region: region, Tenant: options.Tenant}
		s.FromWithOptions(ss, options.WithS3Credential)
		if statistics != nil {
			s.Status.Size = statistics[ss.Name].Size
			s.Status.ObjectsCount = statistics[ss.Name].ObjectsCount
		}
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

type GetStorageSetOptions struct {
	WithS3Credential bool
}

func (m *CoreService) ExistsStorageSet(ctx context.Context, ss *StorageSet) (bool, error) {
	cli, err := m.c.ClientOf(ss.Region)
	if err != nil {
		return false, err
	}
	storageset := &paiv1beta1.StorageSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:      ss.ObjectName(),
			Namespace: m.options.Namespace,
		},
	}
	if err := cli.Get(ctx, client.ObjectKeyFromObject(storageset), storageset); err != nil {
		if errors.IsNotFound(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (m *CoreService) GetStorageSet(ctx context.Context, ss *StorageSet, options GetStorageSetOptions) error {
	if err := staticCheckStorageSet(ss); err != nil {
		return err
	}
	cli, err := m.c.ClientOf(ss.Region)
	if err != nil {
		return err
	}
	storageSetName := ss.ObjectName()
	namespace := m.options.Namespace
	storageset := &paiv1beta1.StorageSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:      storageSetName,
			Namespace: namespace,
		},
	}
	if err := cli.Get(ctx, client.ObjectKeyFromObject(storageset), storageset); err != nil {
		return err
	}
	ss.FromWithOptions(storageset, options.WithS3Credential)
	// remove rw aksk when current user is not the creator
	if currentUser := UsernameFromContext(ctx); currentUser != ss.Creator {
		ss.Status.ReadWriteUserName, ss.Status.ReadWritePassword = "", ""
	}
	// 排除codeset
	if ss.Labels[pai.LabelStorageSetKind] == pai.LabelStorageSetKindCodeSet {
		return nil
	}

	ssc, err := getStoragesetClientInfo(ctx, cli, storageSetName, namespace)
	if err != nil {
		return err
	}
	ss.Status.Clients = ssc
	return nil
}

/*
请求延时
sum(rate(juicefs_fuse_ops_durations_histogram_seconds_sum{pod=~"juicefs-iv-ydnmswhzwgvr6okikqfl-pvc-37cea86b-18d3-4457-8db8-0a9f1e863c93-hakfwa", namespace="juicefs-system"}[1m])) by (pod)* 1000000 / sum(rate(juicefs_fuse_ops_durations_histogram_seconds_count{pod=~"juicefs-iv-ydnmswhzwgvr6okikqfl-pvc-37cea86b-18d3-4457-8db8-0a9f1e863c93-hakfwa", namespace="juicefs-system"}[1m])) by (pod)

写吞吐量
sum(rate(juicefs_fuse_written_size_bytes_sum{pod=~"juicefs-iv-ydnmswhzwgvr6okikqfl-pvc-37cea86b-18d3-4457-8db8-0a9f1e863c93-hakfwa", namespace="juicefs-system"}[1m]) < 5000000000) by (pod)
读吞吐量
sum(rate(juicefs_fuse_read_size_bytes_sum{pod=~"juicefs-iv-ydnmswhzwgvr6okikqfl-pvc-37cea86b-18d3-4457-8db8-0a9f1e863c93-hakfwa", namespace="juicefs-system"}[1m]) < 5000000000) by (pod)
读缓存延时
sum(rate(juicefs_blockcache_read_hist_seconds_sum{pod=~"juicefs-iv-ydnmswhzwgvr6okikqfl-pvc-37cea86b-18d3-4457-8db8-0a9f1e863c93-hakfwa", namespace="juicefs-system"}[1m])) by (pod)* 1000000 / sum(rate(juicefs_blockcache_read_hist_seconds_count{pod=~"juicefs-iv-ydnmswhzwgvr6okikqfl-pvc-37cea86b-18d3-4457-8db8-0a9f1e863c93-hakfwa", namespace="juicefs-system"}[1m])) by (pod)
写缓存延时
sum(rate(juicefs_blockcache_write_hist_seconds_sum{pod=~"juicefs-iv-ydnmswhzwgvr6okikqfl-pvc-37cea86b-18d3-4457-8db8-0a9f1e863c93-hakfwa", namespace="juicefs-system"}[1m])) by (pod)* 1000000 / sum(rate(juicefs_blockcache_write_hist_seconds_count{pod=~"juicefs-iv-ydnmswhzwgvr6okikqfl-pvc-37cea86b-18d3-4457-8db8-0a9f1e863c93-hakfwa", namespace="juicefs-system"}[1m])) by (pod)
*/

func getStoragesetClientInfo(ctx context.Context, cli client.Client, storasetName, ns string) ([]StorageSetClient, error) {
	// 通过storageset找到pv
	pvc := &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{
			Name:      storasetName,
			Namespace: ns,
		},
	}
	if err := cli.Get(ctx, client.ObjectKeyFromObject(pvc), pvc); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	pvName := pvc.Spec.VolumeName
	// 2.通过pv找到mountpod
	labelSelector := labels.NewSelector()
	r, _ := labels.NewRequirement("app.kubernetes.io/name", selection.Equals, []string{"juicefs-mount"})
	labelSelector = labelSelector.Add(*r)
	r1, _ := labels.NewRequirement("volume-id", selection.Equals, []string{pvName})
	labelSelector = labelSelector.Add(*r1)
	mountpodList := &corev1.PodList{}
	if err := cli.List(ctx, mountpodList, client.InNamespace("juicefs-system"), client.MatchingLabelsSelector{Selector: labelSelector}); err != nil {
		return nil, err
	}
	var empty corev1.Pod
	sameNodeFn := func(list []corev1.Pod, s string) (corev1.Pod, error) {
		for _, ele := range list {
			if ele.Status.HostIP == s {
				return ele, nil
			}
		}
		return empty, fmt.Errorf("not found")
	}
	ssc := make([]StorageSetClient, 0)
	podList := &corev1.PodList{}
	if err := cli.List(ctx, podList, client.InNamespace(ns)); err != nil {
		return nil, err
	}
	for _, pod := range podList.Items {
		for _, volume := range pod.Spec.Volumes {
			if volume.VolumeSource.PersistentVolumeClaim != nil &&
				volume.VolumeSource.PersistentVolumeClaim.ClaimName == storasetName &&
				len(pod.ObjectMeta.OwnerReferences) > 0 && pod.ObjectMeta.OwnerReferences[0].Kind == "Job" {
				matchPod, err := sameNodeFn(mountpodList.Items, pod.Status.HostIP)
				if err != nil {
					break
				}
				ssc = append(ssc, StorageSetClient{
					ReferenceJob: pod.Labels[pai.LabelJobName],
					Type:         pod.Labels[pai.LabelJobKind],
					RunningTime:  matchPod.Status.StartTime.String(),
					Client:       matchPod.Name,
					Namespace:    matchPod.Namespace,
				})
				break
			}
		}
	}
	return ssc, nil
}

type StorageSetOptions struct {
	CreatePvc bool
}

func (m *CoreService) ApplyStorageSet(ctx context.Context, ss *StorageSet, action string) error {
	if err := staticCheckStorageSet(ss); err != nil {
		return err
	}
	return applyPaiStorageSet(ctx, m, ss, action)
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

func applyPaiStorageSet(ctx context.Context, m *CoreService, ss *StorageSet, action string) error {
	cli, err := m.c.ClientOf(ss.Region)
	if err != nil {
		return err
	}

	if len(ss.Downloaders) == 0 && ss.Kind != StorageSetKindCodeset {
		switch ss.Kind {
		case StorageSetKindDataset:
			if err := applyInitDataset(ss, action); err != nil {
				return err
			}
		default:
			ss.Downloaders = []Downloader{
				{
					StorageDownloaderState: paiv1beta1.StorageDownloaderState{
						StorageDownloader: paiv1beta1.StorageDownloader{
							Name: "default",
							Kind: paiv1beta1.StorageDownloaderKindDefault,
							Config: paiv1beta1.StorageDownloaderConfig{
								"script": "echo 'DO NOT DELETEME' > DONT_DELETE_ME.txt",
							},
						},
					},
				},
			}
		}
	}
	storageset := &paiv1beta1.StorageSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:      ss.ObjectName(),
			Namespace: m.options.Namespace,
		},
	}

	switch action {
	case http.MethodPost:
		// 新建
		if err := cli.Get(ctx, client.ObjectKeyFromObject(storageset), storageset); err == nil {
			// 存在
			return fmt.Errorf("%s %s already exists", storageset.Kind, storageset.Name)
		}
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

func applyInitDataset(ss *StorageSet, action string) error {
	if action != http.MethodPost {
		return nil
	}
	datasetconfigjson := ""
	if ss.Annotations != nil {
		datasetconfigjson = ss.Annotations[pai.AnnotationDatasetInfo]
	}
	if datasetconfigjson == "" {
		typecolumnsmap := map[pai.DatasetType]any{
			pai.DatasetTypeText: map[string]any{
				"prompt": "text",
			},
			pai.DatasetTypePrompt: map[string]any{
				"prompt": "instruction",
			},
			pai.DatasetTypePromptMultiResponse: map[string]any{
				"prompt":   "instruction",
				"system":   "system",
				"messages": "conversations",
			},
			pai.DatasetTypePromptResponse: map[string]any{
				"prompt":   "instruction",
				"response": "output",
			},
		}
		if ss.Labels == nil {
			ss.Labels = map[string]string{}
		}
		columndata := typecolumnsmap[pai.DatasetType(ss.Labels[pai.LabelDatasetType])]
		if columndata == nil {
			columndata = map[string]any{}
		}
		datasetconfigjson = jsonstr(map[string]any{
			"default": map[string]any{
				"file_name": "data",
				"columns":   columndata,
			},
		})
	}

	const initDatasetScript = `
#!/bin/bash
set -e

echo '%s' > dataset_info.json
mkdir -p data
`
	script := fmt.Sprintf(initDatasetScript, datasetconfigjson)
	ss.Downloaders = []Downloader{
		{
			StorageDownloaderState: paiv1beta1.StorageDownloaderState{
				StorageDownloader: paiv1beta1.StorageDownloader{
					Name: "default",
					Kind: paiv1beta1.StorageDownloaderKindDefault,
					Config: paiv1beta1.StorageDownloaderConfig{
						"script": script,
					},
				},
			},
		},
	}
	return nil
}
