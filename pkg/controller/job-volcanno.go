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
	"kubegems.io/pai/pkg/apis/pai"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	batchv1alpha1 "volcano.sh/apis/pkg/apis/batch/v1alpha1"
	schedulingv1beta1 "volcano.sh/apis/pkg/apis/scheduling/v1beta1"
)

var _ JobProvider = &VolcanoJobProvider{}

type VolcanoJobProvider struct {
	Client client.Client
}

func (r *VolcanoJobProvider) SyncJob(ctx context.Context, job *paiv1beta1.Job) error {
	volcanoJob := &batchv1alpha1.Job{ObjectMeta: metav1.ObjectMeta{Name: job.Name, Namespace: job.Namespace}}
	_, err := controllerutil.CreateOrPatch(ctx, r.Client, volcanoJob, func() error {
		return r.toVolcannoJob(ctx, volcanoJob, job)
	})
	return err
}

func (r *VolcanoJobProvider) RemoveJob(ctx context.Context, job *paiv1beta1.Job) error {
	vjob := &batchv1alpha1.Job{ObjectMeta: metav1.ObjectMeta{Name: job.Name, Namespace: job.Namespace}}
	if err := r.Client.Delete(ctx, vjob); err != nil {
		if !apierrors.IsNotFound(err) {
			return err
		}
	}
	return nil
}

// nolint: funlen
func (r *VolcanoJobProvider) toVolcannoJob(ctx context.Context, vjob *batchv1alpha1.Job, job *paiv1beta1.Job) error {
	// labels and annotations
	pai.MergeLabelsAnnotations(vjob, job.Labels, job.Annotations)

	// priority class
	priorityClassName, err := r.convertPriorityClass(ctx, job.Spec.Priotiry)
	if err != nil {
		return fmt.Errorf("invalid priority: %w", err)
	}
	vjob.Spec.PriorityClassName = priorityClassName

	// queue
	queuename, err := r.convertQueue(ctx, job.Spec.QueueName)
	if err != nil {
		return fmt.Errorf("invalid queue: %w", err)
	}
	vjob.Spec.Queue = queuename
	// tasks
	roles := make([]batchv1alpha1.TaskSpec, 0, len(job.Spec.Roles))
	for _, role := range job.Spec.Roles {
		volumes, volumeMounts, err := r.convertMount(ctx, role.Mounts)
		if err != nil {
			return fmt.Errorf("job role [%s] invalid mounts: %w", role.Name, err)
		}
		resourceList, skuselector, err := r.convertSku(ctx, role.StockKeepingUnitName)
		if err != nil {
			return fmt.Errorf("job role [%s] invalid sku: %w", role.Name, err)
		}
		nodesel := maps.Clone(role.NodeSelector)
		maps.Copy(nodesel, skuselector)
		role := batchv1alpha1.TaskSpec{
			Name:     role.Name,
			Replicas: int32(role.Replicas),
			Template: v1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: JobRolePodLabel(job, role)},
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
					NodeSelector: nodesel,
				},
			},
		}
		roles = append(roles, role)
	}
	vjob.Spec.Tasks = roles
	return nil
}

func (r *VolcanoJobProvider) convertStorageSet(ctx context.Context, ssname string) (string, error) {
	ss := &paiv1beta1.StorageSet{}
	if err := r.Client.Get(ctx, client.ObjectKey{Name: ssname}, ss); err != nil {
		return "", err
	}
	if ss.Status.PersistentVolumeClaimName == "" {
		return "", fmt.Errorf("storage set %s has no pvc", ssname)
	}
	return ss.Status.PersistentVolumeClaimName, nil
}

func (r *VolcanoJobProvider) convertMount(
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

func (r *VolcanoJobProvider) convertPriorityClass(ctx context.Context, name string) (string, error) {
	if name == "" {
		return "default", nil
	}
	prio := &schedulingv1.PriorityClass{ObjectMeta: metav1.ObjectMeta{Name: name}}
	if err := r.Client.Get(ctx, client.ObjectKeyFromObject(prio), prio); err != nil {
		return "", err
	}
	return prio.Name, nil
}

func (r *VolcanoJobProvider) convertSku(ctx context.Context,
	skuname string,
) (corev1.ResourceList, map[string]string, error) {
	sku := &paiv1beta1.StockKeepingUnit{}
	if err := r.Client.Get(ctx, client.ObjectKey{Name: skuname}, sku); err != nil {
		return nil, nil, err
	}
	resourceList, selector := corev1.ResourceList{}, map[string]string{}
	for _, resource := range sku.Spec.Resources {
		resourceList[v1.ResourceName(resource.Name)] = resource.Quantity
		maps.Copy(selector, resource.Labels)
	}
	return resourceList, selector, nil
}

func (r *VolcanoJobProvider) convertQueue(ctx context.Context, queuename string) (string, error) {
	if queuename == "" {
		return "default", nil
	}
	queue := &schedulingv1beta1.Queue{ObjectMeta: metav1.ObjectMeta{Name: queuename}}
	if err := r.Client.Get(ctx, client.ObjectKeyFromObject(queue), queue); err != nil {
		return "", err
	}
	return queue.Name, nil
}
