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
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/go-logr/logr"
	"golang.org/x/exp/maps"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"
	"kubegems.io/pai/pkg/apis/pai"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
)

// same with controller's service account
const StorageSetDownloaderServiceAccount = "kubegems-pai-controller"

// 满足条件才出发storageset的sync
func (r *StorageSetReconciler) UpdateByJobPodStatucChanges() predicate.Predicate {
	return predicate.Funcs{
		UpdateFunc: func(e event.UpdateEvent) bool {
			pod, ok := e.ObjectNew.(*corev1.Pod)
			if !ok {
				return false
			}
			if pod.DeletionTimestamp != nil {
				return false
			}
			if pod.Status.Phase == "" {
				return false
			}
			old, ok := e.ObjectOld.(*corev1.Pod)
			if !ok {
				return false
			}
			if old.Status.Phase != pod.Status.Phase {
				return true
			}
			//  is pod restart count changed
			countold, countnew := 0, 0
			for _, status := range old.Status.ContainerStatuses {
				countold += int(status.RestartCount)
			}
			for _, status := range pod.Status.ContainerStatuses {
				countnew += int(status.RestartCount)
			}
			return countold != countnew
		},
	}
}

func (r *StorageSetReconciler) SyncDownloaders(ctx context.Context, storageSet *paiv1beta1.StorageSet) error {
	exists := make(map[string]bool)
	for i := range storageSet.Spec.Downloaders {
		exists[storageSet.Spec.Downloaders[i].Name] = true
		downloader := &storageSet.Spec.Downloaders[i]
		state := GetStorageSetDownloaderState(downloader.Name, &storageSet.Status)

		if err := r.SyncDownloader(ctx, storageSet, downloader, state); err != nil {
			state.Message = err.Error()
			state.PodStatus = string(corev1.PodFailed)
			return err
		}
	}
	// remove downloader states not exists in spec
	newstates := make([]paiv1beta1.StorageDownloaderState, 0, len(storageSet.Status.DownloaderStates))
	for i := range storageSet.Status.DownloaderStates {
		if exists[storageSet.Status.DownloaderStates[i].Name] {
			newstates = append(newstates, storageSet.Status.DownloaderStates[i])
		} else {
			// remove pod if exists
			podName, podNamespace := GenerateDownloaderPodName(storageSet.Name,
				&storageSet.Status.DownloaderStates[i].StorageDownloader), storageSet.Namespace
			pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: podName, Namespace: podNamespace}}
			if err := client.IgnoreNotFound(r.Client.Delete(ctx, pod)); err != nil {
				return err
			}
		}
	}
	storageSet.Status.DownloaderStates = newstates
	return nil
}

func GetStorageSetDownloaderState(
	name string, status *paiv1beta1.StorageSetStatus,
) *paiv1beta1.StorageDownloaderState {
	for i := range status.DownloaderStates {
		if status.DownloaderStates[i].Name == name {
			return &status.DownloaderStates[i]
		}
	}
	status.DownloaderStates = append(status.DownloaderStates, paiv1beta1.StorageDownloaderState{
		StorageDownloader: paiv1beta1.StorageDownloader{Name: name},
	})
	return &status.DownloaderStates[len(status.DownloaderStates)-1]
}

