package service

import (
	"context"
	"hash/fnv"
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	"kubegems.io/pai/pkg/controller"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type StorageSetUsageInfo struct {
	ObjectsTotalCount uint64               `json:"objectsCount"`
	BucketsCount      uint64               `json:"bucketsCount"`
	ObjectsTotalSize  uint64               `json:"objectsTotalSize"`
	StorageSetUsage   map[string]UsageInfo `json:"bucketsUsageInfo"`
}
type UsageInfo struct {
	Size         uint64 `json:"size"`
	ObjectsCount uint64 `json:"objectsCount"`
}

func (m *CoreService) ListStorageSetUsage(ctx context.Context, region, tenantName string) (ssu StorageSetUsageInfo, err error) {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return
	}
	tenant := &paiv1beta1.Tenant{ObjectMeta: metav1.ObjectMeta{Name: tenantName, Namespace: m.options.Namespace}}
	if err = cli.Get(ctx, client.ObjectKeyFromObject(tenant), tenant); err != nil {
		return
	}
	adminAK := tenant.Status.State.Staus[controller.StorageSetStatusKeyS3AccessKey]
	adminSK := tenant.Status.State.Staus[controller.StorageSetStatusKeyS3SecretKey]
	endpoint := tenant.Status.State.Staus[controller.StorageSetStatusKeyS3Endpoint]
	adminCli, err := controller.NewAdminClient(adminAK, adminSK, endpoint)
	if err != nil {
		return
	}
	info, err := adminCli.DataUsageInfo(ctx)
	if err != nil {
		return
	}
	ssu.ObjectsTotalCount = info.ObjectsTotalCount
	ssu.BucketsCount = info.BucketsCount
	ssu.ObjectsTotalSize = info.ObjectsTotalSize
	ssu.StorageSetUsage = make(map[string]UsageInfo)
	for k, v := range info.BucketsUsage {
		ssu.StorageSetUsage[k] = UsageInfo{
			Size:         v.Size,
			ObjectsCount: v.ObjectsCount,
		}
	}
	return
}

func (m *CoreService) ListStorageSetObjects(ctx context.Context, region, tenantName, bucket string) (interface{}, error) {
	return nil, nil
}

var newS3Client = newS3Factory()

func getClientHash(a, b, c string) uint32 {
	confHash := fnv.New32a()
	confHash.Write([]byte(a + b + c))
	confSum := confHash.Sum32()
	return confSum
}
func newS3Factory() func(ak, sk, endpoint string) (*minio.Client, error) {
	clientCache := make(map[uint32]*minio.Client)
	mutex := &sync.Mutex{}
	return func(ak, sk, endpoint string) (*minio.Client, error) {
		target, err := url.Parse(endpoint)
		if err != nil {
			return nil, err
		}
		useTLS := true
		if target.Scheme == "http" {
			useTLS = false
		}
		host := target.Host

		hash := getClientHash(ak, sk, host)
		mutex.Lock()
		defer mutex.Unlock()

		var (
			api   *minio.Client
			found bool
		)
		if api, found = clientCache[hash]; !found {

			var transport http.RoundTripper = &http.Transport{
				DialContext: (&net.Dialer{
					Timeout:   10 * time.Second,
					KeepAlive: 15 * time.Second,
				}).DialContext,
				MaxIdleConnsPerHost:   256,
				IdleConnTimeout:       90 * time.Second,
				TLSHandshakeTimeout:   10 * time.Second,
				ExpectContinueTimeout: 10 * time.Second,
				// Set this value so that the underlying transport round-tripper
				// doesn't try to auto decode the body of objects with
				// content-encoding set to `gzip`.
				//
				// Refer:
				//    https://golang.org/src/net/http/transport.go?h=roundTrip#L1843
				DisableCompression: true,
			}

			creds := credentials.NewStaticV4(ak, sk, "")
			var e error
			api, e = minio.New(host, &minio.Options{
				Creds:     creds,
				Secure:    useTLS,
				Transport: transport,
			})

			if e != nil {
				return nil, err
			}
			api.SetAppInfo("pai-s3", "0.0.1")
			clientCache[hash] = api
		}

		return api, nil
	}
}
