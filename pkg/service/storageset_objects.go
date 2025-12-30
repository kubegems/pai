package service

import (
	"context"
	"fmt"
	"hash/fnv"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/klauspost/compress/zip"
	"github.com/minio/madmin-go"
	mc "github.com/minio/mc/cmd"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	"kubegems.io/pai/pkg/controller"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

func (m *CoreService) GetDataManager(ctx context.Context, ss *StorageSet, action *DataManagerAction) error {
	cli, err := m.c.ClientOf(ss.Region)
	if err != nil {
		return err
	}
	pvcName := ss.ObjectName()
	ns := m.options.Namespace
	pvc := &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Name: pvcName, Namespace: ns}}
	if err = cli.Get(ctx, client.ObjectKeyFromObject(pvc), pvc); err != nil {
		return err
	}
	pvName := pvc.Spec.VolumeName
	pv := &corev1.PersistentVolume{ObjectMeta: metav1.ObjectMeta{Name: pvName}}
	if err = cli.Get(ctx, client.ObjectKeyFromObject(pv), pv); err != nil {
		return err
	}
	originOptions := make(map[string]string)
	parseMountOptions(pv.Spec.MountOptions, originOptions)
	if size, ok := originOptions["cache-size"]; ok {
		ssize, err := strconv.Atoi(size)
		if err != nil || ssize == 0 {
			action.On = false
			return nil
		}
		action.On = true
		action.CacheSize = uint64(ssize)
		action.WrietCache = false
	}
	if _, ok := originOptions["writeback"]; ok {
		action.WrietCache = true
	}
	if target, ok := originOptions["warmup"]; ok && target != "" {
		action.Warmup = true
	}
	return nil
}

type DataManagerAction struct {
	On        bool   `json:"on"`
	CacheSize uint64 `json:"cacheSize,omitempty"` // MiB
	// PreFetch   uint64 `json:"preFetch,omitempty"`   //1
	WrietCache bool `json:"writeCache,omitempty"` //--writeback
	Warmup     bool `json:"warmup,omitempty"`     //是否启用数据预热,前提是必须要开启数据缓存
}

func (m *CoreService) UpdateDataManager(
	ctx context.Context, ss *StorageSet, opts *DataManagerAction,
) error {
	cli, err := m.c.ClientOf(ss.Region)
	if err != nil {
		return err
	}
	pvcName := ss.ObjectName()
	ns := m.options.Namespace
	pvc := &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Name: pvcName, Namespace: ns}}
	if err = cli.Get(ctx, client.ObjectKeyFromObject(pvc), pvc); err != nil {
		return err
	}
	pvName := pvc.Spec.VolumeName
	pv := &corev1.PersistentVolume{ObjectMeta: metav1.ObjectMeta{Name: pvName}}
	if err = cli.Get(ctx, client.ObjectKeyFromObject(pv), pv); err != nil {
		return err
	}
	newMountOptions := []string{"cache-size=0", "backup-meta=8h"}
	if opts.On {
		originOptions := make(map[string]string)
		parseMountOptions(pv.Spec.MountOptions, originOptions)
		if opts.CacheSize > 0 {
			originOptions["cache-size"] = strconv.Itoa(int(opts.CacheSize))
		}
		if opts.WrietCache {
			originOptions["writeback"] = ""
		}
		if opts.Warmup {
			originOptions["warmup"] = pvcName
		}
		newMountOptions = optionsToSlice(originOptions)
	}
	if _, err = controllerutil.CreateOrUpdate(ctx, cli, pv, func() error {
		pv.Spec.MountOptions = newMountOptions
		return nil
	}); err != nil {
		return err
	}
	return nil
}

func optionsToSlice(mp map[string]string) []string {
	var s []string
	for k, v := range mp {
		key := strings.TrimSpace(k)
		value := strings.TrimSpace(v)
		if value == "" {
			s = append(s, key)
		} else {
			s = append(s, key+"="+value)
		}
	}
	sort.Strings(s)
	return s
}

