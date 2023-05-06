package service

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	pluginv1beta1 "kubegems.io/kubegems/pkg/apis/plugins/v1beta1"
	"kubegems.io/kubegems/pkg/installer/utils"
	"kubegems.io/pai/pkg/storage"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"
)

const (
	LabelKubernetesManagedBy = "app.kubernetes.io/managed-by"
	LabelTenant              = "pai.kubegems.io/tenant"
	LabelIsStorageConfig     = "pai.kubegems.io/is-storage-config"
)

const RegionBaseStorageSecretName = "kubegems-pai-global"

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

func (m *CoreService) EnableRegionForTenant(ctx context.Context, region, tenant string) error {
	rt := &RegionTenant{
		Base: Base{
			Name: region + "-" + tenant,
		},
		Region: region,
		Tenant: tenant,
	}
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return err
	}
	applyer := &StorageApplyer{namespace: m.options.Namespace, client: cli}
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

type TenantStorageOptions struct {
	S3Addr    string `json:"s3addr,omitempty"`
	AccessKey string `json:"accessKey,omitempty"`
	SecretKey string `json:"secretKey,omitempty"`
}

func (m *StorageApplyer) applyPerTenantStorage(ctx context.Context, tenant string) (*TenantStorageOptions, error) {
	jiucesettings, err := m.prepareJuiceFSSettings(ctx, tenant)
	if err != nil {
		return nil, err
	}
	if err := m.applyJuiceFS(ctx, *jiucesettings); err != nil {
		return nil, err
	}
	return &TenantStorageOptions{
		S3Addr:    jiucesettings.GatewayHost,
		AccessKey: jiucesettings.GatewayAccessKey,
		SecretKey: jiucesettings.GatewaySecretKey,
	}, nil
}

func (m *StorageApplyer) prepareJuiceFSSettings(ctx context.Context, tenant string) (*JuicefsSettings, error) {
	basesetting, err := m.getBaseStorageSettings(ctx)
	if err != nil {
		return nil, err
	}
	juicefsbase, s3opts := basesetting.Juicefs, basesetting.S3
	admincli, err := news3cli(ctx, s3opts)
	if err != nil {
		return nil, fmt.Errorf("unable to create admin s3 client: %s", err)
	}
	createout, err := admincli.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: aws.String(tenant)})
	if err != nil {
		// check if bucket already exists
		return nil, fmt.Errorf("unable to create tenant bucket: %s", err)
	}
	redisdb, err := m.chooseRedisDB(ctx, tenant)
	if err != nil {
		return nil, err
	}
	juicesetting := JuicefsSettings{
		Name: tenant,
		// https://juicefs.com/docs/zh/community/redis_best_practices/#cluster-mode
		MetaURL:                 fmt.Sprintf("%s/%d", juicefsbase.MetaURL, redisdb),
		Storage:                 "s3",
		AccessKey:               s3opts.AccessKey,
		SecretKey:               s3opts.SecretKey,
		Bucket:                  aws.ToString(createout.Location),
		GatewayHost:             fmt.Sprintf("%s.%s", tenant, juicefsbase.GatewayHost),
		GatewayIngressClassName: juicefsbase.IngressClassName,
	}
	return &juicesetting, nil
}

// https://juicefs.com/docs/zh/community/redis_best_practices#cluster-mode
// we use redis in cluster mode, the redis db is used as prefix(but still need to be unique int per tenant)
func (m *StorageApplyer) chooseRedisDB(ctx context.Context, name string) (int, error) {
	// current tenant count + 1
	secrets := &corev1.SecretList{}
	err := m.client.List(ctx, secrets,
		client.InNamespace(m.namespace),
		client.MatchingLabels{LabelIsStorageConfig: "true"},
	)
	if err != nil {
		return 0, err
	}
	maxredisdb := 1 // default db is 0 , so we start from 1
	// find latest redis db from data.metaurl
	for _, secret := range secrets.Items {
		if secret.Data == nil {
			continue
		}
		if metaurl, ok := secret.Data["metaurl"]; ok && strings.Contains(string(metaurl), "redis") {
			index := strings.LastIndex(string(metaurl), "/")
			if index == -1 {
				continue
			}
			dbnumstr := string(metaurl)[index+1:]
			if db, err := strconv.Atoi(dbnumstr); err == nil && db > maxredisdb {
				maxredisdb = db
			}
		}
	}
	return maxredisdb + 1, nil
}

type JuicefsSettings struct {
	// required
	Name      string
	MetaURL   string
	Storage   string
	AccessKey string
	SecretKey string
	Bucket    string

	// gateway
	GatewayHost             string
	GatewayAccessKey        string
	GatewaySecretKey        string
	GatewayIngressClassName string
}

// ref: https://github.com/juicedata/charts/blob/main/charts/juicefs-csi-driver/templates/storageclass.yaml
// after juecefs-csi-driver installed,just create a storageclass and a secret for each tenant for now
func (m *StorageApplyer) applyJuiceFS(ctx context.Context, jucesetting JuicefsSettings) error {
	gatewayplugin := &pluginv1beta1.Plugin{
		ObjectMeta: metav1.ObjectMeta{
			Name:      jucesetting.Name,
			Namespace: m.namespace,
			Labels: map[string]string{
				LabelKubernetesManagedBy: "kubegems-pai",
				LabelTenant:              jucesetting.Name,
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
						"metaurl":   jucesetting.MetaURL,
						"bucket":    jucesetting.Bucket,
						"accessKey": jucesetting.AccessKey,
						"secretKey": jucesetting.SecretKey,
					},
					"gateway": map[string]any{
						"ingress": map[string]any{
							"host": jucesetting.GatewayHost,
						},
						"username": jucesetting.GatewayAccessKey,
						"password": jucesetting.GatewaySecretKey,
					},
				},
			},
		},
	}
	return utils.ApplyResource(ctx, m.client, gatewayplugin, utils.ApplyOptions{})
}

func news3cli(ctx context.Context, options BaseS3Options) (*s3.Client, error) {
	cfg, err := config.LoadDefaultConfig(ctx,
		config.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider(options.AccessKey, options.SecretKey, ""),
		),
		config.WithRegion(options.Region),
		config.WithEndpointResolverWithOptions(
			aws.EndpointResolverWithOptionsFunc(
				func(service, region string, options ...interface{}) (aws.Endpoint, error) {
					// nolint: forcetypeassert
					return aws.Endpoint{URL: options[0].(string)}, nil
				},
			),
		),
	)
	if err != nil {
		return nil, err
	}
	s3cli := s3.NewFromConfig(cfg, func(o *s3.Options) {
		o.UsePathStyle = options.PathStyle
	})
	return s3cli, nil
}
