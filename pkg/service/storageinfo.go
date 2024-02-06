package service

import (
	"context"
	"fmt"
	"hash/fnv"
	"net"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	mc "github.com/minio/mc/cmd"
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

// 获取各个数据集的使用量情况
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

type StorageSetObject struct {
	ETag         string    `json:"etag"`
	Key          string    `json:"name"`
	LastModified time.Time `json:"lastModified"`
	Size         int64     `json:"size"`
	ContentType  string    `json:"contentType"`
	StorageClass string    `json:"storageClass"`
}

// 列举数据集的对象列表
func (m *CoreService) ListStorageSetObjects(ctx context.Context, region, tenantName, bucket string, readonly bool) (sos []StorageSetObject, e error) {
	s3Cli, err := m.generateS3Client(ctx, region, tenantName, bucket, readonly)
	if err != nil {
		return
	}
	for object := range s3Cli.ListObjects(ctx, bucket, minio.ListObjectsOptions{Prefix: "", Recursive: false}) {
		sos = append(sos, StorageSetObject{
			ETag:         object.ETag,
			Key:          object.Key,
			LastModified: object.LastModified,
			Size:         object.Size,
			ContentType:  object.ContentType,
			StorageClass: object.StorageClass,
		})
	}
	return
}

// 预览数据集的对象
func (m *CoreService) PreviewStorageSetObject(ctx context.Context, region, tenantName, bucket, object string, readonly bool) (*minio.Object, error) {
	s3Cli, err := m.generateS3Client(ctx, region, tenantName, bucket, readonly)
	if err != nil {
		return nil, err
	}
	return s3Cli.GetObject(ctx, bucket, object, minio.GetObjectOptions{})

}

// 上传对象到数据集
func (m *CoreService) UploadStorageSetObject(ctx context.Context, region, tenantName, bucket, object string, req *http.Request) error {
	s3Cli, err := m.generateS3Client(ctx, region, tenantName, bucket, false)
	if err != nil {
		return err
	}
	req.ParseMultipartForm(32 << 20)
	mForm := req.MultipartForm

	for k := range mForm.File {
		file, fileHeader, err := req.FormFile(k)
		if err != nil {
			return err
		}
		contentType := fileHeader.Header.Get("Content-Type")
		if contentType == "" {
			contentType = "application/octet-stream"
		}
		size := fileHeader.Size
		_, err = s3Cli.PutObject(ctx, bucket, k, file, size, minio.PutObjectOptions{
			ContentType:      contentType,
			DisableMultipart: true, // Do not upload as multipart stream for console uploader.
		})
		if err != nil {
			return err
		}
	}

	return nil

}

type DeleteStorageSetObjects struct {
	Path string `json:"path,omitempty"`
	// recursive
	Recursive bool `json:"recursive,omitempty"`
}

// 删除对象
func (m *CoreService) DeleteStorageSetObject(ctx context.Context, region, tenantName, bucket string, objects []DeleteStorageSetObjects) error {
	ak, sk, endpoint, err := m.getS3Credentials(ctx, region, tenantName, bucket, false)
	if err != nil {
		return err
	}
	for i := 0; i < len(objects); i++ {
		del := objects[i]
		s3Config := &mc.Config{
			AccessKey:  ak,
			SecretKey:  sk,
			Signature:  "S3v4",
			HostURL:    getObjectUrl(endpoint, bucket, del.Path),
			AppName:    "pai",
			AppVersion: "v0.0.1",
			Insecure:   false,
			Transport:  getHTTPTransport(),
		}
		client, err := mc.S3New(s3Config)
		if err != nil {
			return err.Cause
		}
		s3Client, ok := client.(*mc.S3Client)
		if !ok {
			return fmt.Errorf("the provided url doesn't point to a S3 server")
		}
		if err := deleteMultiObjects(ctx, s3Client, del.Path, del.Recursive); err != nil {
			return err
		}

	}
	return nil
}

func deleteMultiObjects(ctx context.Context, client *mc.S3Client, path string, recursive bool) error {
	opts := mc.ListOptions{
		Recursive:         recursive,
		Incomplete:        false,
		ShowDir:           mc.DirNone,
		WithOlderVersions: true,
		WithDeleteMarkers: true,
	}
	lctx, cancel := context.WithCancel(ctx)
	defer cancel()

	contentCh := make(chan *mc.ClientContent)

	go func() {
		defer close(contentCh)

		for content := range client.List(lctx, opts) {
			if content.Err != nil {
				continue
			}

			if !strings.HasSuffix(filepath.FromSlash(content.URL.Path), path) && !strings.HasSuffix(path, "/") {
				continue
			}

			select {
			case contentCh <- content:
			case <-lctx.Done():
				return
			}
		}
	}()

	for result := range client.Remove(ctx, false, false, false, contentCh) {
		if result.Err != nil {
			return result.Err.Cause
		}
	}

	return nil
}

func (m *CoreService) generateS3Client(ctx context.Context, region, tenantName, bucket string, readonly bool) (*minio.Client, error) {
	ak, sk, endpoint, err := m.getS3Credentials(ctx, region, tenantName, bucket, readonly)
	if err != nil {
		return nil, err
	}
	s3Cli, err := newS3Client(ak, sk, endpoint)
	if err != nil {
		return nil, err
	}
	return s3Cli, nil
}

func (m *CoreService) getS3Credentials(ctx context.Context, region, tenantName, bucket string, readonly bool) (string, string, string, error) {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return "", "", "", err
	}
	tenant := &paiv1beta1.Tenant{ObjectMeta: metav1.ObjectMeta{Name: tenantName, Namespace: m.options.Namespace}}
	if err = cli.Get(ctx, client.ObjectKeyFromObject(tenant), tenant); err != nil {
		return "", "", "", err
	}
	ss := &StorageSet{}
	ss.Name = bucket
	if err = staticCheckStorageSet(ss); err != nil {
		return "", "", "", err
	}
	storageset := &paiv1beta1.StorageSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:      ss.ObjectName(),
			Namespace: m.options.Namespace,
		},
	}
	if err := cli.Get(ctx, client.ObjectKeyFromObject(storageset), storageset); err != nil {
		return "", "", "", err
	}
	ak := storageset.Status.State.Status[controller.StorageSetStatusKeyReadWriteAccessKey]
	sk := storageset.Status.State.Status[controller.StorageSetStatusKeyReadWriteSecretKey]
	if readonly {
		ak = storageset.Status.State.Status[controller.StorageSetStatusKeyReadOnlyAccessKey]
		sk = storageset.Status.State.Status[controller.StorageSetStatusKeyReadOnlySecretKey]
	}
	endpoint := tenant.Status.State.Staus[controller.StorageSetStatusKeyS3Endpoint]
	return ak, sk, endpoint, nil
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

			var transport http.RoundTripper = getHTTPTransport()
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

func getHTTPTransport() *http.Transport {
	return &http.Transport{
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
}
func getObjectUrl(endpoint, bucket, prefix string) string {
	var pathJoinFinalSlash = func(elem ...string) string {
		if len(elem) > 0 {
			if strings.HasSuffix(elem[len(elem)-1], "/") {
				return path.Join(elem...) + "/"
			}
		}
		return path.Join(elem...)
	}
	var p string
	if strings.TrimSpace(bucket) != "" {
		p = path.Join(p, bucket)
	}
	if strings.TrimSpace(prefix) != "" {
		p = pathJoinFinalSlash(p, prefix)
	}
	return fmt.Sprintf("%s/%s", endpoint, p)
}