func parseMountOptions(opts []string, mp map[string]string) {
	for _, opt := range opts {
		index := strings.Index(opt, "=")
		if index == -1 {
			mp[opt] = ""
			continue
		}
		mp[opt[:index]] = opt[index+1:]
	}
}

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

var getCacheUsageFactory = getUsageFactory()

type cacheUsageInfos struct {
	cache        map[string]UsageInfo
	lastModified time.Time
}

func getUsageFactory() func(ctx context.Context,
	cli client.Client, transport http.RoundTripper, region, tenant, name, ns string,
) (map[string]UsageInfo, error) {
	cache := make(map[uint32]*cacheUsageInfos)
	mutex := &sync.Mutex{}
	fnHash := func(r, t string) uint32 {
		confHash := fnv.New32a()
		if _, err := confHash.Write([]byte(r + t)); err != nil {
			return 0
		}
		return confHash.Sum32()
	}
	return func(ctx context.Context, cli client.Client, transport http.RoundTripper, region, tenant, name, ns string) (map[string]UsageInfo, error) {
		hash := fnHash(region, tenant)
		mutex.Lock()
		defer mutex.Unlock()
		if u, ok := cache[hash]; ok && time.Since(u.lastModified) < time.Second*5 {
			if name != "" {
				// 直接用桶名
				return map[string]UsageInfo{name: u.cache[name]}, nil
			} else {
				return u.cache, nil
			}
		}
		tenantObj := &paiv1beta1.Tenant{ObjectMeta: metav1.ObjectMeta{Name: tenant, Namespace: ns}}
		if err := cli.Get(ctx, client.ObjectKeyFromObject(tenantObj), tenantObj); err != nil {
			return nil, err
		}
		adminAK := tenantObj.Status.State.Staus[controller.StorageSetStatusKeyS3AccessKey]
		adminSK := tenantObj.Status.State.Staus[controller.StorageSetStatusKeyS3SecretKey]
		adminCli, err := controller.NewAdminClient(adminAK, adminSK, controller.StorageSetInnerEndpoint(tenant), transport)
		if err != nil {
			return nil, err
		}
		info, err := adminCli.DataUsageInfo(ctx)
		if err != nil {
			return nil, err
		}
		cu := &cacheUsageInfos{
			cache:        make(map[string]UsageInfo),
			lastModified: time.Now(),
		}
		for k, v := range info.BucketsUsage {
			cu.cache[k] = UsageInfo{
				Size:         v.Size,
				ObjectsCount: v.ObjectsCount,
			}
		}
		cache[hash] = cu
		if name != "" {
			// 直接用桶名
			return map[string]UsageInfo{name: cu.cache[name]}, nil
		}
		return cu.cache, nil
	}
}

