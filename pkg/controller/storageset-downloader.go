package controller

import (
	"context"
	"fmt"
	"reflect"

	"golang.org/x/exp/maps"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/pointer"
	"kubegems.io/pai/pkg/apis/pai"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
)

func (r *StorageSetReconciler) UpdateByJobStatucChanges() predicate.Predicate {
	return predicate.Funcs{
		UpdateFunc: func(e event.UpdateEvent) bool {
			cur, ok := e.ObjectNew.(*batchv1.Job)
			if !ok {
				return false
			}
			if cur.DeletionTimestamp != nil {
				return false
			}
			// only care about the job reach a terminal state
			// or cause (client cache not refreshed) storageset reconciler (re)create same job at a short time
			if cur.Status.Succeeded > 0 || cur.Status.Failed > 0 || !cur.Status.CompletionTime.IsZero() {
				return true
			}
			return false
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
	jobName, jobNamespace := GenerateDownloaderJobName(storageSet.Name, downloader), storageSet.Namespace

	job := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: jobName, Namespace: jobNamespace}}
	// job config changed, delete job and recreate
	// nolint: nestif
	if state.StartTimestamp.IsZero() || !reflect.DeepEqual(downloader.Config, state.Config) {
		if err := r.Client.Get(ctx, client.ObjectKeyFromObject(job), job); err != nil {
			if !apierrors.IsNotFound(err) {
				return err
			}
		} else {
			// job is in deleting state, ignore
			if job.DeletionTimestamp != nil {
				return nil
			}
			return client.IgnoreNotFound(r.Client.Delete(ctx, job))
		}
		return r.CreateDownloaderJob(ctx, storageSet, downloader, job, state)
	}
	// update state
	if err := r.Client.Get(ctx, client.ObjectKeyFromObject(job), job); err != nil {
		if !apierrors.IsNotFound(err) {
			return err
		}
		// job removed by other controller, recreate
		if state.CompletionTimestamp == nil {
			return r.CreateDownloaderJob(ctx, storageSet, downloader, job, state)
		}
		// job not found, job already completed and cleaned up
		return nil
	}
	if comtim := job.Status.CompletionTime; comtim != nil {
		// delete job
		if err := client.IgnoreNotFound(r.Client.Delete(ctx, job)); err != nil {
			return err
		}
		state.CompletionTimestamp = nowPointer()
		state.Message = "completed"
		return nil
	}
	// job not completed, update state
	if job.Status.Failed > 0 {
		state.Message = fmt.Sprintf("job has %d failed pods", job.Status.Failed)
		return nil
	}
	if job.Status.Active > 0 {
		state.Message = fmt.Sprintf("job still running %d pods", job.Status.Active)
		return nil
	}
	state.Message = "job is pending"
	return nil
}

func nowPointer() *metav1.Time {
	now := metav1.Now()
	return &now
}

func (r *StorageSetReconciler) CreateDownloaderJob(ctx context.Context,
	storageSet *paiv1beta1.StorageSet, downloader *paiv1beta1.StorageDownloader,
	job *batchv1.Job, state *paiv1beta1.StorageDownloaderState,
) error {
	// set owner reference
	if err := ctrl.SetControllerReference(storageSet, job, r.Client.Scheme()); err != nil {
		return err
	}
	labels := map[string]string{
		"app":                           job.Name,
		"pai.kubegems.io/is-downloader": "true",
	}
	maps.Copy(labels, storageSet.Labels)

	annotations := map[string]string{
		// https://kubernetes.io/docs/concepts/workloads/controllers/job/#job-tracking-with-finalizers
		"batch.kubernetes.io/job-tracking": "true",
	}
	pai.MergeLabelsAnnotations(job, labels, annotations)

	image := tryKeysDef("busybox", downloader.Config, "image", "docker")
	workDir := tryKeysDef("/data", downloader.Config, "pwd", "workdir", "cwd")
	script := tryKeysDef("true", downloader.Config, "command", "script", "shell")
	job.Spec = batchv1.JobSpec{
		TTLSecondsAfterFinished: pointer.Int32Ptr(0),
		Template: corev1.PodTemplateSpec{
			ObjectMeta: metav1.ObjectMeta{Labels: labels},
			Spec: corev1.PodSpec{
				RestartPolicy: corev1.RestartPolicyOnFailure,
				Containers: []corev1.Container{
					{
						Name:         "downloader",
						Command:      []string{"sh", "-c", script},
						Image:        image,
						WorkingDir:   workDir,
						VolumeMounts: []corev1.VolumeMount{{Name: "data", MountPath: workDir}},
					},
				},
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
			},
		},
	}
	if err := client.IgnoreAlreadyExists(r.Client.Create(ctx, job)); err != nil {
		return err
	}
	state.Name = downloader.Name
	state.Kind = downloader.Kind
	state.Config = downloader.Config
	state.StartTimestamp = nowPointer()
	state.CompletionTimestamp = nil
	return nil
}

func GenerateDownloaderJobName(ssname string, downloader *paiv1beta1.StorageDownloader) string {
	return fmt.Sprintf("dl-%s-%s", ssname, downloader.Name)
}