// nolint funlen
func (r *StorageSetReconciler) SyncDownloader(ctx context.Context,
	storageSet *paiv1beta1.StorageSet,
	downloader *paiv1beta1.StorageDownloader,
	state *paiv1beta1.StorageDownloaderState,
) error {
	podName, podNamespace := GenerateDownloaderPodName(storageSet.Name, downloader), storageSet.Namespace
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: podName, Namespace: podNamespace}}

	state.PodName = podName

	// skip if paused or downloader removed
	if tryKeys(downloader.Config, paiv1beta1.StorageDownloaderConfigPaused) == "true" {
		state.Message = "paused"
		state.PodStatus = paiv1beta1.DownloaderPhaseStopped
		// remove pod if exists
		if err := client.IgnoreNotFound(r.Client.Delete(ctx, pod)); err != nil {
			state.PodStatus = string(corev1.PodUnknown)
			return err
		}
		return nil
	}

	// job config changed, delete job and recreate
	// nolint: nestif
	if state.StartTimestamp.IsZero() || !reflect.DeepEqual(downloader.Config, state.Config) {
		if err := r.Client.Get(ctx, client.ObjectKeyFromObject(pod), pod); err != nil {
			if !apierrors.IsNotFound(err) {
				return err
			}
		} else {
			// pod is in deleting state, ignore
			if pod.DeletionTimestamp != nil {
				return nil
			}
			return client.IgnoreNotFound(r.Client.Delete(ctx, pod))
		}
		state.PodStatus = string(corev1.PodPending)
		return r.CreateDownloaderPod(ctx, storageSet, downloader, pod, state)
	}
	// update state
	if err := r.Client.Get(ctx, client.ObjectKeyFromObject(pod), pod); err != nil {
		if !apierrors.IsNotFound(err) {
			return err
		}
		// job removed by other controller, recreate
		if state.CompletionTimestamp == nil {
			state.PodStatus = string(corev1.PodPending)
			return r.CreateDownloaderPod(ctx, storageSet, downloader, pod, state)
		}
		// job not found, job already completed and cleaned up
		state.PodStatus = string(corev1.PodSucceeded)
		return nil
	}

	// check pod restart count
	restartCount := 0
	for _, status := range pod.Status.ContainerStatuses {
		restartCount += int(status.RestartCount)
	}
	state.RestartCount = int32(restartCount)
	// check restart count
	maxRetryCount, _ := strconv.ParseUint(tryKeysDef("3", downloader.Config, paiv1beta1.StorageDownloaderConfigMaxRetry), 10, 64)
	if maxRetryCount > 0 {
		if uint64(restartCount) >= maxRetryCount {
			state.PodStatus = string(corev1.PodFailed)
			state.Message = fmt.Sprintf("exceed max retry count: %d", maxRetryCount)
			if pod.Spec.ActiveDeadlineSeconds == nil {
				// set active deadline to 1 to stop pod
				patch := client.RawPatch(types.StrategicMergePatchType, []byte(`{"spec":{"activeDeadlineSeconds":1}}`))
				if err := r.Client.Patch(ctx, pod, patch); err != nil {
					logr.FromContextOrDiscard(ctx).Error(err, "failed to patch pod restart policy")
				}
			}
			return nil
		}
	}

	state.PodStatus = string(pod.Status.Phase)
	switch pod.Status.Phase {
	case corev1.PodPending:
		state.Message = "job is pending"
	case corev1.PodRunning:
		if restartCount > 0 {
			state.Message = fmt.Sprintf("error occurred, current restart count: %d", restartCount)
		} else {
			state.Message = "job is running"
		}
	case corev1.PodFailed:
		state.Message = "job failed: " + pod.Status.Message
	case corev1.PodSucceeded:
		if err := client.IgnoreNotFound(r.Client.Delete(ctx, pod)); err != nil {
			return err
		}
		if state.CompletionTimestamp == nil {
			state.CompletionTimestamp = &metav1.Time{Time: time.Now()}
		}
		state.Message = "completed"
	}
	return nil
}

