package controller

import (
	"context"
	"fmt"
	"strings"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/pointer"
	pluginv1beta1 "kubegems.io/kubegems/pkg/apis/plugins/v1beta1"
	"kubegems.io/pai/pkg/apis/pai"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

const (
	StorageSetStatusKeyPersistentVolumeClaim = "pvc"
	StorageSetStatusKeyS3Endpoint            = "s3.endpoint"
	StorageSetStatusKeyS3AccessKey           = "s3.accessKey"
	StorageSetStatusKeyS3SecretKey           = "s3.secretKey"
	StorageSetStatusKeyS3Bucket              = "s3.bucket"
)

var DefaultStorageCapacity = resource.MustParse("10Gi")

const (
	StorageJuiceFSNamespace = "juicefs-system"
)

var _ StorageProvider = &JuiceFSStorageProvider{}

type JuiceFSStorageProvider struct {
	*StorageApplyer
	Cli       client.Client
	Namespcae string
}

func NewJuiceFSStorageProvider(cli client.Client, namespace string) *JuiceFSStorageProvider {
	if namespace == "" {
		namespace = StorageJuiceFSNamespace
	}
	return &JuiceFSStorageProvider{
		Cli:            cli,
		Namespcae:      namespace,
		StorageApplyer: &StorageApplyer{namespace: namespace, client: cli},
	}
}

// SyncTenant syncs tenant to storage provider
func (p *JuiceFSStorageProvider) SyncTenant(ctx context.Context, tenant *paiv1beta1.Tenant) error {
	s3, err := p.applyPerTenantStorage(ctx, tenant)
	if err != nil {
		return err
	}
	if tenant.Status.State.Staus == nil {
		tenant.Status.State.Staus = make(map[string]string)
	}
	tenant.Status.State.Staus[StorageSetStatusKeyS3AccessKey] = s3.AccessKey
	tenant.Status.State.Staus[StorageSetStatusKeyS3SecretKey] = s3.SecretKey
	return nil
}

func (p *JuiceFSStorageProvider) RemoveTenant(ctx context.Context, tenant *paiv1beta1.Tenant) error {
	return p.removePerTenantStorage(ctx, tenant.Name)
}

func (p *JuiceFSStorageProvider) TenantStorageClassName(tenantname string) string {
	return JuiceFSTenantPluginPrefix + tenantname
}

func (p *JuiceFSStorageProvider) GetTenantNameFromStorageSet(storageSet *paiv1beta1.StorageSet) (string, error) {
	tenantname := ""
	if labels := storageSet.Labels; labels != nil {
		tenantname = storageSet.Labels[pai.LabelTenant]
	}
	if tenantname == "" {
		return "", fmt.Errorf("empty value in storage set %s/%s labels key[%s]",
			storageSet.Namespace, storageSet.Name, pai.LabelTenant)
	}
	return tenantname, nil
}

// nolint: funlen
func (p *JuiceFSStorageProvider) SyncStorageSet(ctx context.Context, ss *paiv1beta1.StorageSet) error {
	tenantname, err := p.GetTenantNameFromStorageSet(ss)
	if err != nil {
		return err
	}
	tenant := &paiv1beta1.Tenant{ObjectMeta: metav1.ObjectMeta{Name: tenantname, Namespace: ss.Namespace}}
	if err := p.Cli.Get(ctx, client.ObjectKeyFromObject(tenant), tenant); err != nil {
		return err
	}

	pvc := &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Name: ss.Name, Namespace: ss.Namespace}}
	if _, err := controllerutil.CreateOrUpdate(ctx, p.Cli, pvc, func() error {
		// set owner reference
		if err := controllerutil.SetControllerReference(ss, pvc, p.Cli.Scheme()); err != nil {
			return err
		}
		pvc.Spec.StorageClassName = pointer.String(p.TenantStorageClassName(tenantname))
		pvc.Spec.AccessModes = []corev1.PersistentVolumeAccessMode{corev1.ReadWriteMany}
		pvc.Spec.Resources.Requests = corev1.ResourceList{
			corev1.ResourceStorage: func() resource.Quantity {
				if ss.Spec.Capacity.IsZero() {
					return DefaultStorageCapacity
				}
				return ss.Spec.Capacity
			}(),
		}
		return nil
	}); err != nil {
		return err
	}
	if ss.Status.State.Status == nil {
		ss.Status.State.Status = map[string]string{}
	}
	ss.Status.State.Status[StorageSetStatusKeyPersistentVolumeClaim] = pvc.Name

	sskind := IngressKindDataSet
	if labels := ss.Labels; labels != nil {
		switch labels[pai.LabelStorageSetKind] {
		case "dataset":
			sskind = IngressKindDataSet
		case "modelset":
			sskind = IngressKindModelSet
		case "output":
			sskind = IngressKindOutput
		}
	}

	applyer := &StorageApplyer{namespace: p.Namespcae, client: p.Cli}
	meta, err := applyer.applyStorageSetIngress(ctx, sskind, tenantname, ss.Name)
	if err != nil {
		return err
	}
	ss.Status.State.Status[StorageSetStatusKeyS3Endpoint] = meta.S3Addr
	ss.Status.State.Status[StorageSetStatusKeyS3AccessKey] = getMapString(
		tenant.Status.State.Staus, StorageSetStatusKeyS3AccessKey)
	ss.Status.State.Status[StorageSetStatusKeyS3SecretKey] = getMapString(
		tenant.Status.State.Staus, StorageSetStatusKeyS3SecretKey)
	ss.Status.State.Status[StorageSetStatusKeyS3Bucket] = pvc.Name
	return nil
}

