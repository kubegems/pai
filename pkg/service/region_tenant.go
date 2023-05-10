package service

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
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/pointer"
	pluginv1beta1 "kubegems.io/kubegems/pkg/apis/plugins/v1beta1"
	"kubegems.io/pai/pkg/storage"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/yaml"
)

const (
	LabelKubernetesManagedBy = "app.kubernetes.io/managed-by"
	LabelTenant              = "pai.kubegems.io/tenant"
	LabelIsStorageConfig     = "pai.kubegems.io/is-storage-config"
)

const (
	JuiceFSTenantPluginPrefix   = "juicefs-tenant-" // juicefs-tenant plugin name prefix
	RegionBaseStorageSecretName = "juicefs-base-secret"
)

type RegionTenant struct {
	Base   `json:",inline"`
	Region string             `json:"region"`
	Tenant string             `json:"tenant"`
	Config RegionTenantConfig `json:"config"` // json string
}

type RegionTenantConfig = TenantStorageOptions

func (m *CoreService) ListRegionTenants(ctx context.Context, region string) ([]RegionTenant, error) {
	list := []RegionTenant{}
	if err := m.s.On(CondEqual("region", region)).List(ctx, &list); err != nil {
		return nil, err
	}
	return list, nil
}

func (m *CoreService) ListTenantRegions(ctx context.Context, tenant string) ([]RegionTenant, error) {
	list := []RegionTenant{}
	if err := m.s.On(CondEqual("tenant", tenant)).List(ctx, &list); err != nil {
		return nil, err
	}
	return list, nil
}

func (m *CoreService) IsRegionEnabledForTenant(ctx context.Context, region, tenant string) (bool, error) {
	if _, err := m.GetRegionTenant(ctx, region, tenant); err != nil {
		if storage.IsNotFound(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (m *CoreService) GetRegionTenant(ctx context.Context, region, tenant string) (*RegionTenant, error) {
	rt := &RegionTenant{Base: Base{Name: region + "-" + tenant}}
	if err := m.onRT(region, tenant).Get(ctx, rt.Name, rt); err != nil {
		return nil, err
	}
	return rt, nil
}

// check region and tenant exists
func (m *CoreService) CheckRegionTenant(ctx context.Context, region, tenant string) error {
	if region == "" {
		return fmt.Errorf("region cannot be empty")
	}
	if tenant == "" {
		return fmt.Errorf("tenant cannot be empty")
	}
	if _, err := m.GetTenant(ctx, tenant); err != nil {
		return err
	}
	if _, err := m.GetRegion(ctx, region); err != nil {
		return err
	}
	return nil
}

func (m *CoreService) EnableRegionForTenant(ctx context.Context, region, tenant string) error {
	rt := &RegionTenant{
		Base: Base{
			Name: region + "-" + tenant,
		},
		Region: region,
		Tenant: tenant,
	}
	// check region and tenant exists
	if err := m.CheckRegionTenant(ctx, region, tenant); err != nil {
		return err
	}
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return err
	}
	applyer := &StorageApplyer{
		namespace: m.options.StoragNamespace,
		client:    cli,
	}
	tenantstorageopts, err := applyer.applyPerTenantStorage(ctx, tenant)
	if err != nil {
		return err
	}
	rt.Config = *tenantstorageopts // update config and save
	return applyStorage(ctx, m.s, rt.Name, rt)
}

func (m *CoreService) DisableRegionForTenant(ctx context.Context, region, tenant string) error {
	rt := &RegionTenant{Base: Base{Name: region + "-" + tenant}}
	return m.onRT(region, tenant).Delete(ctx, rt.Name, rt)
}

func (m *CoreService) onRT(region, tenant string) storage.Storage {
	return m.s.On(
		CondEqual("region", region),
		CondEqual("tenant", tenant),
	)
}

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

func (m *StorageApplyer) applyPerTenantStorage(ctx context.Context, tenant string) (*TenantStorageOptions, error) {
	jiucesettings, err := m.applyJuiceFSTenant(ctx, tenant)
	if err != nil {
		return nil, err
	}
	return &TenantStorageOptions{
		S3Addr:    jiucesettings.GatewayHost,
		AccessKey: jiucesettings.GatewayUsername,
		SecretKey: jiucesettings.GatewayPassword,
	}, nil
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
	basesetting, err := m.getBaseStorageSettings(ctx)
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

func (m *StorageApplyer) applyStorageSetIngress(ctx context.Context, tenantname, ssname string) (*TenantStorageOptions, error) {
	basesetting, err := m.getBaseStorageSettings(ctx)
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
	_, err = controllerutil.CreateOrUpdate(ctx, m.client, exist, func() error {
		exist.Spec = ingress.Spec
		return nil
	})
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

func (m *StorageApplyer) getBaseStorageSettings(ctx context.Context) (*RegionBaseStorageOptions, error) {
	secret := &corev1.Secret{}
	if err := m.client.Get(ctx, client.ObjectKey{
		Name:      RegionBaseStorageSecretName,
		Namespace: m.namespace,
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
		if setting.Name == name && plugin.Labels[LabelTenant] == name {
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
				LabelKubernetesManagedBy: "kubegems-pai",
				LabelTenant:              j.Name,
				LabelIsStorageConfig:     "true",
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
