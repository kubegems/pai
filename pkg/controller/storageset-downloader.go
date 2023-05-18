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
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/source"
)

type StorageSetDownloaderReconciler struct {
	Client client.Client
}

func (r *StorageSetDownloaderReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		// watch StorageSet changes but only patch status
		For(&paiv1beta1.StorageSet{}).
		Watches(&source.Kind{Type: &batchv1.Job{}},
			&handler.EnqueueRequestForOwner{OwnerType: &paiv1beta1.StorageSet{}, IsController: true}).
		Complete(r)
}

func (r *StorageSetDownloaderReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := ctrl.LoggerFrom(ctx)

	log.Info("Reconciling StorageSetDownloader", "name", req.NamespacedName)
	defer log.Info("Reconcile StorageSetDownloader done", "name", req.NamespacedName)

	storageSet := &paiv1beta1.StorageSet{}
	if err := r.Client.Get(ctx, req.NamespacedName, storageSet); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	if storageSet.DeletionTimestamp != nil {
		return ctrl.Result{}, nil
	}
	if len(storageSet.Spec.Downloaders) == 0 {
		return ctrl.Result{}, nil
	}
	original := storageSet.DeepCopy()
	err := r.SyncDownloaders(ctx, storageSet)
	// patch status
	if err := r.Client.Status().Patch(ctx, storageSet, client.MergeFrom(original)); err != nil {
		log.Error(err, "failed to patch status")
	}
	return ctrl.Result{}, err
}

func (r *StorageSetDownloaderReconciler) SyncDownloaders(ctx context.Context, storageSet *paiv1beta1.StorageSet) error {
	if storageSet.Spec.Kind != paiv1beta1.StorageProviderKindPersistentVolumeClaim {
		return nil
	}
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

func (r *StorageSetDownloaderReconciler) getState(
	name string, status *paiv1beta1.StorageSetStatus,
) *paiv1beta1.StorageDownloaderState {
	for i := range status.DownloaderStates {
		if status.DownloaderStates[i].Name == name {
			return &status.DownloaderStates[i]
		}
	}
	status.DownloaderStates = append(status.DownloaderStates, paiv1beta1.StorageDownloaderState{Name: name})
	return &status.DownloaderStates[len(status.DownloaderStates)-1]
}

func (r *StorageSetDownloaderReconciler) SyncDownloader(ctx context.Context,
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
			if err := client.IgnoreNotFound(r.Client.Delete(ctx, job)); err != nil {
				return err
			}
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

func (r *StorageSetDownloaderReconciler) CreateDownloaderJob(ctx context.Context,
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

	image := tryKeysDef("busybox", downloader.Config, "image", "docker")
	workDir := tryKeysDef("/data", downloader.Config, "pwd", "workdir", "cwd")
	script := tryKeysDef("true", downloader.Config, "command", "script", "shell")

	job.Labels = labels
	job.Spec = batchv1.JobSpec{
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
	if err := r.Client.Create(ctx, job); err != nil {
		return err
	}
	state.Config = downloader.Config
	state.StartTimestamp = nowPointer()
	state.CompletionTimestamp = nil
	return nil
}

func GenerateDownloaderJobName(ssname string, downloader *paiv1beta1.StorageDownloader) string {
	return fmt.Sprintf("dl-%s-%s", ssname, downloader.Name)
}
