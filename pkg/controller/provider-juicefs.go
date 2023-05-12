package controller

import (
	"context"
	"fmt"
	"math/rand"
	"net/url"
	"strconv"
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
	"sigs.k8s.io/yaml"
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
	tenantstorageopts, err := p.applyPerTenantStorage(ctx, tenant.Name)
	if err != nil {
		return err
	}
	tenant.Status.S3 = tenantstorageopts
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

func (p *JuiceFSStorageProvider) SyncStorageSet(ctx context.Context, ss *paiv1beta1.StorageSet) error {
	tenantname, err := p.GetTenantNameFromStorageSet(ss)
	if err != nil {
		return err
	}
	tenant := &paiv1beta1.Tenant{ObjectMeta: metav1.ObjectMeta{Name: tenantname, Namespace: ss.Namespace}}
	if err := p.Cli.Get(ctx, client.ObjectKeyFromObject(tenant), tenant); err != nil {
		return err
	}
	pvc := &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{
			Name:      ss.Name,
			Namespace: ss.Namespace,
		},
		Spec: corev1.PersistentVolumeClaimSpec{
			AccessModes: []corev1.PersistentVolumeAccessMode{
				corev1.ReadWriteMany,
			},
			Resources: corev1.ResourceRequirements{
				Requests: corev1.ResourceList{
					corev1.ResourceStorage: func() resource.Quantity {
						if ss.Spec.Capacity.IsZero() {
							return DefaultStorageCapacity
						}
						return ss.Spec.Capacity
					}(),
				},
			},
			StorageClassName: pointer.String(p.TenantStorageClassName(tenantname)),
		},
	}
	exists := pvc.DeepCopy()
	if _, err := controllerutil.CreateOrUpdate(ctx, p.Cli, exists, func() error {
		exists.Spec.Resources.Requests = pvc.Spec.Resources.Requests // only update storage size
		return nil
	}); err != nil {
		return err
	}
	ss.Status.PersistentVolumeClaimName = pvc.Name

	applyer := &StorageApplyer{namespace: p.Namespcae, client: p.Cli}
	meta, err := applyer.applyStorageSetIngress(ctx, tenantname, ss.Name)
	if err != nil {
		return err
	}
	if tenant.Status.S3 == nil {
		return fmt.Errorf("tenant %s s3 not setup", tenantname)
	}
	ss.Status.S3 = &paiv1beta1.S3Endpoint{
		Endpoint:  meta.S3Addr,
		AccessKey: tenant.Status.S3.AccessKey,
		SecretKey: tenant.Status.S3.SecretKey,
	}
	return nil
}

func (p *JuiceFSStorageProvider) RemoveStorageSet(ctx context.Context, ss *paiv1beta1.StorageSet) error {
	tenantname, err := p.GetTenantNameFromStorageSet(ss)
	if err != nil {
		return err
	}
	if createdpvc := ss.Status.PersistentVolumeClaimName; createdpvc != "" {
		pvc := &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Name: createdpvc, Namespace: ss.Namespace}}
		if err := p.Cli.Delete(ctx, pvc); err != nil {
			if !apierrors.IsNotFound(err) {
				return err
			}
		}
	}
	applyer := &StorageApplyer{namespace: p.Namespcae, client: p.Cli}
	return applyer.removeStorageSetIngress(ctx, tenantname, ss.Name)
}

const (
	LabelIsStorageConfig = "pai.kubegems.io/is-storage-config"
)

const (
	JuiceFSTenantPluginPrefix   = "juicefs-tenant-" // juicefs-tenant plugin name prefix
	RegionBaseStorageSecretName = "juicefs-base-secret"
)

type RegionBaseStorageOptions struct {
	S3      BaseS3Options      `json:"s3,omitempty"`
	Juicefs BaseJuiceFSOptions `json:"juicefs,omitempty"`
}