// nolint funlen
func (r *StorageSetReconciler) CreateDownloaderPod(ctx context.Context,
	storageSet *paiv1beta1.StorageSet, downloader *paiv1beta1.StorageDownloader,
	pod *corev1.Pod, state *paiv1beta1.StorageDownloaderState,
) error {
	// set owner reference
	if err := ctrl.SetControllerReference(storageSet, pod, r.Client.Scheme()); err != nil {
		return err
	}
	labels := map[string]string{
		"app":                           pod.Name,
		"pai.kubegems.io/is-downloader": "true",
	}
	maps.Copy(labels, storageSet.Labels)
	pai.MergeLabelsAnnotations(pod, labels, nil)

	storagesetKind := "unknown"
	storagesetProvider := ""
	if storageSet.Labels != nil {
		storagesetKind = storageSet.Labels[pai.LabelStorageSetKind]
		storagesetProvider = storageSet.Labels[pai.LabelStorageSetProvider]
	}

	tenantname := ""
	if labels := storageSet.Labels; labels != nil {
		tenantname = storageSet.Labels[pai.LabelTenant]
	}

	workDir := tryKeysDef("/data", downloader.Config, "pwd", "workdir", "cwd")
	c := corev1.Container{
		Name:            "downloader",
		Image:           tryKeysDef(r.images.Base, downloader.Config, "image", "docker"),
		WorkingDir:      workDir,
		VolumeMounts:    []corev1.VolumeMount{{Name: "data", MountPath: workDir}},
		ImagePullPolicy: corev1.PullPolicy(tryKeysDef(string(corev1.PullIfNotPresent), downloader.Config, "pull-policy")),
		Env: []corev1.EnvVar{
			{Name: "PAI_STORAGE_SET_NAME", Value: storageSet.Name},
			{Name: "PAI_STORAGE_SET_NAMESPACE", Value: storageSet.Namespace},
			{Name: "PAI_STORAGE_SET_KIND", Value: storagesetKind},
		},
	}
	var initContainer *corev1.Container
	pvcName := storageSet.Name
	switch downloader.Kind {
	case paiv1beta1.StorageDownloaderKindDefault, "":
		if script := tryKeys(downloader.Config, "script", "shell"); script != "" {
			c.Command = []string{"/bin/sh", "-c"}
			c.Args = []string{script}
		} else {
			c.Command = strings.Fields(tryKeys(downloader.Config, "command"))
			c.Args = strings.Fields(tryKeys(downloader.Config, "args"))
		}
	case paiv1beta1.StorageDownloaderKindGit:
		if err := completedGitContainer(&c, downloader.Config, r.images.Git); err != nil {
			return err
		}
	case paiv1beta1.StorageDownloaderKindURI:
		c.Command = []string{"/bin/sh", "-c"}
		c.Args = []string{fmt.Sprintf(`wget -P %s %s`, workDir, tryKeysDef("", downloader.Config, "url", "uri", "urls"))}
	case paiv1beta1.StorageDownloaderKindHuggingFace:
		c.ImagePullPolicy = corev1.PullAlways
		if err := completeHFContainer(&c, r.images.HuggingFace, downloader.Config); err != nil {
			return err
		}
	case paiv1beta1.StorageDownloaderKindModelScope:
		// 从ModelScope中下载模型集或数据集
		c.ImagePullPolicy = corev1.PullAlways
		if err := completeModelScopeContainer(&c, r.images.ModelScope, downloader.Config); err != nil {
			return err
		}
	case paiv1beta1.StorageDownloaderKindMoha:
		// 来自魔哈
		c.ImagePullPolicy = corev1.PullAlways
		if err := completeMohaContainer(&c, r.images.HuggingFace, downloader.Config); err != nil {
			return err
		}

	case paiv1beta1.StorageDownloaderKindModelx:
		modelxurl := tryKeys(downloader.Config, "name", "url")
		// add https:// prefix if no scheme provided
		if !strings.Contains(modelxurl, "://") {
			modelxurl = "https://" + modelxurl
		}
		if token := tryKeys(downloader.Config, "token"); token != "" {
			modelxurl = fmt.Sprintf("%s?token=%s", modelxurl, token)
		}
		c.Image = tryKeysDef(r.images.Modelx, downloader.Config, "image", "docker")
		c.Command = []string{
			tryKeysDef("modelx", downloader.Config, "command", "cmd", "shell"),
		}
		c.Args = []string{tryKeysDef("pull", downloader.Config, "action"), modelxurl, "."}
	case paiv1beta1.StorageDownloaderKindPythonEnv: // init workspace python env job
		workDir = "/datas/conda"
		c.WorkingDir = workDir
		c.VolumeMounts = []corev1.VolumeMount{
			{Name: "data", MountPath: workDir},
		}
		c.Image = tryKeysDef(r.images.PythonEnv, downloader.Config, "image")
		var reqCmd string
		reqs := tryKeys(downloader.Config, "requir", "requires") // tensorflow==2.3.1;fastapi==0.63.0
		for _, i := range strings.Split(reqs, ";") {
			reqCmd += (i + "\n")
		}

		initCommand := fmt.Sprintf("echo '%s' > requirements.txt", reqCmd)
		reset := tryKeys(downloader.Config, "reset")
		if reset == "true" {
			initCommand = fmt.Sprintf("rm -rf %s/* && echo '%s' > requirements.txt", workDir, reqCmd)
		}
		initContainer = &corev1.Container{
			Name:            "init-downloader",
			Image:           r.images.Base,
			Command:         []string{"/bin/sh", "-c"},
			Args:            []string{initCommand},
			WorkingDir:      workDir,
			VolumeMounts:    []corev1.VolumeMount{{Name: "data", MountPath: workDir}},
			ImagePullPolicy: corev1.PullPolicy(tryKeysDef(string(corev1.PullIfNotPresent), downloader.Config, "pull-policy")),
		}

		c.Command = []string{"/bin/bash", "-c"}
		pythonVersion := tryKeys(downloader.Config, "version", "versions")
		pipServer := tryKeys(downloader.Config, "pip-server")
		if pipServer == "" {
			pipServer = "https://mirrors.aliyun.com/pypi/simple/"
		}
		var source string
		condaresource := tryKeys(downloader.Config, "conda", "condas")
		for _, i := range strings.Split(condaresource, ";") {
			source += fmt.Sprintf("%s ", i)
		}
		command := fmt.Sprintf("/datas/conda.sh %s %s %s requirements.txt %s", workDir, pythonVersion, pipServer, source)
		c.Args = []string{command}
	case paiv1beta1.StorageDownloaderKindCopyData: // copy data job
		c.Image = tryKeysDef(r.images.CopyData, downloader.Config, "image")
		srcAccessKey := tryKeys(storageSet.Status.State.Status, StorageSetStatusKeyReadWriteAccessKey)
		srcSecretKey := tryKeys(storageSet.Status.State.Status, StorageSetStatusKeyReadWriteSecretKey)
		srcEndpoint := tryKeys(storageSet.Status.State.Status, StorageSetStatusKeyS3Endpoint)
		srcBucket := storageSet.Name
		srcAlias, err := generateCopyObjectAlias(srcAccessKey, srcSecretKey, srcEndpoint)
		if err != nil {
			return err
		}
		destEndpoint, destBucket := parseVirtualHostStyleToPathStyle(tryKeys(downloader.Config, "endpoint"), tryKeys(downloader.Config, "bucket"))
		destAccessKey := tryKeys(downloader.Config, "accessKey")
		destSecretKey := tryKeys(downloader.Config, "secretKey")
		overwrite := tryKeys(downloader.Config, "overwrite")
		destAlias, err := generateCopyObjectAlias(destAccessKey, destSecretKey, destEndpoint)
		if err != nil {
			return err
		}
		c.Env = append(c.Env, []corev1.EnvVar{
			{Name: "MC_ALIAS_SRC", Value: srcAlias},
			{Name: "MC_ALIAS_TGT", Value: destAlias},
		}...)
		c.Command = []string{"/bin/sh", "-c"}
		command := fmt.Sprintf(`mc mirror  pai-src/%s pai-tgt/%s --json`, srcBucket, destBucket)
		if overwrite == "true" {
			command = fmt.Sprintf(`mc mirror --overwrite pai-src/%s pai-tgt/%s --json`, srcBucket, destBucket)
		}
		c.Args = []string{command}

	case paiv1beta1.StorageDownloaderKindModelPub: // model publish job
		c.Image = tryKeysDef(r.images.Git, downloader.Config, "image", "docker")
		c.Command = []string{"tail", "-f", "/dev/null"}

	case paiv1beta1.StorageDownloaderKindModelPubTask:
		// 一键发布任务
		if err := completedModulePubContainer(&c, downloader.Config, r.images.ModulePubTask); err != nil {
			return err
		}
	case paiv1beta1.StorageDownloaderKindGeneralization:
		c.Image = tryKeysDef(r.images.Generalization, downloader.Config, "image", "docker")
		for k, v := range downloader.Config {
			c.Args = append(c.Args, fmt.Sprintf("--%s=%s", k, v))
		}
	case paiv1beta1.StorageDownloaderKindWarmUp: // warm up data
		if storagesetProvider == "cephfs" {
			return fmt.Errorf("cephfs not support warmup")
		}
		c.Command = []string{"/bin/sh", "-c"}
		warmUpDir := tryKeys(downloader.Config, "dir", "dirs")
		command := fmt.Sprintf(`/usr/local/bin/juicefs warmup %s`, warmUpDir)
		c.Args = []string{command}

	case paiv1beta1.StorageDownloaderKindClone: // clone data
		/*
			这里使用cephfs的克隆功能，基于pvc克隆
		*/
		originStorageName := tryKeys(downloader.Config, "origin")
		currentStorageName := tryKeysDef(storageSet.Name, downloader.Config, "current")
		tenantName := tryKeysDef(tenantname, downloader.Config, "tenant")
		mountPodNamespace := tryKeysDef("juicefs-system", downloader.Config, "mountpod-namespace")
		if storagesetProvider == "cephfs" {
			// 获取原始的pvc
			originPvc := &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Name: originStorageName, Namespace: storageSet.Namespace}}
			if err := r.Client.Get(ctx, client.ObjectKeyFromObject(originPvc), originPvc); err != nil {
				return err
			}
			capacity := originPvc.Spec.Resources.Requests.Storage()
			// cephfs的克隆就是创建pvc，如上的pvc
			pvc := &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Name: currentStorageName, Namespace: storageSet.Namespace}}
			_, err := controllerutil.CreateOrUpdate(ctx, r.Client, pvc, func() error {
				// merge labels and annotations
				pai.MergeLabelsAnnotations(pvc, storageSet.Labels, storageSet.Annotations)
				// // 不需要设置owner reference
				// if err := controllerutil.SetControllerReference(storageSet, pvc, r.Client.Scheme()); err != nil {
				// 	return err
				// }
				pvc.Spec.DataSource = &corev1.TypedLocalObjectReference{
					Kind: "PersistentVolumeClaim",
					Name: originPvc.Name,
				}
				pvc.Spec.StorageClassName = ptr.To(StorageCephFSStorageClassName)
				pvc.Spec.AccessModes = []corev1.PersistentVolumeAccessMode{corev1.ReadWriteMany}
				pvc.Spec.Resources.Requests = corev1.ResourceList{
					corev1.ResourceStorage: *capacity,
				}
				return nil
			})
			state.Name, state.Kind, state.Config = downloader.Name, downloader.Kind, downloader.Config
			state.StartTimestamp, state.CompletionTimestamp = &metav1.Time{Time: time.Now()}, nil
			return err
		} else {
			pvcName = originStorageName // 挂载原pvc，避免创建子目录
			c.Command = []string{
				"/app/clone",
				"--origin=" + originStorageName,
				"--current=" + currentStorageName,
				"--mountpod-namespace=" + mountPodNamespace,
				"--tenant=" + tenantName,
			}
		}
	}
	pod.Spec = corev1.PodSpec{
		RestartPolicy:      corev1.RestartPolicyOnFailure,
		ServiceAccountName: StorageSetDownloaderServiceAccount,
		Containers:         []corev1.Container{c},
		Volumes: []corev1.Volume{
			{
				Name: "data",
				VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
					ClaimName: pvcName, // use storage set name as pvc name
				}},
			},
		},
		// set downloader pod to non root user to avoid permission issues
		// if downloader run as root user, the users in the mounted pvc could not access the data if it's not root user
		SecurityContext: &corev1.PodSecurityContext{
			RunAsUser:  ptr.To(int64(1000)),
			RunAsGroup: ptr.To(int64(1000)),
			FSGroup:    ptr.To(int64(1000)),
		},
	}
	if initContainer != nil {
		pod.Spec.InitContainers = []corev1.Container{*initContainer}
	}

	if err := client.IgnoreAlreadyExists(r.Client.Create(ctx, pod)); err != nil {
		return err
	}
	state.Name, state.Kind, state.Config = downloader.Name, downloader.Kind, downloader.Config
	state.StartTimestamp, state.CompletionTimestamp = &metav1.Time{Time: time.Now()}, nil
	return nil
}

