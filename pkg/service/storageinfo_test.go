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

package service

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	mc "github.com/minio/mc/cmd"
	"github.com/minio/minio-go/v7"
	"kubegems.io/pai/pkg/controller"
)

var (
	globalctx = context.Background()
	ak        = "minioadmin"
	sk        = "minioadmin"
	endpoint  = "http://127.0.0.1:9000"
)

func TestListStorageSetUsage(t *testing.T) {
	adminCli, err := controller.NewAdminClient(ak, sk, endpoint, nil)
	if err != nil {
		return
	}
	info, err := adminCli.DataUsageInfo(globalctx)
	if err != nil {
		return
	}
	ssu := StorageSetUsageInfo{}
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
	t.Log(ssu)
}

func TestListStorageSetObjects(t *testing.T) {
	s3Cli, err := newS3Client(ak, sk, endpoint, nil)
	if err != nil {
		t.Fatal(err)
	}
	var ss []StorageSetObject
	for object := range s3Cli.ListObjects(globalctx, "bucket-zk", minio.ListObjectsOptions{Prefix: "", Recursive: false}) {
		ss = append(ss, StorageSetObject{
			ETag:         object.ETag,
			Key:          object.Key,
			LastModified: object.LastModified,
			Size:         object.Size,
			ContentType:  object.ContentType,
			StorageClass: object.StorageClass,
		})
	}
	t.Log(ss)

}

func TestPreviewStorageSetObject(t *testing.T) {
	s3Cli, err := newS3Client(ak, sk, endpoint, nil)
	if err != nil {
		t.Fatal(err)
	}
	objectName := "登录说明.txt"
	reader, err := s3Cli.GetObject(globalctx, "bucket-zk", objectName, minio.GetObjectOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	if err := catOut(reader, int64(-1)); err != nil {
		t.Fatal(err)
	}
}

func TestUploadStorageSetObject(t *testing.T) {
	s3Cli, err := newS3Client(ak, sk, endpoint, nil)
	if err != nil {
		t.Fatal(err)
	}
	req, err := generateRequest()
	if err != nil {
		t.Fatal(err)
	}

	req.ParseMultipartForm(32 << 20)
	mForm := req.MultipartForm
	for k := range mForm.File {
		file, fileHeader, err := req.FormFile(k)
		if err != nil {
			t.Fatal(err)
		}
		contentType := fileHeader.Header.Get("Content-Type")
		if contentType == "" {
			contentType = "application/octet-stream"
		}
		objectName := k
		size := fileHeader.Size
		_, err = s3Cli.PutObject(globalctx, "bucket-zk", objectName, file, size, minio.PutObjectOptions{
			ContentType:      contentType,
			DisableMultipart: true, // Do not upload as multipart stream for console uploader.
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func generateRequest() (*http.Request, error) {
	bodyBuf := &bytes.Buffer{}
	bodyWriter := multipart.NewWriter(bodyBuf)
	//写文件dir1/data1
	fileWriter, err := bodyWriter.CreateFormFile("/dir1/data1", "data1")
	if err != nil {
		return nil, err
	}
	io.Copy(fileWriter, strings.NewReader("this is test file content1"))
	//写文件dir1/data2
	fileWriter1, err := bodyWriter.CreateFormFile("/dir1/data2", "data2")
	if err != nil {
		return nil, err
	}
	io.Copy(fileWriter1, strings.NewReader("this is test file content2"))

	bodyWriter.Close()
	contentType := bodyWriter.FormDataContentType()
	req, err := http.NewRequest("POST", "http://127.0.0.1:9999", bodyBuf)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", contentType)
	return req, nil
}

func TestDeleteStorageSetObject(t *testing.T) {
	objects := []DeleteStorageSetObjects{
		{
			Path: "test/test/abcq.txt",
			//Recursive: true,
		},
		{
			Path:      "登录说明.txt",
			Recursive: false,
		},
	}
	for i := 0; i < len(objects); i++ {
		del := objects[i]
		s3Config := &mc.Config{
			AccessKey:  ak,
			SecretKey:  sk,
			Signature:  "S3v4",
			HostURL:    getObjectUrl(endpoint, "bucket-zk", del.Path),
			AppName:    "pai",
			AppVersion: "v0.0.1",
			Insecure:   false,
			Transport:  getHTTPTransport(),
		}
		client, err := mc.S3New(s3Config)
		if err != nil {
			t.Fatal(err)
		}
		s3Client, ok := client.(*mc.S3Client)
		if !ok {
			t.Fatal(fmt.Errorf("the provided url doesn't point to a S3 server"))
		}
		if err := deleteMultiObjects(globalctx, s3Client, del.Path, del.Recursive); err != nil {
			t.Fatal(err)
		}

	}
}

func catOut(r io.Reader, size int64) error {
	var n int64
	var e error

	var stdout = os.Stdout
	// Read till EOF.
	if n, e = io.Copy(stdout, r); e != nil {
		switch e := e.(type) {
		case *os.PathError:
			if e.Err == syscall.EPIPE {
				// stdout closed by the user. Gracefully exit.
				return nil
			}
			return e
		default:
			return e
		}
	}
	if size != -1 && n < size {
		return fmt.Errorf("EOF")
	}
	if size != -1 && n > size {
		return fmt.Errorf("EOF")
	}
	return nil
}

func TestListDirs(t *testing.T) {
	var (
		count int
		size  int64
	)
	bucketPath := "/Users/kezheng/Code/gopath/src/github.com/kubegems/pai/tmp/data-mirror/ttt"
	realPath, err := os.Readlink(bucketPath)
	if err != nil {
		fmt.Println("Readlink error:", err)
		return
	}
	realPath = filepath.Join(filepath.Dir(bucketPath), realPath)
	err = filepath.WalkDir(realPath, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			// 处理访问错误，跳过继续
			//fmt.Printf("Warning: Error accessing %s: %v\n", path, err)
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		// 跳过 .minio.sys 目录（包括软链接形式的）
		if info.IsDir() && (info.Name() == "." || info.Name() == "..") {
			fmt.Printf("SKIPPING: %s/\n", path)
			return filepath.SkipDir
		}

		// 只统计普通文件，跳过目录
		if !info.IsDir() {
			count += 1
			size += info.Size()
			fmt.Printf("%s (%d bytes)\n", path, info.Size())
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Log("success")
	t.Log(size)
	t.Log(count)
}
