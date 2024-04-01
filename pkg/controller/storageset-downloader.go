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
	"strings"
	"time"

	"golang.org/x/exp/maps"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"kubegems.io/pai/pkg/apis/pai"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
)

// same with controller's service account
const StorageSetDownloaderServiceAccount = "kubegems-pai-controller"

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
			// only care about the job reach a terminal state
			// or cause (client cache not refreshed) storageset reconciler (re)create same job at a short time
			return pod.Status.Phase == corev1.PodSucceeded || pod.Status.Phase == corev1.PodFailed
		},
	}
}

func createTmpPod(ctx context.Context, cli client.Client, ss *paiv1beta1.StorageSet, ns, originPvc string) (*corev1.Pod, string, error) {
	pvc := &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Name: originPvc, Namespace: ns}}
	if err := cli.Get(context.TODO(), client.ObjectKeyFromObject(pvc), pvc); err != nil {
		return nil, "", err
	}
	pv := pvc.Spec.VolumeName
	podName, podNamespace := fmt.Sprintf("juicefs-clone-%s-tmp", pv), ns
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: podName, Namespace: podNamespace}}
	err := cli.Get(ctx, client.ObjectKeyFromObject(pod), pod)
	if err == nil {
		return nil, "", fmt.Errorf("pod %s exist", pv)
	}
	//create
	if err = ctrl.SetControllerReference(ss, pod, cli.Scheme()); err != nil {
		return nil, "", err
	}
	workDir := "/data"
	c := corev1.Container{
		Name:            "clone",
		Image:           tryKeysDef("library/busybox:latest", nil),
		WorkingDir:      workDir,
		VolumeMounts:    []corev1.VolumeMount{{Name: "data", MountPath: workDir}},
		ImagePullPolicy: corev1.PullPolicy(tryKeysDef(string(corev1.PullIfNotPresent), nil)),
		Command:         []string{"tail", "-f", "/dev/null"},
	}
	pod.Spec = corev1.PodSpec{
		RestartPolicy:      corev1.RestartPolicyOnFailure,
		ServiceAccountName: StorageSetDownloaderServiceAccount,
		Containers:         []corev1.Container{c},
		Volumes: []corev1.Volume{
			{
				Name: "data",
				VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
					ClaimName: originPvc,
				}},
			},
		},
	}
	if err := client.IgnoreAlreadyExists(cli.Create(ctx, pod)); err != nil {
		return nil, "", err
	}
	return pod, pv, nil
}

func executeJuicefsClone(ctx context.Context, rawCli *kubernetes.Clientset, cli client.Client, ss *paiv1beta1.StorageSet, ns, origin, current string) error {

	//1.使用临时pod绑定origin pvc，让juicefs csi启动mount pod
	tmpPod, pvName, err := createTmpPod(ctx, cli, ss, ns, origin)
	if err != nil {
		return err
	}
	index := 0
	for {
		key := fmt.Sprintf("juicefs-mountpod-%s", pvName)
		value, ok := tmpPod.Annotations[key]
		if !ok {
			time.Sleep(time.Second)
			index++
			continue
		}

	}

	//2.找到origin pvc的mount pod
	//3.在临时pod里面的annotations有juicefs-mountpod-pvc-d5760719-4bd1-4b6b-8805-77c4920a382b: juicefs-system/juicefs-node-04-pvc-d5760719-4bd1-4b6b-8805-77c4920a382b-svmmem
	// 就能找到mount pod
	//4.juicefs clone /jfs/pvc-b706fd1b-8716-4b82-85be-d25aa8b72197-zndhkm/dataset-default-test-demo /jfs/pvc-b706fd1b-8716-4b82-85be-d25aa8b72197-zndhkm/dataset-default-zkkb

	/*
		//listMountPodOf
		   k8sCli, err := kubernetes.NewForConfig(config)
		   	if err != nil {
		   		return "", "", err
		   	}
		   	cmd := []string{
		   		"sh",
		   		"-c",
		   		command,
		   	}
		   	const tty = false
		   	req := k8sCli.CoreV1().RESTClient().Post().
		   		Resource("pods").
		   		Name(podName).
		   		Namespace(namespace).SubResource("exec").Param("container", containerName)
		   	req.VersionedParams(
		   		&v1.PodExecOptions{
		   			Command: cmd,
		   			Stdin:   false,
		   			Stdout:  true,
		   			Stderr:  true,
		   			TTY:     tty,
		   		},
		   		scheme.ParameterCodec,
		   	)

		   	var stdout, stderr bytes.Buffer
		   	exec, err := remotecommand.NewSPDYExecutor(config, "POST", req.URL())
		   	if err != nil {
		   		return "", "", err
		   	}
		   	err = exec.Stream(remotecommand.StreamOptions{
		   		Stdin:  nil,
		   		Stdout: &stdout,
		   		Stderr: &stderr,
		   	})
		   	if err != nil {
		   		return "", "", err
		   	}
		   	return strings.TrimSpace(stdout.String()), strings.TrimSpace(stderr.String()), err
	*/

	return nil
}

