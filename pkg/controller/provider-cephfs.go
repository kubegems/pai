package controller

import (
	"context"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	v1 "k8s.io/api/storage/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/pointer"
	pluginv1beta1 "kubegems.io/kubegems/pkg/apis/plugins/v1beta1"
	"kubegems.io/pai/pkg/apis/pai"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

const (
	StorageCephFSNamespace        = "cephfs-system"
	StorageCephFSStorageClassName = "cephfs-pai-sc"
	StorageCephFSS3AccessKey      = "minioadmin"
	StorageCephFSS3SecretKey      = "minioadmin"
	StorageCephFSPluginName       = "cephfs-pai"
)

var _ StorageProvider = &CephFSStorageProvider{}

type CephFSStorageProvider struct {
	StorageApplyer *CephFSStorageApplyer
	Cli            client.Client
	Namespcae      string
}

func NewCephFSStorageProvider(cli client.Client, namespace string, ingree *IngressOptions) *CephFSStorageProvider {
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
	//由于ingress只有一个，和storageset无关，这里不需要任何操作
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
	cli, err := NewAdminClient(adminAK, adminSK, internalS3Address, GlobalTransport)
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
		pvc.Spec.StorageClassName = pointer.String(StorageCephFSStorageClassName)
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
	//由于所有租户共享同一个gateway,所以删除租户这里不做任何操作
	return nil
}

// SyncTenant implements StorageProvider.
func (c *CephFSStorageProvider) SyncTenant(ctx context.Context, tenant *paiv1beta1.Tenant) error {
	s3, err := c.StorageApplyer.applyPerTenantStorage(ctx)
	if err != nil {
		return err
	}
	if tenant.Status.State.Staus == nil {
		tenant.Status.State.Staus = make(map[string]string)
	}
	tenant.Status.State.Staus[StorageSetStatusKeyS3AccessKey] = s3.AccessKey
	tenant.Status.State.Staus[StorageSetStatusKeyS3SecretKey] = s3.SecretKey
	to, err := c.StorageApplyer.applyTenantIngress(ctx, "in")
	if err != nil {
		return err
	}
	tenant.Status.State.Staus[StorageSetStatusKeyS3Endpoint] = to.S3Addr
	internalEndpoint := "http://" + StorageCephFSPluginName + "-service" + "." + StorageCephFSNamespace + ":9000"
	tenant.Status.State.Staus[StorageSetStatusKeyS3InnerEndpoint] = internalEndpoint
	return nil
}

type CephFSStorageApplyer struct {
	namespace      string
	client         client.Client
	ingressOptions *IngressOptions
}

func (m *CephFSStorageApplyer) applyPerTenantStorage(ctx context.Context) (*S3Meta, error) {
	return m.applyCephFS(ctx)
}

func (m *CephFSStorageApplyer) applyCephFS(ctx context.Context) (*S3Meta, error) {
	//1.创建pai cephfs storage class
	sc := &v1.StorageClass{ObjectMeta: metav1.ObjectMeta{Name: StorageCephFSStorageClassName}}
	err := m.client.Get(ctx, client.ObjectKeyFromObject(sc), sc)
	if err != nil && !apierrors.IsNotFound(err) {
		return nil, err
	}
	//2.启动cephfs gateway
	var (
		ak, sk string
	)
	tenantplugin := &pluginv1beta1.Plugin{
		ObjectMeta: metav1.ObjectMeta{Name: StorageCephFSPluginName, Namespace: m.namespace},
	}
	_, err = controllerutil.CreateOrUpdate(ctx, m.client, tenantplugin, func() error {
		tenantplugin.Spec.Kind = pluginv1beta1.BundleKindHelm
		tenantplugin.Spec.Chart = StorageCephFSPluginName
		tenantplugin.Spec.URL = "https://charts.kubegems.io/kubegems"
		tenantplugin.Spec.Version = "1.0.0"
		tenantplugin.Spec.Values.Raw = nil // clear raw values to use object values
		if tenantplugin.Spec.Values.Object == nil {
			tenantplugin.Spec.Values.Object = map[string]any{}
		}
		ak = setPathIfEmpty(tenantplugin.Spec.Values.Object, StorageCephFSS3AccessKey, "gateway", "accessKey")
		sk = setPathIfEmpty(tenantplugin.Spec.Values.Object, StorageCephFSS3SecretKey, "gateway", "secretKey")
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &S3Meta{AccessKey: ak, SecretKey: sk}, nil
}

func (m *CephFSStorageApplyer) applyTenantIngress(ctx context.Context, ingressprefix string) (*TenantStorageOptions, error) {
	basesetting := GetBaseIngressSetting(m.ingressOptions)
	destSvc := "cephfs-pai-service"
	ingresshostname := IngressHost(ingressprefix, "cephfs", basesetting.BaseHost)
	ingress := &networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{Name: "cephfs", Namespace: m.namespace}}
	if _, err := controllerutil.CreateOrUpdate(ctx, m.client, ingress, func() error {
		//pai.MergeLabelsAnnotations(ingress, tenant.Labels, tenant.Annotations)
		pai.MergeLabelsAnnotations(ingress, nil, map[string]string{
			"nginx.ingress.kubernetes.io/proxy-body-size": "0",
		})
		if ingress.Spec.IngressClassName == nil && basesetting.IngressClassName != "" {
			ingress.Spec.IngressClassName = pointer.String(basesetting.IngressClassName)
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
