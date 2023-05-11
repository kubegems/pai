package controller

import (
	"context"
	"fmt"

	"golang.org/x/exp/maps"
	corev1 "k8s.io/api/core/v1"
	v1 "k8s.io/api/core/v1"
	schedulingv1 "k8s.io/api/scheduling/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	batchv1alpha1 "volcano.sh/apis/pkg/apis/batch/v1alpha1"
	schedulingv1beta1 "volcano.sh/apis/pkg/apis/scheduling/v1beta1"
)

const (
	JobFinalizer = "job.finalizers.pai.kubegems.io"
)

type JobReconciler struct {
	Client client.Client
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
	volcanoJob, err := r.convertVolcannoJob(ctx, job)
	if err != nil {
		return err
	}
	exists := volcanoJob.DeepCopy()
	if _, err := controllerutil.CreateOrPatch(ctx, r.Client, exists, func() error {
		exists.Spec = volcanoJob.Spec
		return nil
	}); err != nil {
		return err
	}
	return nil
}

func (r *JobReconciler) Remove(ctx context.Context, job *paiv1beta1.Job) error {
	return r.removeVolcannoJob(ctx, job)
}

func (r *JobReconciler) removeVolcannoJob(ctx context.Context, job *paiv1beta1.Job) error {
	vjob := &batchv1alpha1.Job{ObjectMeta: metav1.ObjectMeta{Name: job.Name, Namespace: job.Namespace}}
	if err := r.Client.Delete(ctx, vjob); err != nil {
		if !apierrors.IsNotFound(err) {
			return err
		}
	}
	return nil
}

func (r *JobReconciler) convertVolcannoJob(ctx context.Context, job *paiv1beta1.Job) (*batchv1alpha1.Job, error) {
	roles := make([]batchv1alpha1.TaskSpec, 0, len(job.Spec.Roles))
	priorityClassName, err := r.convertPriorityClass(ctx, job.Spec.Priotiry)
	if err != nil {
		return nil, fmt.Errorf("invalid priority: %w", err)
	}
	queuename, err := r.convertQueue(ctx, job.Spec.QueueName)
	if err != nil {
		return nil, fmt.Errorf("invalid queue: %w", err)
	}
	for _, role := range job.Spec.Roles {
		volumes, volumeMounts, err := r.convertMount(ctx, role.Mounts)
		if err != nil {
			return nil, fmt.Errorf("job role [%s] invalid mounts: %w", role.Name, err)
		}
		resourceList, selector, err := r.convertSku(ctx, role.StockKeepingUnitName)
		if err != nil {
			return nil, fmt.Errorf("job role [%s] invalid sku: %w", role.Name, err)
		}
		role := batchv1alpha1.TaskSpec{
			Name:     role.Name,
			Replicas: int32(role.Replicas),
			Template: v1.PodTemplateSpec{
				Spec: v1.PodSpec{
					Containers: []v1.Container{
						{
							Name:         role.Name,
							Image:        role.Image,
							Command:      role.Command,
							VolumeMounts: volumeMounts,
							Resources: v1.ResourceRequirements{
								Requests: resourceList,
								Limits:   resourceList,
							},
						},
					},
					Volumes:      volumes,
					NodeSelector: selector,
				},
			},
		}
		roles = append(roles, role)
	}
	vjob := &batchv1alpha1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name: job.Name,
		},
		Spec: batchv1alpha1.JobSpec{
			PriorityClassName: priorityClassName,
			Tasks:             roles,
			Queue:             queuename,
		},
	}
	return vjob, nil
}

func (r *JobReconciler) convertStorageSet(ctx context.Context, ssname string) (string, error) {
	ss := &paiv1beta1.StorageSet{}
	if err := r.Client.Get(ctx, client.ObjectKey{Name: ssname}, ss); err != nil {
		return "", err
	}
	if ss.Status.PersistentVolumeClaimName == "" {
		return "", fmt.Errorf("storage set %s has no pvc", ssname)
	}
	return ss.Status.PersistentVolumeClaimName, nil
}

func (r *JobReconciler) convertMount(
	ctx context.Context, mounts []paiv1beta1.StorageSetMount,
) ([]v1.Volume, []v1.VolumeMount, error) {
	volumes, volumeMounts := []v1.Volume{}, []v1.VolumeMount{}
	for _, vol := range mounts {
		pvcname, err := r.convertStorageSet(ctx, vol.Name)
		if err != nil {
			return nil, nil, err
		}
		volumes = append(volumes, v1.Volume{
			Name: vol.Name,
			VolumeSource: v1.VolumeSource{
				PersistentVolumeClaim: &v1.PersistentVolumeClaimVolumeSource{ClaimName: pvcname, ReadOnly: vol.Readonly},
			},
		})
		volumeMounts = append(volumeMounts, v1.VolumeMount{Name: vol.Name, MountPath: vol.Path, ReadOnly: vol.Readonly})
	}
	return volumes, volumeMounts, nil
}

func (r *JobReconciler) convertPriorityClass(ctx context.Context, name string) (string, error) {
	if name == "" {
		return "default", nil
	}
	prio := &schedulingv1.PriorityClass{ObjectMeta: metav1.ObjectMeta{Name: name}}
	if err := r.Client.Get(ctx, client.ObjectKeyFromObject(prio), prio); err != nil {
		return "", err
	}
	return prio.Name, nil
}

func (r *JobReconciler) convertSku(ctx context.Context, skuname string) (corev1.ResourceList, labels.Set, error) {
	sku := &paiv1beta1.StockKeepingUnit{}
	if err := r.Client.Get(ctx, client.ObjectKey{Name: skuname}, sku); err != nil {
		return nil, nil, err
	}
	resourceList, selector := corev1.ResourceList{}, labels.Set{}
	for _, resource := range sku.Spec.Resources {
		resourceList[v1.ResourceName(resource.Name)] = resource.Quantity
		maps.Copy(selector, resource.Labels)
	}
	return resourceList, selector, nil
}

func (r *JobReconciler) convertQueue(ctx context.Context, queuename string) (string, error) {
	if queuename == "" {
		return "default", nil
	}
	queue := &schedulingv1beta1.Queue{ObjectMeta: metav1.ObjectMeta{Name: queuename}}
	if err := r.Client.Get(ctx, client.ObjectKeyFromObject(queue), queue); err != nil {
		return "", err
	}
	return queue.Name, nil
}