func (p *JuiceFSStorageProvider) RemoveStorageSet(ctx context.Context, ss *paiv1beta1.StorageSet) error {
	if pvcname := getMapString(ss.Status.State.Status, StorageSetStatusKeyPersistentVolumeClaim); pvcname != "" {
		pvc := &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Name: pvcname, Namespace: ss.Namespace}}
		if err := client.IgnoreNotFound(p.Cli.Delete(ctx, pvc)); err != nil {
			return err
		}
	}
	applyer := &StorageApplyer{namespace: p.Namespcae, client: p.Cli}
	return applyer.removeStorageSetIngress(ctx, ss.Name)
}

const (
	JuiceFSTenantPluginPrefix   = "juicefs-tenant-" // juicefs-tenant plugin name prefix
	RegionBaseStorageSecretName = "juicefs-base-secret"
)

type RegionBaseStorageOptions struct {
	S3      BaseS3Options      `json:"s3,omitempty"`
	Ingress BaseIngressOptions `json:"ingress,omitempty"`
}

type BaseS3Options struct {
	Addr      string `json:"addr,omitempty"`
	PathStyle bool   `json:"pathStyle,omitempty"` // default false
	AccessKey string `json:"accessKey,omitempty"`
	SecretKey string `json:"secretKey,omitempty"`
	Region    string `json:"region,omitempty"`
}

type BaseIngressOptions struct {
	GatewayHost      string `json:"gatewayHost,omitempty"`
	IngressClassName string `json:"ingressClassName,omitempty"`
}

type StorageApplyer struct {
	namespace string
	client    client.Client
}

type TenantStorageOptions struct {
	S3Addr string `json:"s3addr,omitempty"`
}

type S3Meta struct {
	AccessKey string `json:"accessKey,omitempty"`
	SecretKey string `json:"secretKey,omitempty"`
}

func (m *StorageApplyer) applyPerTenantStorage(ctx context.Context, tenant *paiv1beta1.Tenant) (*S3Meta, error) {
	return m.applyJuiceFS(ctx, tenant)
}

func (m *StorageApplyer) removePerTenantStorage(ctx context.Context, tenatname string) error {
	plugin := &pluginv1beta1.Plugin{
		ObjectMeta: metav1.ObjectMeta{
			Name:      TenantStorageClassName(tenatname),
			Namespace: m.namespace,
		},
	}
	if err := m.client.Delete(ctx, plugin); err != nil {
		if !apierrors.IsNotFound(err) {
			return err
		}
	}
	return nil
}

var pt = networkingv1.PathTypeImplementationSpecific