type BaseS3Options struct {
	Addr      string `json:"addr,omitempty"`
	PathStyle bool   `json:"pathStyle,omitempty"` // default false
	AccessKey string `json:"accessKey,omitempty"`
	SecretKey string `json:"secretKey,omitempty"`
	Region    string `json:"region,omitempty"`
}

type BaseJuiceFSOptions struct {
	MetaURL          string `json:"metaurl,omitempty"`
	GatewayHost      string `json:"gatewayHost,omitempty"`
	IngressClassName string `json:"ingressClassName,omitempty"`
}

type StorageApplyer struct {
	namespace string
	client    client.Client
}

type TenantStorageOptions struct {
	S3Addr    string `json:"s3addr,omitempty"`
	AccessKey string `json:"accessKey,omitempty"`
	SecretKey string `json:"secretKey,omitempty"`
}

func (m *StorageApplyer) applyPerTenantStorage(ctx context.Context, tenant string) (*paiv1beta1.S3Endpoint, error) {
	jiucesettings, err := m.applyJuiceFSTenant(ctx, tenant)
	if err != nil {
		return nil, err
	}
	return &paiv1beta1.S3Endpoint{
		Endpoint:  jiucesettings.GatewayHost,
		AccessKey: jiucesettings.GatewayUsername,
		SecretKey: jiucesettings.GatewayPassword,
	}, nil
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

func (m *StorageApplyer) applyJuiceFSTenant(ctx context.Context, tenant string) (*JuicefsSettings, error) {
	existssetting, redisdb, err := m.checkExistsSettingOrNewDB(ctx, tenant)
	if err != nil {
		return nil, err
	}
	// already exists, just return
	if existssetting != nil {
		return existssetting, nil
	}
	// newly created
	basesetting, err := GetBaseStorageSettings(ctx, m.client)
	if err != nil {
		return nil, err
	}
	juicefsbase, s3opts := basesetting.Juicefs, basesetting.S3

	s3baseaddr, err := url.Parse(s3opts.Addr)
	if err != nil {
		return nil, fmt.Errorf("unable to parse s3 base addr: %s", err)
	}
	s3buket := TenantBucketName(tenant)
	juicesetting := JuicefsSettings{
		Name:      tenant,
		Namespace: m.namespace,
		// https://juicefs.com/docs/zh/community/redis_best_practices/#cluster-mode
		MetaURL:   fmt.Sprintf("%s/%d", juicefsbase.MetaURL, redisdb),
		Storage:   "s3",
		AccessKey: s3opts.AccessKey,
		SecretKey: s3opts.SecretKey,
		// juicefs format s3 bucket automatically
		Bucket: func() string {
			if s3opts.PathStyle {
				return s3baseaddr.JoinPath(s3buket).String()
			} else {
				s3baseaddr.Host = fmt.Sprintf("%s.%s", s3buket, s3baseaddr.Host)
				return s3baseaddr.String()
			}
		}(),
		GatewayHost:             fmt.Sprintf("%s.%s", tenant, juicefsbase.GatewayHost),
		GatewayIngressClassName: juicefsbase.IngressClassName,
		GatewayUsername:         randS3AccessKey(),
		GatewayPassword:         randS3SecretKey(),
	}
	if err := m.applyJuiceFS(ctx, juicesetting); err != nil {
		return nil, err
	}
	return &juicesetting, nil
}

func (m *StorageApplyer) applyStorageSetIngress(ctx context.Context,
	tenantname, ssname string,
) (*TenantStorageOptions, error) {
	basesetting, err := GetBaseStorageSettings(ctx, m.client)
	if err != nil {
		return nil, err
	}

	hostname := fmt.Sprintf("%s.%s", ssname, basesetting.Juicefs.GatewayHost)
	ingress := &networkingv1.Ingress{
		ObjectMeta: metav1.ObjectMeta{
			Name:      ssname,
			Namespace: m.namespace,
		},
		Spec: networkingv1.IngressSpec{
			IngressClassName: pointer.String(basesetting.Juicefs.IngressClassName),
			Rules: []networkingv1.IngressRule{
				{
					Host: hostname,
					IngressRuleValue: networkingv1.IngressRuleValue{
						HTTP: &networkingv1.HTTPIngressRuleValue{
							Paths: []networkingv1.HTTPIngressPath{
								{
									Path: "/",
									PathType: func() *networkingv1.PathType {
										pt := networkingv1.PathTypeImplementationSpecific
										return &pt
									}(),
									Backend: networkingv1.IngressBackend{
										Service: &networkingv1.IngressServiceBackend{
											Name: TenantGateWayName(tenantname),
											Port: networkingv1.ServiceBackendPort{
												Name: "http",
											},
										},
									},
								},
							},
						},
					},
				},
			},
		},
	}

	exist := ingress.DeepCopy()
	if _, err = controllerutil.CreateOrUpdate(ctx, m.client, exist, func() error {
		exist.Spec = ingress.Spec
		return nil
	}); err != nil {
		return nil, err
	}
	return &TenantStorageOptions{
		S3Addr:    hostname,
		AccessKey: basesetting.S3.AccessKey,
		SecretKey: basesetting.S3.SecretKey,
	}, nil
}

func (m *StorageApplyer) removeStorageSetIngress(ctx context.Context, tenantname, ssname string) error {
	ingress := &networkingv1.Ingress{
		ObjectMeta: metav1.ObjectMeta{
			Name:      ssname,
			Namespace: m.namespace,
		},
	}
	if err := m.client.Delete(ctx, ingress); err != nil {
		if !apierrors.IsNotFound(err) {
			return err
		}
	}
	return nil
}

// bucket name must be:
// 1. lowercase letters, numbers, dots(.) and hyphens(-)
// 2. length between 3 and 63
func TenantBucketName(tenant string) string {
	tenant = strings.Replace(tenant, "_", "-", -1)
	tenant = strings.TrimSpace(tenant)
	return strings.ToLower("pai-" + tenant)
}

func (m *StorageApplyer) applyJuiceFS(ctx context.Context, jucesetting JuicefsSettings) error {
	tenantplugin := jucesetting.ToPlugin()
	exists := tenantplugin.DeepCopy()
	_, err := controllerutil.CreateOrPatch(ctx, m.client, exists, func() error {
		exists.Spec = tenantplugin.Spec
		return nil
	})
	return err
}

func GetBaseStorageSettings(ctx context.Context, cli client.Client) (*RegionBaseStorageOptions, error) {
	secret := &corev1.Secret{}
	if err := cli.Get(ctx, client.ObjectKey{
		Name:      RegionBaseStorageSecretName,
		Namespace: StorageJuiceFSNamespace,
	}, secret); err != nil {
		return nil, err
	}
	settings := &RegionBaseStorageOptions{
		Juicefs: BaseJuiceFSOptions{},
		S3:      BaseS3Options{},
	}
	if err := yaml.Unmarshal(secret.Data["s3"], &settings.S3); err != nil {
		return nil, err
	}
	if err := yaml.Unmarshal(secret.Data["juicefs"], &settings.Juicefs); err != nil {
		return nil, err
	}
	return settings, nil
}

func randS3SecretKey() string {
	return randString(16)
}

func randS3AccessKey() string {
	return randString(16)
}

func randString(n int) string {
	letters := []rune("abcdefghijklmnopqrstuvwxyz0123456789")
	b := make([]rune, n)
	for i := range b {
		b[i] = letters[rand.Intn(len(letters))] //nolint:gosec
	}
	return string(b)
}

// https://juicefs.com/docs/zh/community/redis_best_practices#cluster-mode
// we use redis in cluster mode, the redis db is used as prefix(but still need to be unique int per tenant)
func (m *StorageApplyer) checkExistsSettingOrNewDB(ctx context.Context, name string) (*JuicefsSettings, int, error) {
	// current tenant count + 1
	plugins := &pluginv1beta1.PluginList{}
	err := m.client.List(ctx, plugins,
		client.InNamespace(m.namespace),
		client.MatchingLabels{LabelIsStorageConfig: "true"},
	)
	if err != nil {
		return nil, 0, err
	}
	maxredisdb := 0 // default 0 exists
	// find latest redis db from data.metaurl
	for _, plugin := range plugins.Items {
		if !strings.HasPrefix(plugin.Name, JuiceFSTenantPluginPrefix) {
			continue
		}
		setting := &JuicefsSettings{}
		setting.FromPlugin(plugin)
		if setting.Name == name && plugin.Labels[pai.LabelTenant] == name {
			return setting, -1, nil
		}
		metaurl := setting.MetaURL
		index := strings.LastIndex(string(metaurl), "/")
		if index == -1 {
			continue
		}
		currentdb, err := strconv.Atoi(string(metaurl)[index+1:])
		if err != nil {
			continue
		}
		if currentdb > maxredisdb {
			maxredisdb = currentdb
		}
	}
	return nil, maxredisdb + 1, nil
}

type JuicefsSettings struct {
	Name      string
	Namespace string // apply to namespace
	MetaURL   string
	Storage   string
	AccessKey string
	SecretKey string
	Bucket    string

	// gateway
	GatewayHost             string
	GatewayUsername         string
	GatewayPassword         string
	GatewayIngressClassName string
}

func (j *JuicefsSettings) FromPlugin(plugin pluginv1beta1.Plugin) {
	vals := plugin.Spec.Values.Object

	j.Name = strings.TrimPrefix(plugin.Name, JuiceFSTenantPluginPrefix)
	j.Namespace = plugin.Namespace

	j.MetaURL = getkey(vals, "backend", "metaurl")
	j.Storage = getkey(vals, "backend", "storage")
	j.Bucket = getkey(vals, "backend", "bucket")
	j.AccessKey = getkey(vals, "backend", "accessKey")
	j.SecretKey = getkey(vals, "backend", "secretKey")

	j.GatewayHost = getkey(vals, "gateway", "ingress", "host")
	j.GatewayUsername = getkey(vals, "gateway", "username")
	j.GatewayPassword = getkey(vals, "gateway", "password")
	j.GatewayIngressClassName = getkey(vals, "gateway", "ingress", "className")
}

func getkey(kvs any, keys ...string) string {
	ret := kvs
	for _, k := range keys {
		kvs, ok := ret.(map[string]any)
		if !ok {
			return ""
		}
		if v, ok := kvs[k]; ok {
			ret = v
		}
	}
	if ret == nil {
		return ""
	}
	str, _ := ret.(string)
	return str
}

func TenantStorageClassName(tenant string) string {
	return JuiceFSTenantPluginPrefix + tenant
}

func TenantGateWayName(tenant string) string {
	return JuiceFSTenantPluginPrefix + tenant + "-gateway"
}

func (j JuicefsSettings) ToPlugin() *pluginv1beta1.Plugin {
	return &pluginv1beta1.Plugin{
		ObjectMeta: metav1.ObjectMeta{
			Name:      TenantStorageClassName(j.Name),
			Namespace: j.Namespace,
			Labels: map[string]string{
				pai.LabelTenant:      j.Name,
				LabelIsStorageConfig: "true",
			},
		},
		Spec: pluginv1beta1.PluginSpec{
			Kind:    pluginv1beta1.BundleKindHelm,
			URL:     "https://charts.kubegems.io/kubegems-pai",
			Chart:   "juicefs-tenant",
			Version: "1.0.0",
			Values: pluginv1beta1.Values{
				Object: map[string]any{
					"backend": map[string]any{
						"metaurl":   j.MetaURL,
						"bucket":    j.Bucket,
						"accessKey": j.AccessKey,
						"secretKey": j.SecretKey,
					},
					"gateway": map[string]any{
						"ingress": map[string]any{
							"host":      j.GatewayHost,
							"className": j.GatewayIngressClassName,
						},
						"username": j.GatewayUsername,
						"password": j.GatewayPassword,
					},
				},
			},
		},
	}
}