func (r *StorageSetReconciler) SyncDownloaders(ctx context.Context, storageSet *paiv1beta1.StorageSet) error {
	//原始storageset名称
	cloneOrigin := tryKeys(storageSet.Labels, pai.LabelClone)
	if cloneOrigin != "" {
		//todo
		originPvcName := cloneOrigin
		currentPvcName := storageSet.Name
		return executeJuicefsClone(ctx, r.Client, r.rawClient, storageSet, originPvcName, currentPvcName)
	}

	exists := make(map[string]bool)
	for i := range storageSet.Spec.Downloaders {
		exists[storageSet.Spec.Downloaders[i].Name] = true
		downloader := &storageSet.Spec.Downloaders[i]
		state := GetStorageSetDownloaderState(downloader.Name, &storageSet.Status)

		if err := r.SyncDownloader(ctx, storageSet, downloader, state); err != nil {
			state.Message = err.Error()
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
		now := metav1.Now()
		if state.StartTimestamp.IsZero() {
			state.StartTimestamp = &now
		}
		// remove pod if exists
		if err := client.IgnoreNotFound(r.Client.Delete(ctx, pod)); err != nil {
			return err
		}
		if state.CompletionTimestamp == nil {
			state.CompletionTimestamp = &now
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
		return r.CreateDownloaderPod(ctx, storageSet, downloader, pod, state)
	}
	// update state
	if err := r.Client.Get(ctx, client.ObjectKeyFromObject(pod), pod); err != nil {
		if !apierrors.IsNotFound(err) {
			return err
		}
		// job removed by other controller, recreate
		if state.CompletionTimestamp == nil {
			return r.CreateDownloaderPod(ctx, storageSet, downloader, pod, state)
		}
		// job not found, job already completed and cleaned up
		return nil
	}
	switch pod.Status.Phase {
	case corev1.PodPending:
		state.Message = "job is pending"
	case corev1.PodRunning:
		state.Message = "job is running"
	case corev1.PodFailed:
		state.Message = "job failed: " + pod.Status.Message
	case corev1.PodSucceeded:
		if err := client.IgnoreNotFound(r.Client.Delete(ctx, pod)); err != nil {
			return err
		}
		state.CompletionTimestamp, state.Message = &metav1.Time{Time: time.Now()}, "completed"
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
	if storageSet.Labels != nil {
		storagesetKind = storageSet.Labels[pai.LabelStorageSetKind]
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
		if err := completeHFContainer(&c, r.images.HuggingFace, downloader.Config); err != nil {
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
	case paiv1beta1.StorageDownloaderKindPythonEnv: //init workspace python env job
		var reqCmd string
		reqs := tryKeys(downloader.Config, "requir", "requires") //tensorflow==2.3.1;fastapi==0.63.0
		for _, i := range strings.Split(reqs, ";") {
			reqCmd += (i + " ")
		}
		c.Command = []string{"/bin/bash", "-c"}
		//pip config set global.index-url https://mirrors.aliyun.com/pypi/simple/
		// base image is anaconda/anaconda3
		pythonVersion := tryKeys(downloader.Config, "version", "versions")
		pipServer := tryKeys(downloader.Config, "pip-server")
		if pipServer == "" {
			pipServer = "https://mirrors.aliyun.com/pypi/simple/"
		}
		cmdLine := fmt.Sprintf(`conda create --prefix=%s --yes python=%s`,
			workDir, pythonVersion)
		if tryKeys(downloader.Config, "reset") == "true" {
			cmdLine = fmt.Sprintf(`rm -rf /data/* && conda create --prefix=%s --yes python=%s`,
				workDir, pythonVersion)
		}
		sourceCmd := fmt.Sprintf(`source activate %s && pip config set global.index-url %s && pip install %s`,
			workDir, pipServer, reqCmd)

		c.Args = []string{fmt.Sprintf("%s && %s", cmdLine, sourceCmd)}
	case paiv1beta1.StorageDownloaderKindCopyData: //copy data job
		srcAccessKey := tryKeys(storageSet.Status.State.Status, StorageSetStatusKeyReadWriteAccessKey)
		srcSecretKey := tryKeys(storageSet.Status.State.Status, StorageSetStatusKeyReadWriteSecretKey)
		srcEndpoint := tryKeys(storageSet.Status.State.Status, StorageSetStatusKeyS3Endpoint)
		srcBucket := storageSet.Name
		srcAlias, err := generateCopyObjectAlias(srcAccessKey, srcSecretKey, srcEndpoint)
		if err != nil {
			return err
		}
		//TODO - 暂时不支持virtual host style方式，后续完善
		destAccessKey := tryKeys(downloader.Config, "accessKey")
		destSecretKey := tryKeys(downloader.Config, "secretKey")
		destEndpoint := tryKeys(downloader.Config, "endpoint")
		destBucket := tryKeys(downloader.Config, "bucket")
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

	case paiv1beta1.StorageDownloaderKindModelPub: //model publish job
		c.Command = []string{"tail", "-f", "/dev/null"}

	case paiv1beta1.StorageDownloaderKindWarmUp: //warm up data
		c.Command = []string{"sh", "-c"}
		warmUpDir := tryKeys(downloader.Config, "dir", "dirs")
		command := fmt.Sprintf(`/usr/local/bin/juicefs warmup %s`, warmUpDir)
		c.Args = []string{command}
	}
	//juicefs clone /jfs/pvc-b706fd1b-8716-4b82-85be-d25aa8b72197-zndhkm/dataset-default-test-demo /jfs/pvc-b706fd1b-8716-4b82-85be-d25aa8b72197-zndhkm/dataset-default-zkkb
	//创建新的
	pod.Spec = corev1.PodSpec{
		RestartPolicy:      corev1.RestartPolicyOnFailure,
		ServiceAccountName: StorageSetDownloaderServiceAccount,
		Containers:         []corev1.Container{c},
		Volumes: []corev1.Volume{
			{
				Name: "data",
				VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
					ClaimName: storageSet.Name, // use storage set name as pvc name
				}},
			},
		},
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

func completeHFContainer(c *corev1.Container, hfimage string, config map[string]string) error {
	c.Image = tryKeysDef(hfimage, config, "image", "docker")
	typ := tryKeysDef("model", config, "type", "repo-type")
	switch typ {
	case pai.LabelStorageSetKindModelSet:
		typ = "model"
	case pai.LabelStorageSetKindDataSet:
		typ = "dataset"
	}
	args := []string{"--type", typ}
	if token := tryKeys(config, "token"); token != "" {
		args = append(args, "--token", token)
	}
	args = append(args, tryKeys(config, "name", "repo"))
	c.Args = args
	return nil
}

/*
#anaconda3 Dockerfile
FROM ubuntu:20.04
RUN apt-get update && \
    apt-get install -y wget bzip2 gcc make&& \
    rm -rf /var/lib/apt/lists/*
RUN wget https://repo.anaconda.com/miniconda/Miniconda3-latest-Linux-x86_64.sh -O /tmp/miniconda.sh && \
    bash /tmp/miniconda.sh -bfp /usr/local && rm -rf /tmp/miniconda.sh
ENV PATH=/usr/local/miniconda3/bin:$PATH
RUN conda config --add default_channels https://mirrors.tuna.tsinghua.edu.cn/anaconda/pkgs/main
RUN conda config --add default_channels https://mirrors.tuna.tsinghua.edu.cn/anaconda/pkgs/free
RUN conda config --add default_channels https://mirrors.tuna.tsinghua.edu.cn/anaconda/pkgs/r
RUN conda config --set show_channel_urls yes
CMD [/bin/bash]

docker buildx build --platform linux/amd64 -t anaconda/anaconda3:latest . -f Dockerfile --load
docker run -it anaconda/anaconda3:latest /bin/bash
*/
