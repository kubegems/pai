package controller

import (
	"context"
	"sync"

	"github.com/containers/image/v5/docker/reference"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"kubegems.io/pai/pkg/apis/pai"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/source"
)

const (
	JobFinalizer = "job.finalizers.pai.kubegems.io"
)

func JobRolePodLabel(job *paiv1beta1.Job, role paiv1beta1.JobRole) map[string]string {
	return map[string]string{
		pai.LabelJobName:  job.Name,
		pai.LabelRoleName: role.Name,
	}
}

type JobReconciler struct {
	Client          client.Client
	NetworkProvider NetworkProvider
	JobProvider     JobProvider

	mu        sync.Mutex
	ttlstates map[string]jobttlstate
}

func NewJobReconciler(
	client client.Client,
	networkProvider NetworkProvider,
	jobProvider JobProvider,
) *JobReconciler {
	return &JobReconciler{
		Client:          client,
		NetworkProvider: networkProvider,
		JobProvider:     jobProvider,
		ttlstates:       map[string]jobttlstate{},
	}
}

func (r *JobReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&paiv1beta1.Job{}).
		Watches(&source.Kind{Type: &corev1.Pod{}}, r.StartedEventHandler()).
		Complete(
			NewBetterReconciler[*paiv1beta1.Job](r, mgr,
				WithFinalizer(JobFinalizer),
			),
		)
}

func (r *JobReconciler) Sync(ctx context.Context, job *paiv1beta1.Job) error {
	// job image pull secret
	if err := r.syncJobPullSecret(ctx, job); err != nil {
		return err
	}
	if job.Spec.Paused {
		job.Status.State.Phase = paiv1beta1.JobPhasePaused
		job.Status.State.StartTimestamp = nil // reset start time
		return r.JobProvider.RemoveJob(ctx, job)
	}
	if isReached, err := r.CheckJobTTL(ctx, job); err != nil || isReached {
		return err
	}
	if err := r.JobProvider.SyncJob(ctx, job); err != nil {
		return err
	}
	if err := r.NetworkProvider.SyncJobNetwork(ctx, job); err != nil {
		return err
	}
	return nil
}

func (r *JobReconciler) syncJobPullSecret(ctx context.Context, job *paiv1beta1.Job) error {
	for i, role := range job.Spec.Roles {
		if len(job.Spec.Roles[i].ImagePullSecrets) != 0 ||
			role.Annotations == nil || role.Annotations[pai.AnnotationImageAuth] == "" {
			continue
		}
		image, imageauth := role.Image, role.Annotations[pai.AnnotationImageAuth]
		if imageauth == "" || image == "" {
			continue
		}
		named, err := reference.ParseNormalizedNamed(image)
		if err != nil {
			continue
		}
		domain := reference.Domain(named)
		if domain == "" {
			domain = "docker.io"
		}
		secret := &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{
				Name:      job.Name + "-" + role.Name + "-image-pull-secret",
				Namespace: job.Namespace,
			},
		}
		if _, err := controllerutil.CreateOrUpdate(ctx, r.Client, secret, func() error {
			secret.Type = corev1.SecretTypeDockerConfigJson
			secret.Data = map[string][]byte{
				corev1.DockerConfigJsonKey: []byte(`{"auths":{"` + domain + `":{"auth":"` + imageauth + `"}}}`),
			}
			return ctrl.SetControllerReference(job, secret, r.Client.Scheme()) // cascade delete secret when job deleted
		}); err != nil {
			return err
		}
		job.Spec.Roles[i].ImagePullSecrets = append(
			job.Spec.Roles[i].ImagePullSecrets,
			corev1.LocalObjectReference{Name: secret.Name})
	}
	return nil
}

func (r *JobReconciler) Remove(ctx context.Context, job *paiv1beta1.Job) error {
	if err := r.JobProvider.RemoveJob(ctx, job); err != nil {
		return err
	}
	if err := r.NetworkProvider.RemoveJobNetwork(ctx, job); err != nil {
		return err
	}
	return nil
}