// 获取数据集的使用量情况
func (m *CoreService) ListStorageSetUsage(ctx context.Context, ss *StorageSet) (ssu UsageInfo, err error) {
	cli, err := m.c.ClientOf(ss.Region)
	if err != nil {
		return
	}
	transport, err := m.c.Transport(ss.Region)
	if err != nil {
		return
	}
	usg, err := getCacheUsageFactory(ctx, cli, transport, ss.Region, ss.Tenant, ss.ObjectName(), m.options.Namespace)
	if err != nil {
		return
	}
	ssu = usg[ss.ObjectName()]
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
func (m *CoreService) ListStorageSetObjects(
	ctx context.Context, ss *StorageSet, prefix string,
) (sos []StorageSetObject, e error) {
	transport, err := m.c.Transport(ss.Region)
	if err != nil {
		return
	}
	s3Cli, bucketName, err := m.generateS3Client(ctx, ss, transport)
	if err != nil {
		return
	}
	for object := range s3Cli.ListObjects(ctx, bucketName, minio.ListObjectsOptions{Prefix: prefix, Recursive: false}) {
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
const PreviewStorageSetObjectMaxSize = 1024 * 1024 * 10 // 10MB

func (m *CoreService) PreviewStorageSetObject(
	ctx context.Context, ss *StorageSet, object string,
) (io.ReadCloser, error) {
	transport, err := m.c.Transport(ss.Region)
	if err != nil {
		return nil, err
	}
	s3Cli, bucketName, err := m.generateS3Client(ctx, ss, transport)
	if err != nil {
		return nil, err
	}
	reader, err := s3Cli.GetObject(ctx, bucketName, object, minio.GetObjectOptions{})
	if err != nil {
		return nil, err
	}
	return reader, nil
}

type MoveObjectInfo struct {
	DestPath  string `json:"destPath"`
	SrcObject string `json:"srcObject"`
}

func (m *CoreService) MoveStorageSetObject(
	ctx context.Context, ss *StorageSet, info *MoveObjectInfo,
) error {

	cli, err := m.c.ClientOf(ss.Region)
	if err != nil {
		return err
	}
	transport, err := m.c.Transport(ss.Region)
	if err != nil {
		return err
	}
	tenant := &paiv1beta1.Tenant{ObjectMeta: metav1.ObjectMeta{Name: ss.Tenant, Namespace: m.options.Namespace}}
	if err := cli.Get(ctx, client.ObjectKeyFromObject(tenant), tenant); err != nil {
		return err
	}
	adminAK := tenant.Status.State.Staus[controller.StorageSetStatusKeyS3AccessKey]
	adminSK := tenant.Status.State.Staus[controller.StorageSetStatusKeyS3SecretKey]
	innerEndpoint := tenant.Status.State.Staus[controller.StorageSetStatusKeyS3InnerEndpoint]

	s3Cli, err := newS3Client(adminAK, adminSK, innerEndpoint, transport)
	if err != nil {
		return err
	}
	realName := filepath.Base(info.SrcObject)
	_, err = s3Cli.CopyObject(ctx, minio.CopyDestOptions{
		Bucket: ss.ObjectName(),
		Object: path.Join(info.DestPath, realName),
	}, minio.CopySrcOptions{
		Bucket: ss.ObjectName(),
		Object: info.SrcObject,
	})
	if err != nil {
		return err
	}
	return s3Cli.RemoveObject(ctx, ss.ObjectName(), info.SrcObject, minio.RemoveObjectOptions{})
}

// 删除桶中的用户信息
func (m *CoreService) deleteBucketUserInfo(ctx context.Context, ss *StorageSet) error {
	bucketName := ss.ObjectName()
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
	if err := cli.Get(ctx, client.ObjectKeyFromObject(storageset), storageset); err != nil {
		return err
	}
	transport, err := m.c.Transport(ss.Region)
	if err != nil {
		return err
	}
	tenant := &paiv1beta1.Tenant{ObjectMeta: metav1.ObjectMeta{Name: ss.Tenant, Namespace: m.options.Namespace}}
	if err := cli.Get(ctx, client.ObjectKeyFromObject(tenant), tenant); err != nil {
		return err
	}
	adminAK := tenant.Status.State.Staus[controller.StorageSetStatusKeyS3AccessKey]
	adminSK := tenant.Status.State.Staus[controller.StorageSetStatusKeyS3SecretKey]
	innerEndpoint := tenant.Status.State.Staus[controller.StorageSetStatusKeyS3InnerEndpoint]
	adminClient, err := controller.NewAdminClient(adminAK, adminSK, innerEndpoint, transport)
	if err != nil {
		return err
	}
	readOnly := storageset.Status.State.Status[controller.StorageSetStatusKeyReadOnlyAccessKey]
	readWrite := storageset.Status.State.Status[controller.StorageSetStatusKeyReadWriteAccessKey]
	if err := removeUserAddPolicy(ctx, adminClient, fmt.Sprintf("%s-readonly", bucketName), readOnly); err != nil {
		return err
	}
	return removeUserAddPolicy(ctx, adminClient, fmt.Sprintf("%s-readwrite", bucketName), readWrite)
}

func removeUserAddPolicy(ctx context.Context, adminClient *madmin.AdminClient, policyName, ak string) error {
	_, err := adminClient.GetUserInfo(ctx, ak)
	if err != nil {
		if !strings.Contains(err.Error(), "Specified user does not exist") {
			return err
		}
	} else {
		if errRemove := adminClient.RemoveUser(ctx, ak); errRemove != nil {
			return errRemove
		}
	}
	_, err = adminClient.InfoCannedPolicyV2(ctx, policyName)
	if err != nil {
		if !strings.Contains(err.Error(), "Specified canned policy does not exist") {
			return err
		}
	} else {
		if errRemove := adminClient.RemoveCannedPolicy(ctx, policyName); errRemove != nil {
			return errRemove
		}
	}
	return nil
}

// 下载对象
// nolint: funlen
func (m *CoreService) DownloadStorageSetObject(
	ctx context.Context, ss *StorageSet, object string, w http.ResponseWriter,
) error {
	transport, err := m.c.Transport(ss.Region)
	if err != nil {
		return err
	}
	s3Cli, bucketName, err := m.generateS3Client(ctx, ss, transport)
	if err != nil {
		return err
	}

	isFolder := strings.HasSuffix(object, "/")
	if isFolder {
		// 目录
		objects, err := listBucketObjects(s3Cli, listObjectsOpts{
			ctx:        ctx,
			prefix:     object,
			bucketName: bucketName,
			recursive:  true,
		})
		if err != nil {
			return err
		}
		resp, pw := io.Pipe()
		go func() {
			defer pw.Close()
			zipw := zip.NewWriter(pw)
			defer zipw.Close()
			for i, obj := range objects {
				name := objects[i].name
				objectContent, err := s3Cli.GetObject(ctx, bucketName, obj.name, minio.GetObjectOptions{})
				if err != nil {
					continue
				}
				modified, _ := time.Parse(time.RFC3339, obj.lastModified.Format(time.RFC3339))
				f, err := zipw.CreateHeader(&zip.FileHeader{
					Name:     name,
					NonUTF8:  false,
					Method:   zip.Deflate,
					Modified: modified,
				})
				if err != nil {
					// Ignore errors, move to next
					continue
				}
				_, err = io.Copy(f, objectContent)
				if err != nil {
					// We have a partial object, report error.
					pw.CloseWithError(err)
					return
				}
			}
		}()
		defer resp.Close()
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", "attachment; filename="+filepath.Base(strings.TrimSuffix(object, "/"))+".zip")
		w.WriteHeader(http.StatusOK)
		_, err = io.Copy(w, resp)
		if err != nil {
			return err
		}
	}

	reader, err := s3Cli.GetObject(ctx, bucketName, object, minio.GetObjectOptions{})
	if err != nil {
		return err
	}
	defer reader.Close()
	w.Header().Set("Content-Disposition", "attachment; filename="+filepath.Base(object))
	_, err = io.Copy(w, reader)
	return err
}

type listObjectsOpts struct {
	ctx        context.Context
	prefix     string
	bucketName string
	recursive  bool
}
type bucketObject struct {
	name         string
	size         int64
	lastModified time.Time
	etag         string
}

func listBucketObjects(cli *minio.Client, listOpts listObjectsOpts) ([]*bucketObject, error) {
	// nolint: prealloc
	var objs []*bucketObject
	opts := minio.ListObjectsOptions{
		Prefix:    listOpts.prefix,
		Recursive: listOpts.recursive,
	}
	for lsObj := range cli.ListObjects(listOpts.ctx, listOpts.bucketName, opts) {
		if lsObj.Err != nil {
			return nil, lsObj.Err
		}
		objs = append(objs, &bucketObject{
			name:         lsObj.Key,
			size:         lsObj.Size,
			lastModified: lsObj.LastModified,
			etag:         lsObj.ETag,
		})
	}
	return objs, nil
}

// 上传对象到数据集
func (m *CoreService) UploadStorageSetObject(ctx context.Context, ss *StorageSet, req *http.Request) error {
	transport, err := m.c.Transport(ss.Region)
	if err != nil {
		return err
	}
	s3Cli, bucketName, err := m.generateS3Client(ctx, ss, transport)
	if err != nil {
		return err
	}
	if err := req.ParseMultipartForm(32 << 20); err != nil {
		return err
	}
	mForm := req.MultipartForm
	if mForm == nil {
		return fmt.Errorf("no file found in form")
	}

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
		_, err = s3Cli.PutObject(ctx, bucketName, k, file, size, minio.PutObjectOptions{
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
func (m *CoreService) DeleteStorageSetObject(ctx context.Context,
	ss *StorageSet, objects []DeleteStorageSetObjects,
) error {
	transport, err := m.c.Transport(ss.Region)
	if err != nil {
		return err
	}
	s3, bucketName, err := m.generateS3Client(ctx, ss, transport)
	if err != nil {
		return err
	}
	for i := 0; i < len(objects); i++ {
		del := objects[i]
		objectCh := make(chan minio.ObjectInfo)
		go func() {
			defer close(objectCh)
			if strings.HasSuffix(del.Path, "/") {
				for lsObj := range s3.ListObjects(ctx, bucketName, minio.ListObjectsOptions{
					Prefix:    del.Path,
					Recursive: del.Recursive,
					MaxKeys:   -1,
				}) {
					objectCh <- lsObj
				}
			}
			for lsObj := range s3.ListObjects(ctx, bucketName, minio.ListObjectsOptions{
				Prefix:    del.Path,
				Recursive: !del.Recursive,
				MaxKeys:   -1,
			}) {
				objectCh <- lsObj
			}
		}()
		for del := range s3.RemoveObjects(ctx, bucketName, objectCh, minio.RemoveObjectsOptions{}) {
			if del.Err != nil {
				return del.Err
			}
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

func (m *CoreService) generateS3Client(ctx context.Context, ss *StorageSet, transport http.RoundTripper) (*minio.Client, string, error) {
	bucket, ak, sk, endpoint, err := m.getS3Credentials(ctx, ss)
	if err != nil {
		return nil, "", err
	}
	s3Cli, err := newS3Client(ak, sk, endpoint, transport)
	if err != nil {
		return nil, "", err
	}
	return s3Cli, bucket, nil
}

func (m *CoreService) getS3Credentials(ctx context.Context, ss *StorageSet) (string, string, string, string, error) {
	if err := m.GetStorageSet(ctx, ss, GetStorageSetOptions{WithS3Credential: true}); err != nil {
		return "", "", "", "", err
	}
	ak, sk := ss.Status.ReadWriteUserName, ss.Status.ReadWritePassword
	if ss.Public || ak == "" || sk == "" {
		ak, sk = ss.Status.ReadOnlyUserName, ss.Status.ReadOnlyPassword
	}
	return ss.ObjectName(), ak, sk, controller.StorageSetInnerEndpoint(ss.Tenant), nil
}

var newS3Client = newS3Factory()

func getClientHash(a, b, c string) uint32 {
	confHash := fnv.New32a()
	if _, err := confHash.Write([]byte(a + b + c)); err != nil {
		return 0
	}
	confSum := confHash.Sum32()
	return confSum
}

func newS3Factory() func(ak, sk, endpoint string, transport http.RoundTripper) (*minio.Client, error) {
	clientCache := make(map[uint32]*minio.Client)
	mutex := &sync.Mutex{}
	return func(ak, sk, endpoint string, transport http.RoundTripper) (*minio.Client, error) {
		target, err := url.Parse(endpoint)
		if err != nil {
			return nil, err
		}
		hash := getClientHash(ak, sk, target.Host)
		mutex.Lock()
		defer mutex.Unlock()
		api, found := clientCache[hash]
		if !found {
			if transport == nil {
				transport = getHTTPTransport()
			}
			newapi, err := minio.New(target.Host, &minio.Options{
				Creds:     credentials.NewStaticV4(ak, sk, ""),
				Secure:    target.Scheme == "https",
				Transport: transport,
			})
			if err != nil {
				return nil, err
			}
			newapi.SetAppInfo("pai-s3", "0.0.1")
			clientCache[hash] = newapi
			api = newapi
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
	pathJoinFinalSlash := func(elem ...string) string {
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
