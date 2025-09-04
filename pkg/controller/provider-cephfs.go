// Copyright 2025 The Kubegems Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package controller

import (
	"context"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
	"kubegems.io/pai/pkg/apis/pai"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

const (
	StorageCephFSNamespace        = "cephfs-system"
	StorageCephFSService          = "cephfs-s3-gateway-service"
	StorageCephFSStorageClassName = "cephfs-pai-sc"
	StorageCephFSS3AccessKey      = "cephfsadmin"
	StorageCephFSS3SecretKey      = "cephfsadmin"
)

var _ StorageProvider = &CephFSStorageProvider{}

type CephFSStorageProvider struct {
	StorageApplyer *CephFSStorageApplyer
	Cli            client.Client
	Namespcae      string
}

func NewCephFSStorageProvider(cli client.Client, namespace string, ingree *IngressNetworkBaseSetting) *CephFSStorageProvider {
	return &CephFSStorageProvider{
		Cli:       cli,
		Namespcae: namespace,
		StorageApplyer: &CephFSStorageApplyer{
			namespace:      namespace,
			client:         cli,
			ingressOptions: ingree,
		},
	}
}

// RemoveStorageSet implements StorageProvider.
func (c *CephFSStorageProvider) RemoveStorageSet(ctx context.Context, ss *paiv1beta1.StorageSet) error {
	// 由于ingress只有一个，和storageset无关，这里不需要任何操作
	return nil
}

// SyncS3Info implements StorageProvider.
func (c *CephFSStorageProvider) SyncS3Info(ctx context.Context, ss *paiv1beta1.StorageSet) error {
	tenantname, err := GetTenantNameFromStorageSet(ss)
	if err != nil {
		return err
	}
	tenant := &paiv1beta1.Tenant{ObjectMeta: metav1.ObjectMeta{Name: tenantname, Namespace: ss.Namespace}}
	if err := c.Cli.Get(ctx, client.ObjectKeyFromObject(tenant), tenant); err != nil {
		return err
	}

	publicS3Address := tryKeys(tenant.Status.State.Staus, StorageSetStatusKeyS3Endpoint)
	ss.Status.State.Status[StorageSetStatusKeyS3Endpoint] = publicS3Address

	internalS3Address := tryKeys(tenant.Status.State.Staus, StorageSetStatusKeyS3InnerEndpoint)
	adminAK := tryKeys(tenant.Status.State.Staus, StorageSetStatusKeyS3AccessKey)
	adminSK := tryKeys(tenant.Status.State.Staus, StorageSetStatusKeyS3SecretKey)
	bucketName := ss.Name
	cli, err := NewAdminClient(adminAK, adminSK, internalS3Address, nil)
	if err != nil {
		return err
	}
	readOnlyAk, readOnlySk, err := createOrUpdateS3User(ctx, cli, bucketName,
		ss.Status.State.Status[StorageSetStatusKeyReadOnlyAccessKey],
		ss.Status.State.Status[StorageSetStatusKeyReadOnlySecretKey], true)
	if err != nil {
		return err
	}
	readWriteAk, readWriteSk, err := createOrUpdateS3User(ctx, cli, bucketName,
		ss.Status.State.Status[StorageSetStatusKeyReadWriteAccessKey],
		ss.Status.State.Status[StorageSetStatusKeyReadWriteSecretKey], false)
	if err != nil {
		return err
	}
	ss.Status.State.Status[StorageSetStatusKeyReadOnlyAccessKey] = readOnlyAk
	ss.Status.State.Status[StorageSetStatusKeyReadOnlySecretKey] = readOnlySk
	ss.Status.State.Status[StorageSetStatusKeyReadWriteAccessKey] = readWriteAk
	ss.Status.State.Status[StorageSetStatusKeyReadWriteSecretKey] = readWriteSk
	if err = setS3BucketQuota(ctx, cli, bucketName,
		ss.Status.State.Status[StorageSetStatusKeyPersistentVolumeClaimSize]); err != nil {
		return err
	}
	return nil
}

// SyncStorageSet implements StorageProvider.
func (c *CephFSStorageProvider) SyncStorageSet(ctx context.Context, ss *paiv1beta1.StorageSet) error {
	tenantname, err := GetTenantNameFromStorageSet(ss)
	if err != nil {
		return err
	}
	tenant := &paiv1beta1.Tenant{ObjectMeta: metav1.ObjectMeta{Name: tenantname, Namespace: ss.Namespace}}
	if err := c.Cli.Get(ctx, client.ObjectKeyFromObject(tenant), tenant); err != nil {
		return err
	}

	isPublic := IsShared(ss)
	if isPublic {
		if !IsShared(tenant) {
			SetShared(tenant)
			if err := c.Cli.Update(ctx, tenant); err != nil {
				return err
			}
		}
	}
	pvc := &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Name: ss.Name, Namespace: ss.Namespace}}
	if _, err := controllerutil.CreateOrUpdate(ctx, c.Cli, pvc, func() error {
		// merge labels and annotations
		pai.MergeLabelsAnnotations(pvc, ss.Labels, ss.Annotations)
		// set owner reference
		if err := controllerutil.SetControllerReference(ss, pvc, c.Cli.Scheme()); err != nil {
			return err
		}
		pvc.Spec.StorageClassName = ptr.To(StorageCephFSStorageClassName)
		pvc.Spec.AccessModes = []corev1.PersistentVolumeAccessMode{corev1.ReadWriteMany}
		pvc.Spec.Resources.Requests = corev1.ResourceList{
			corev1.ResourceStorage: GetCapacityDef(ss.Spec.Config, DefaultStorageCapacity),
		}
		return nil
	}); err != nil {
		return err
	}
	if ss.Status.State.Status == nil {
		ss.Status.State.Status = map[string]string{}
	}
	ss.Status.State.Status[StorageSetStatusKeyPersistentVolumeClaim] = pvc.Name
	ss.Status.State.Status[StorageSetStatusKeyPersistentVolumeClaimSize] = pvc.Status.Capacity.Storage().String()
	ss.Status.State.Status[StorageSetStatusKeyS3Bucket] = pvc.Name
	return nil
}