// 配合mc的feature/mirror镜像
// https://minio:minio1#23@localhost:9000
func generateCopyObjectAlias(ak, sk, endpoint string) (string, error) {
	u, e := url.Parse(endpoint)
	if e != nil {
		return "", e
	}
	return fmt.Sprintf("%s://%s:%s@%s", u.Scheme, ak, sk, u.Host), nil
}

func GenerateDownloaderPodName(ssname string, downloader *paiv1beta1.StorageDownloader) string {
	kind := strings.ToLower(string(downloader.Kind))
	fullname := fmt.Sprintf("dl-%s-%s", ssname, kind)
	if name := strings.ToLower(downloader.Name); name != "" {
		fullname += "-" + name
	}
	return EncodeToK8sName(fullname)
}

func completedModulePubContainer(c *corev1.Container, config map[string]string, image string) error {
	if err := completedGitContainer(c, config, image); err != nil {
		return err
	}
	if tryKeys(config, "username", "user") == "" {
		return fmt.Errorf("username not provided")
	}
	force := tryKeys(config, "force_push", "force")
	c.Args = append(c.Args, force)
	commit := tryKeys(config, "commit_info", "commit")
	if commit == "" {
		commit = "Initial commit"
	}
	c.Args = append(c.Args, commit)
	return nil
}

