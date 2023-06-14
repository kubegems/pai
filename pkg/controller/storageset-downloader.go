package controller

import (
	"context"
	"fmt"
	"reflect"
	"strings"

	"golang.org/x/exp/maps"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"kubegems.io/pai/pkg/apis/pai"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
)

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

func (r *StorageSetReconciler) SyncDownloaders(ctx context.Context, storageSet *paiv1beta1.StorageSet) error {
	for i := range storageSet.Spec.Downloaders {
		downloader := &storageSet.Spec.Downloaders[i]
		state := r.getState(downloader.Name, &storageSet.Status)

		if err := r.SyncDownloader(ctx, storageSet, downloader, state); err != nil {
			state.Message = err.Error()
			return err
		}
	}
	return nil
}

func (r *StorageSetReconciler) getState(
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

func (r *StorageSetReconciler) SyncDownloader(ctx context.Context,
	storageSet *paiv1beta1.StorageSet,
	downloader *paiv1beta1.StorageDownloader,
	state *paiv1beta1.StorageDownloaderState,
) error {
	podName, podNamespace := GenerateDownloaderPodName(storageSet.Name, downloader), storageSet.Namespace

	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: podName, Namespace: podNamespace}}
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
		state.CompletionTimestamp = nowPointer()
		state.Message = "completed"
		return nil
	}
	return nil
}

func nowPointer() *metav1.Time {
	now := metav1.Now()
	return &now
}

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

	image := tryKeysDef(r.images.Base, downloader.Config, "image", "docker")
	workDir := tryKeysDef("/data", downloader.Config, "pwd", "workdir", "cwd")

	c := corev1.Container{
		Name:         "downloader",
		Command:      []string{"sh", "-c"},
		Image:        image,
		WorkingDir:   workDir,
		VolumeMounts: []corev1.VolumeMount{{Name: "data", MountPath: workDir}},
	}

	switch downloader.Kind {
	case paiv1beta1.StorageDownloaderKindDefault:
		c.Args = []string{tryKeysDef("true", downloader.Config, "command", "script", "shell")}
	case paiv1beta1.StorageDownloaderKindURI:
		c.Args = []string{fmt.Sprintf(`wget -P %s %s`, workDir, tryKeysDef("", downloader.Config, "url", "uri", "urls"))}
	case paiv1beta1.StorageDownloaderKindHuggingFace:
		c.Image = tryKeysDef(r.images.HuggingFace, downloader.Config, "image", "docker")
		repoType := tryKeysDef("dataset", downloader.Config, "type", "repo-type")
		name := tryKeysDef("", downloader.Config, "name")
		c.Command = nil
		c.Args = []string{"-t", repoType, name}
	default:
		return fmt.Errorf("unknown downloader kind: %s", downloader.Kind)
	}
	pod.Spec = corev1.PodSpec{
		RestartPolicy: corev1.RestartPolicyOnFailure,
		Containers:    []corev1.Container{c},
		Volumes: []corev1.Volume{
			{
				Name: "data",
				VolumeSource: corev1.VolumeSource{
					PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
						ClaimName: storageSet.Name, // use storage set name as pvc name
					},
				},
			},
		},
	}
	if err := client.IgnoreAlreadyExists(r.Client.Create(ctx, pod)); err != nil {
		return err
	}
	state.Name = downloader.Name
	state.Kind = downloader.Kind
	state.Config = downloader.Config
	state.StartTimestamp = nowPointer()
	state.CompletionTimestamp = nil
	return nil
}

func GenerateDownloaderPodName(ssname string, downloader *paiv1beta1.StorageDownloader) string {
	kind := strings.ToLower(string(downloader.Kind))
	return fmt.Sprintf("dl-%s-%s-%s", ssname, kind, downloader.Name)
}

func (r *StorageSetReconciler) ScriptDownloader(ctx context.Context,
	downloader *paiv1beta1.StorageDownloader, c *corev1.Container,
) {
}