// RemoveTenant implements StorageProvider.
func (c *CephFSStorageProvider) RemoveTenant(ctx context.Context, tenant *paiv1beta1.Tenant) error {
	// 由于所有租户共享同一个gateway,所以删除租户这里不做任何操作
	return nil
}

// SyncTenant implements StorageProvider.
func (c *CephFSStorageProvider) SyncTenant(ctx context.Context, tenant *paiv1beta1.Tenant) error {
	if tenant.Status.State.Staus == nil {
		tenant.Status.State.Staus = make(map[string]string)
	}
	tenant.Status.State.Staus[StorageSetStatusKeyS3AccessKey] = StorageCephFSS3AccessKey
	tenant.Status.State.Staus[StorageSetStatusKeyS3SecretKey] = StorageCephFSS3SecretKey
	to, err := c.StorageApplyer.applyTenantIngress(ctx, "in")
	if err != nil {
		return err
	}
	tenant.Status.State.Staus[StorageSetStatusKeyS3Endpoint] = to.S3Addr
	tenant.Status.State.Staus[StorageSetStatusKeyS3InnerEndpoint] = StorageCephfsSetInnerEndpoint()
	return nil
}

func StorageCephfsSetInnerEndpoint() string {
	return "http://" + StorageCephFSService + "." + StorageCephFSNamespace + ":9000"
}

type CephFSStorageApplyer struct {
	namespace      string
	client         client.Client
	ingressOptions *IngressNetworkBaseSetting
}

func (m *CephFSStorageApplyer) applyTenantIngress(ctx context.Context, ingressprefix string) (*TenantStorageOptions, error) {
	basesetting := m.ingressOptions
	destSvc := StorageCephFSService
	ingresshostname := IngressHost(ingressprefix, "cephfs", basesetting.BaseHost)
	ingress := &networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{Name: "cephfs", Namespace: m.namespace}}
	if _, err := controllerutil.CreateOrUpdate(ctx, m.client, ingress, func() error {
		// pai.MergeLabelsAnnotations(ingress, tenant.Labels, tenant.Annotations)
		pai.MergeLabelsAnnotations(ingress, nil, map[string]string{
			"nginx.ingress.kubernetes.io/proxy-body-size": "0",
		})
		if ingress.Spec.IngressClassName == nil && basesetting.IngressClassName != "" {
			ingress.Spec.IngressClassName = ptr.To(basesetting.IngressClassName)
		}
		if len(ingress.Spec.Rules) == 0 {
			ingress.Spec.Rules = []networkingv1.IngressRule{{}}
		}
		if existshost := ingress.Spec.Rules[0].Host; existshost != "" {
			ingresshostname = existshost
		}
		if basesetting.TLSSecretName != "" {
			ingress.Spec.TLS = []networkingv1.IngressTLS{{
				SecretName: basesetting.TLSSecretName,
				Hosts:      []string{ingresshostname},
			}}
		}
		ingress.Spec.Rules[0].Host = ingresshostname
		ingress.Spec.Rules[0].IngressRuleValue = networkingv1.IngressRuleValue{
			HTTP: &networkingv1.HTTPIngressRuleValue{
				Paths: []networkingv1.HTTPIngressPath{
					{
						// gateway auto recognize bucket by user.
						Path: "/", PathType: &pt,
						Backend: networkingv1.IngressBackend{Service: &networkingv1.IngressServiceBackend{
							Name: destSvc,
							Port: networkingv1.ServiceBackendPort{Number: 9000},
						}},
					},
				},
			},
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return &TenantStorageOptions{S3Addr: basesetting.URL(ingresshostname)}, nil
}