func completedGitContainer(c *corev1.Container, config map[string]string, gitimage string) error {
	giturl := tryKeys(config, "url", "addr")
	if giturl == "" {
		return fmt.Errorf("git url not provided")
	}
	gitu, err := url.Parse(giturl)
	if err != nil {
		return fmt.Errorf("invalid git url: %s", err)
	}
	switch gitu.Scheme {
	case "http", "https":
		username, password := tryKeys(config, "username", "user"), tryKeys(config, "password", "token")
		gitu.User = url.UserPassword(username, password)
	case "ssh", "git+ssh", "":
		sshkey := tryKeys(config, "ssh-key")
		_ = sshkey
		return fmt.Errorf("ssh not supported yet")
	}
	branch := tryKeys(config, "branch", "ref", "tag")
	dest := tryKeysDef(".", config, "dest", "dir")            // clone to current directory by default
	c.Image = tryKeysDef(gitimage, config, "image", "docker") // allow override git image
	c.Args = []string{
		gitu.String(), // git url
		branch,        // branch
		dest,          // dest
	}
	return nil
}

func completeModelScopeContainer(c *corev1.Container, image string, config map[string]string) error {
	giturl := tryKeysDef("https://www.modelscope.cn", config, "url", "addr")
	typ := tryKeysDef("model", config, "type", "repo-type")
	switch typ {
	case pai.LabelStorageSetKindDataSet:
		giturl += "/datasets"
	}
	giturl += "/" + tryKeys(config, "name", "repo")
	realurl := giturl + ".git"
	gitu, err := url.Parse(realurl)
	if err != nil {
		return fmt.Errorf("invalid git url: %s", err)
	}
	if tryKeys(config, "password", "token") != "" {
		gitu.User = url.UserPassword(tryKeys(config, "username", "user"), tryKeys(config, "password", "token"))
	}
	c.Image = tryKeysDef(image, config, "image", "docker")
	c.Args = []string{gitu.String()}
	c.Env = append(c.Env, corev1.EnvVar{
		Name: "MODELSCOPE_CACHE", Value: "./.modelscope-cache",
	},
		corev1.EnvVar{
			Name: "MODELSCOPE_CREDENTIALS_PATH", Value: "./.modelscope-credentials",
		},
	)
	return nil
}

