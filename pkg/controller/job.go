package controller

import (
	"context"

	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller"
)

const (
	JobFinalizer  = "job.finalizers.pai.kubegems.io"
	LabelJobName  = "pai.kubegems.io/job-name"
	LabelRoleName = "pai.kubegems.io/role-name"
)

func JobRolePodLabel(job *paiv1beta1.Job, role paiv1beta1.JobRole) map[string]string {
	return map[string]string{
		LabelJobName:  job.Name,
		LabelRoleName: role.Name,
	}
}

type JobReconciler struct {
	Client          client.Client
	NetworkProvider NetworkProvider
	JobProvider     JobProvider
}

func (r *JobReconciler) SetupWithManager(mgr ctrl.Manager, concurrent int) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&paiv1beta1.Job{}).
		WithOptions(controller.Options{MaxConcurrentReconciles: concurrent}).
		Complete(
			NewBetterReconciler[*paiv1beta1.Job](r, JobFinalizer, mgr),
		)
}

func (r *JobReconciler) Sync(ctx context.Context, job *paiv1beta1.Job) error {
	if job.Generation == job.Status.ObservedGeneration {
		return nil
	}
	if err := r.JobProvider.SyncJob(ctx, job); err != nil {
		return err
	}
	if err := r.NetworkProvider.SyncJobNetwork(ctx, job); err != nil {
		return err
	}
	job.Status.ObservedGeneration = job.Generation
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
