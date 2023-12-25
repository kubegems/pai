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

package controller

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"strings"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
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
	StorageSetStatusKeyPersistentVolumeClaim     = "pvc"
	StorageSetStatusKeyPersistentVolumeClaimSize = "pvc.size"
	StorageSetStatusKeyS3Endpoint                = "s3.endpoint"
	StorageSetStatusKeyS3AccessKey               = "s3.accessKey"
	StorageSetStatusKeyS3SecretKey               = "s3.secretKey"
	StorageSetStatusKeyS3Bucket                  = "s3.bucket"

	StorageSetStatusKeyPublicS3AccessKey = "s3-public.accessKey"
	StorageSetStatusKeyPublicS3SecretKey = "s3-public.secretKey"
)

var DefaultStorageCapacity = resource.MustParse("10Gi")

const (
	StorageJuiceFSNamespace = "juicefs-system"
)

var _ StorageProvider = &JuiceFSStorageProvider{}

type JuiceFSStorageProvider struct {
	StorageApplyer *StorageApplyer
	Cli            client.Client
	Namespcae      string
}

func NewJuiceFSStorageProvider(cli client.Client, namespace string, ingree *IngressOptions) *JuiceFSStorageProvider {
	return &JuiceFSStorageProvider{
		Cli:       cli,
		Namespcae: namespace,
		StorageApplyer: &StorageApplyer{
			namespace:      namespace,
			client:         cli,
			ingressOptions: ingree,
		},
	}
}

// SyncTenant syncs tenant to storage provider
func (p *JuiceFSStorageProvider) SyncTenant(ctx context.Context, tenant *paiv1beta1.Tenant) error {
	s3, err := p.StorageApplyer.applyPerTenantStorage(ctx, tenant)
	if err != nil {
		return err
	}
	if tenant.Status.State.Staus == nil {
		tenant.Status.State.Staus = make(map[string]string)
	}
	tenant.Status.State.Staus[StorageSetStatusKeyS3AccessKey] = s3.AccessKey
	tenant.Status.State.Staus[StorageSetStatusKeyS3SecretKey] = s3.SecretKey
	tenant.Status.State.Staus[StorageSetStatusKeyPublicS3AccessKey] = s3.PublicAccessKey
	tenant.Status.State.Staus[StorageSetStatusKeyPublicS3SecretKey] = s3.PublicSecretKey
	return nil
}