func (m *StorageApplyer) applyStorageSetIngress(ctx context.Context,
	sskind IngressKind, tenantname, ssname string,
) (*TenantStorageOptions, error) {
	basesetting, err := GetBaseIngressSetting(ctx, m.client)
	if err != nil {
		return nil, err
	}
	ingresshostname := IngressHost(sskind, ssname, basesetting.BaseHost)
	ingress := &networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{Name: ssname, Namespace: m.namespace}}
	if _, err = controllerutil.CreateOrUpdate(ctx, m.client, ingress, func() error {
		pai.MergeLabelsAnnotations(ingress, nil, map[string]string{
			"nginx.ingress.kubernetes.io/proxy-body-size": "0",
			"nginx.ingress.kubernetes.io/app-root":        fmt.Sprintf("/buckets/%s/browse", ssname),
			"nginx.ingress.kubernetes.io/use-regex":       "true",
		})
		consolePathRegexp := fmt.Sprintf(
			`/((.*(login|logout|session|png)|(static|styles).*)|(api/v1/)?buckets/%s(/.*)?)`, ssname)
		if ingress.Spec.IngressClassName == nil {
			ingress.Spec.IngressClassName = pointer.String(basesetting.IngressClassName)
		}
		if len(ingress.Spec.Rules) == 0 {
			ingress.Spec.Rules = []networkingv1.IngressRule{{}}
		}
		if existshost := ingress.Spec.Rules[0].Host; existshost != "" {
			ingresshostname = existshost
		}
		ingress.Spec.Rules[0].Host = ingresshostname
		ingress.Spec.Rules[0].IngressRuleValue = networkingv1.IngressRuleValue{
			HTTP: &networkingv1.HTTPIngressRuleValue{
				Paths: []networkingv1.HTTPIngressPath{
					{
						Path:     consolePathRegexp,
						PathType: &pt,
						Backend: networkingv1.IngressBackend{
							Service: &networkingv1.IngressServiceBackend{
								Name: TenantGateWayName(tenantname),
								Port: networkingv1.ServiceBackendPort{Name: "console"},
							},
						},
					},
					{
						Path:     "/" + ssname,
						PathType: &pt,
						Backend: networkingv1.IngressBackend{
							Service: &networkingv1.IngressServiceBackend{
								Name: TenantGateWayName(tenantname),
								Port: networkingv1.ServiceBackendPort{Name: "http"},
							},
						},
					},
				},
			},
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return &TenantStorageOptions{S3Addr: JoinHostPort(ingresshostname, basesetting.BasePort)}, nil
}

func (m *StorageApplyer) removeStorageSetIngress(ctx context.Context, ssname string) error {
	ingress := &networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{Name: ssname, Namespace: m.namespace}}
	return client.IgnoreNotFound(m.client.Delete(ctx, ingress))
}

// bucket name must be:
// 1. lowercase letters, numbers, dots(.) and hyphens(-)
// 2. length between 3 and 63
func TenantBucketName(tenant string) string {
	tenant = strings.Replace(tenant, "_", "-", -1)
	tenant = strings.TrimSpace(tenant)
	return strings.ToLower("pai-" + tenant)
}

func (m *StorageApplyer) applyJuiceFS(ctx context.Context, paitenant *paiv1beta1.Tenant) (*S3Meta, error) {
	tenantname := paitenant.Name
	ak, sk := randS3AccessKey(), randS3SecretKey()

	tenantplugin := &pluginv1beta1.Plugin{
		ObjectMeta: metav1.ObjectMeta{Name: TenantStorageClassName(tenantname), Namespace: m.namespace},
	}
	_, err := controllerutil.CreateOrPatch(ctx, m.client, tenantplugin, func() error {
		pai.MergeLabelsAnnotations(tenantplugin, map[string]string{pai.LabelTenant: tenantname}, nil)

		tenantplugin.Spec.Kind = pluginv1beta1.BundleKindHelm
		tenantplugin.Spec.Chart = "juicefs-tenant"
		tenantplugin.Spec.URL = "https://charts.kubegems.io/kubegems-pai"
		tenantplugin.Spec.Version = "1.0.0"
		if tenantplugin.Spec.Values.Object == nil {
			tenantplugin.Spec.Values.Object = map[string]any{}
		}
		setKeyIfEmpty(tenantplugin.Spec.Values.Object, TenantBucketName(tenantname), "s3", "bucket")
		ak = setKeyIfEmpty(tenantplugin.Spec.Values.Object, ak, "gateway", "username")
		sk = setKeyIfEmpty(tenantplugin.Spec.Values.Object, sk, "gateway", "password")
		tenantplugin.Spec.ValuesFrom = []pluginv1beta1.ValuesFrom{
			{
				Kind: pluginv1beta1.ValuesFromKindSecret,
				Name: RegionBaseStorageSecretName,
			},
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &S3Meta{AccessKey: ak, SecretKey: sk}, nil
}

const (
	BaseSettingIngressHost      = "ingress.host"
	BaseSettingIngressClassName = "ingress.className"
)

func GetBaseStorageSettings(ctx context.Context, cli client.Client) (map[string]string, error) {
	secret := &corev1.Secret{}
	if err := cli.Get(ctx, client.ObjectKey{
		Name:      RegionBaseStorageSecretName,
		Namespace: StorageJuiceFSNamespace,
	}, secret); err != nil {
		return nil, err
	}
	settings := map[string]string{}
	for k, v := range secret.Data {
		settings[k] = string(v)
	}
	return settings, nil
}

type IngressNetworkBaseSetting struct {
	IngressClassName string
	BaseHost         string
	BasePort         string
}

func GetBaseIngressSetting(ctx context.Context, cli client.Client) (*IngressNetworkBaseSetting, error) {
	basesetting, err := GetBaseStorageSettings(ctx, cli)
	if err != nil {
		return nil, err
	}
	host, port := SplitHostPort(basesetting[BaseSettingIngressHost])
	return &IngressNetworkBaseSetting{
		IngressClassName: basesetting[BaseSettingIngressClassName],
		BaseHost:         host,
		BasePort:         port,
	}, nil
}

func randS3SecretKey() string {
	return randString(16)
}

func randS3AccessKey() string {
	return randString(16)
}

func TenantStorageClassName(tenant string) string {
	return JuiceFSTenantPluginPrefix + tenant
}

func TenantGateWayName(tenant string) string {
	return JuiceFSTenantPluginPrefix + tenant + "-gateway"
}