func completeHFContainer(c *corev1.Container, hfimage string, config map[string]string) error {
	giturl := tryKeysDef("https://huggingface.co", config, "url", "addr")
	typ := tryKeysDef("model", config, "type", "repo-type")
	switch typ {
	case pai.LabelStorageSetKindDataSet:
		giturl += "/datasets"
	}
	giturl += "/" + tryKeys(config, "name", "repo")
	gitu, err := url.Parse(giturl)
	if err != nil {
		return fmt.Errorf("invalid git url: %s", err)
	}
	gitu.User = url.UserPassword(tryKeys(config, "username", "user"), tryKeys(config, "password", "token"))
	c.Image = tryKeysDef(hfimage, config, "image", "docker")
	c.Args = []string{gitu.String()}
	c.Env = append(c.Env, corev1.EnvVar{
		Name: "HF_HOME", Value: "./.huggingface-home",
	})
	return nil
}

func completeMohaContainer(c *corev1.Container, haimage string, config map[string]string) error {
	giturl := tryKeysDef("https://moha.xiaoshiai.cn", config, "url", "addr")
	var mohaType string
	typ := tryKeysDef("model", config, "type", "repo-type")
	switch typ {
	case pai.LabelStorageSetKindModelSet:
		mohaType = "/models"
	case pai.LabelStorageSetKindDataSet:
		mohaType = "/datasets"
	}
	names := strings.SplitN(tryKeys(config, "name", "repo"), "/", 2)
	if len(names) < 2 {
		return fmt.Errorf("invalid model/dataset name %s", tryKeys(config, "name", "repo"))
	}
	repoOri, repoName := names[0], names[1]
	repoName += ".git"
	realUrl, err := url.JoinPath(giturl, repoOri, mohaType, repoName)
	if err != nil {
		return err
	}
	gitu, err := url.Parse(realUrl)
	if err != nil {
		return fmt.Errorf("invalid git url: %s", err)
	}
	// gitu.User = url.UserPassword(tryKeys(config, "username", "user"), tryKeys(config, "password", "token"))
	c.Image = tryKeysDef(haimage, config, "image", "docker")
	c.Args = []string{gitu.String()}
	return nil
}

func parseVirtualHostStyleToPathStyle(endpoint, bucket string) (string, string) {
	if !strings.HasPrefix(endpoint, "http") {
		endpoint = "http://" + endpoint
	}
	parsedURL, err := url.Parse(endpoint)
	if err != nil {
		return endpoint, bucket
	}
	hostParts := strings.Split(parsedURL.Host, ".")
	if len(hostParts) > 2 && hostParts[0] == bucket {
		// host style,need parse to path style
		return fmt.Sprintf("%s://%s", parsedURL.Scheme, strings.Join(hostParts[1:], ".")), bucket
	}
	return endpoint, bucket
}