func (p *JuiceFSStorageProvider) RemoveTenant(ctx context.Context, tenant *paiv1beta1.Tenant) error {
	return p.StorageApplyer.removePerTenantStorage(ctx, tenant.Name)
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

	isPublic := IsShared(ss)
	if isPublic {
		if !IsShared(tenant) {
			SetShared(tenant)
			if err := p.Cli.Update(ctx, tenant); err != nil {
				return err
			}
		}
	}

	pvc := &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Name: ss.Name, Namespace: ss.Namespace}}
	if _, err := controllerutil.CreateOrUpdate(ctx, p.Cli, pvc, func() error {
		// merge labels and annotations
		pai.MergeLabelsAnnotations(pvc, ss.Labels, ss.Annotations)
		// set owner reference
		if err := controllerutil.SetControllerReference(ss, pvc, p.Cli.Scheme()); err != nil {
			return err
		}
		pvc.Spec.StorageClassName = pointer.String(p.TenantStorageClassName(tenantname))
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
	meta, err := p.StorageApplyer.applyStorageSetIngress(ctx, ingressPrefix(ss), tenantname, ss, isPublic)
	if err != nil {
		return err
	}
	ss.Status.State.Status[StorageSetStatusKeyS3Endpoint] = meta.S3Addr
	ss.Status.State.Status[StorageSetStatusKeyS3Bucket] = pvc.Name

	if isPublic {
		ss.Status.State.Status[StorageSetStatusKeyS3AccessKey] = tryKeys(
			tenant.Status.State.Staus, StorageSetStatusKeyPublicS3AccessKey)
		ss.Status.State.Status[StorageSetStatusKeyS3SecretKey] = tryKeys(
			tenant.Status.State.Staus, StorageSetStatusKeyPublicS3SecretKey)
	} else {
		ss.Status.State.Status[StorageSetStatusKeyS3AccessKey] = tryKeys(
			tenant.Status.State.Staus, StorageSetStatusKeyS3AccessKey)
		ss.Status.State.Status[StorageSetStatusKeyS3SecretKey] = tryKeys(
			tenant.Status.State.Staus, StorageSetStatusKeyS3SecretKey)
	}
	return nil
}

func (p *JuiceFSStorageProvider) RemoveStorageSet(ctx context.Context, ss *paiv1beta1.StorageSet) error {
	// pvc has owner reference, so it will be deleted automatically

	// ingress not the same namespace with storage set, so we need to remove it manually
	return p.StorageApplyer.removeStorageSetIngress(ctx, ss.Name)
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
	namespace      string
	client         client.Client
	ingressOptions *IngressOptions
}

type TenantStorageOptions struct {
	S3Addr string `json:"s3addr,omitempty"`
}

type S3Meta struct {
	AccessKey       string `json:"accessKey,omitempty"`
	SecretKey       string `json:"secretKey,omitempty"`
	PublicAccessKey string `json:"publicAccessKey,omitempty"`
	PublicSecretKey string `json:"publicSecretKey,omitempty"`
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
	return client.IgnoreNotFound(m.client.Delete(ctx, plugin))
}

var pt = networkingv1.PathTypeImplementationSpecific

// nolint funlen
func (m *StorageApplyer) applyStorageSetIngress(ctx context.Context,
	ingressprefix, tenantname string, ss *paiv1beta1.StorageSet, isPublic bool,
) (*TenantStorageOptions, error) {
	basesetting := GetBaseIngressSetting(m.ingressOptions)
	destsvc := TenantGateWayName(tenantname)
	if isPublic {
		destsvc += "-public"
	}
	ssname := ss.Name
	ingresshostname := IngressHost(ingressprefix, ssname, basesetting.BaseHost)
	ingress := &networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{Name: ssname, Namespace: m.namespace}}
	if _, err := controllerutil.CreateOrUpdate(ctx, m.client, ingress, func() error {
		pai.MergeLabelsAnnotations(ingress, ss.Labels, ss.Annotations)
		pai.MergeLabelsAnnotations(ingress, nil, map[string]string{
			"nginx.ingress.kubernetes.io/proxy-body-size": "0",
			"nginx.ingress.kubernetes.io/app-root":        fmt.Sprintf("/buckets/%s/browse", ssname),
			"nginx.ingress.kubernetes.io/use-regex":       "true",
		})
		consolePathRegexp := fmt.Sprintf(
			`/(api/v1/)?(login|logout|session|fav.*|(static|styles).*|\w+\.json|users|buckets(/%s(/.*)?)?)$`, ssname)
		s3path := "/" + ssname
		// if isPublic {
		// consolePathRegexp = `/(api/v1/)?(login|logout|session|fav.*|(static|styles).*|\w+\.json|users|buckets(/.*)?)$`
		// s3path = "/"
		// }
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
						Path: consolePathRegexp, PathType: &pt,
						Backend: networkingv1.IngressBackend{Service: &networkingv1.IngressServiceBackend{
							Name: destsvc, Port: networkingv1.ServiceBackendPort{Name: "console"},
						}},
					},
					{
						Path: s3path, PathType: &pt,
						Backend: networkingv1.IngressBackend{Service: &networkingv1.IngressServiceBackend{
							Name: destsvc,
							Port: networkingv1.ServiceBackendPort{Name: "http"},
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
	shared := IsShared(paitenant)
	pubak, pubsk := "anonymous", "anonymous"
	_, err := controllerutil.CreateOrPatch(ctx, m.client, tenantplugin, func() error {
		pai.MergeLabelsAnnotations(tenantplugin, map[string]string{pai.LabelTenant: tenantname}, nil)

		tenantplugin.Spec.Kind = pluginv1beta1.BundleKindHelm
		tenantplugin.Spec.Chart = "juicefs-tenant"
		tenantplugin.Spec.URL = "https://charts.kubegems.io/kubegems"
		tenantplugin.Spec.Version = "1.0.0"
		tenantplugin.Spec.Values.Raw = nil // clear raw values to use object values
		if tenantplugin.Spec.Values.Object == nil {
			tenantplugin.Spec.Values.Object = map[string]any{}
		}
		setPathIfEmpty(tenantplugin.Spec.Values.Object, TenantBucketName(tenantname), "s3", "bucket")
		// Options for `juicefs format` or `juicefs auth` command, connected by `,`, such as `block-size=4096,capacity=10`.
		// Refer to ["Community Edition document"](https://juicefs.com/docs/community/command_reference#format) or
		// ["Cloud Service document"](https://juicefs.com/docs/cloud/reference/commands_reference#auth) for more information.
		formatoptions := []string{}
		// get number of GiB; 1GiB = 1024 * 1024 * 1024 = 1073741824 = 1 << 30
		// attention: 2 ^ 30 is not 2^30, it is 2 XOR 30 in golang
		if storagelimitGB := (paitenant.Spec.Resources.Limits.Storage().Value() / int64(1<<30)); storagelimitGB != 0 {
			formatoptions = append(formatoptions, fmt.Sprintf("capacity=%d", storagelimitGB))
		}
		if len(formatoptions) != 0 {
			setPath(tenantplugin.Spec.Values.Object, strings.Join(formatoptions, ","), "s3", "formatOptions")
		}
		ak = setPathIfEmpty(tenantplugin.Spec.Values.Object, ak, "gateway", "username")
		sk = setPathIfEmpty(tenantplugin.Spec.Values.Object, sk, "gateway", "password")
		setPath(tenantplugin.Spec.Values.Object, shared, "publicGateway", "enabled")
		pubak = setPathIfEmpty(tenantplugin.Spec.Values.Object, pubak, "publicGateway", "username")
		pubsk = setPathIfEmpty(tenantplugin.Spec.Values.Object, pubsk, "publicGateway", "password")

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
	return &S3Meta{AccessKey: ak, SecretKey: sk, PublicAccessKey: pubak, PublicSecretKey: pubsk}, nil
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
	TLSSecretName    string
}

func (s IngressNetworkBaseSetting) Schema() string {
	if s.TLSSecretName != "" {
		return "https"
	}
	return "http"
}

func (s IngressNetworkBaseSetting) URL(hostnameoverride string) string {
	schema, host, port := s.Schema(), s.BaseHost, s.BasePort
	if hostnameoverride != "" {
		host = hostnameoverride
	}
	if port != "" {
		host = net.JoinHostPort(host, port)
	}
	u := url.URL{Scheme: schema, Host: host}
	return u.String()
}

func GetBaseIngressSetting(opts *IngressOptions) *IngressNetworkBaseSetting {
	host, port := opts.BaseHost, ""
	if i := strings.LastIndex(opts.BaseHost, ":"); i != -1 {
		host, port = opts.BaseHost[:i], opts.BaseHost[i+1:]
	}
	return &IngressNetworkBaseSetting{
		IngressClassName: opts.ClassName,
		BaseHost:         host,
		BasePort:         port,
		TLSSecretName:    opts.SecretName,
	}
}

func randS3SecretKey() string {
	return RandString(16)
}

func randS3AccessKey() string {
	return RandString(16)
}

func TenantStorageClassName(tenant string) string {
	return JuiceFSTenantPluginPrefix + tenant
}

func TenantGateWayName(tenant string) string {
	return JuiceFSTenantPluginPrefix + tenant + "-gateway"
}
