package controller

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/exp/maps"
	"golang.org/x/exp/slices"
	corev1 "k8s.io/api/core/v1"
	v1 "k8s.io/api/core/v1"
	schedulingv1 "k8s.io/api/scheduling/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"kubegems.io/pai/pkg/apis/pai"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	batchv1alpha1 "volcano.sh/apis/pkg/apis/batch/v1alpha1"
	schedulingv1beta1 "volcano.sh/apis/pkg/apis/scheduling/v1beta1"
)

var _ JobProvider = &VolcanoJobProvider{}

type VolcanoJobProvider struct {
	Client client.Client
}

func (r *VolcanoJobProvider) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&batchv1alpha1.Job{}).
		Owns(&schedulingv1beta1.PodGroup{}).
		Complete(r)
}

// VolcanoJobProvider update the job status from volcano job status changes
func (r *VolcanoJobProvider) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	volcanoJob := &batchv1alpha1.Job{}
	if err := r.Client.Get(ctx, req.NamespacedName, volcanoJob); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	ownerRef := metav1.GetControllerOf(volcanoJob)
	if ownerRef == nil {
		return ctrl.Result{}, nil
	}
	job := &paiv1beta1.Job{}
	if err := r.Client.Get(ctx, client.ObjectKey{Name: ownerRef.Name, Namespace: req.Namespace}, job); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	originaljob := job.DeepCopy()
	if err := r.updateJobStatus(ctx, job, volcanoJob); err != nil {
		return ctrl.Result{}, err
	}
	if err := r.Client.Status().Patch(ctx, job, client.MergeFrom(originaljob)); err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{}, nil
}

func (r *VolcanoJobProvider) updateJobStatus(
	ctx context.Context, job *paiv1beta1.Job, volcanoJob *batchv1alpha1.Job,
) error {
	// check podgroup status
	podgroup := &schedulingv1beta1.PodGroup{}
	pgname := volcanoJob.Name + "-" + string(volcanoJob.UID)
	if err := r.Client.Get(ctx, client.ObjectKey{Name: pgname, Namespace: job.Namespace}, podgroup); err != nil {
		return client.IgnoreNotFound(err)
	}
	switch podgroup.Status.Phase {
	case schedulingv1beta1.PodGroupPending:
		job.Status.State.Phase = paiv1beta1.JobPhasePending
		// fill reason and message
		for _, cond := range podgroup.Status.Conditions {
			if cond.Status == corev1.ConditionTrue && cond.Type == schedulingv1beta1.PodGroupUnschedulableType {
				job.Status.Message = cond.Reason + ": " + cond.Message
				break
			}
		}
	case schedulingv1beta1.PodGroupInqueue:
		job.Status.State.Phase = paiv1beta1.JobPhaseQueued
	case schedulingv1beta1.PodGroupCompleted:
		job.Status.State.Phase = paiv1beta1.JobPhaseSucceeded
	case schedulingv1beta1.PodGroupRunning:
		job.Status.State.Phase = paiv1beta1.JobPhaseRunning
		// check volcano job status
		if volcanoJob.Status.State.Phase != batchv1alpha1.Running {
			job.Status.State.Phase = paiv1beta1.JobPhase(volcanoJob.Status.State.Phase)
		}
	}
	return nil
}

func (r *VolcanoJobProvider) SyncJob(ctx context.Context, job *paiv1beta1.Job) error {
	// every time we edit the job, we will create a new volcano job
	volcanojobname := job.Name
	volcanoJob := &batchv1alpha1.Job{ObjectMeta: metav1.ObjectMeta{Name: volcanojobname, Namespace: job.Namespace}}
	if job.Spec.Paused {
		return client.IgnoreNotFound(r.Client.Delete(ctx, volcanoJob))
	}
	if err := r.toVolcannoJob(ctx, volcanoJob, job); err != nil {
		return err
	}
	if err := client.IgnoreAlreadyExists(r.Client.Create(ctx, volcanoJob)); err != nil {
		return err
	}
	if job.Status.State.Phase == "" {
		job.Status.State.Phase = paiv1beta1.JobPhasePending
	}
	return nil
}

func (r *VolcanoJobProvider) RemoveJob(ctx context.Context, job *paiv1beta1.Job) error {
	vjob := &batchv1alpha1.Job{ObjectMeta: metav1.ObjectMeta{Name: job.Name, Namespace: job.Namespace}}
	return client.IgnoreNotFound(r.Client.Delete(ctx, vjob))
}

// nolint: funlen
func (r *VolcanoJobProvider) toVolcannoJob(ctx context.Context, vjob *batchv1alpha1.Job, job *paiv1beta1.Job) error {
	// set owner reference
	if err := controllerutil.SetControllerReference(job, vjob, r.Client.Scheme()); err != nil {
		return err
	}
	// labels and annotations
	pai.MergeLabelsAnnotations(vjob, job.Labels, job.Annotations)
	// add generation label
	if vjob.Labels == nil {
		vjob.Labels = make(map[string]string)
	}
	vjob.Labels[pai.LabelGeneration] = strconv.Itoa(int(job.Generation))

	// priority class
	priorityClassName, err := r.convertPriorityClass(ctx, job.Spec.Priotiry)
	if err != nil {
		return fmt.Errorf("invalid priority: %w", err)
	}
	vjob.Spec.PriorityClassName = priorityClassName

	// queue
	queuename, err := r.convertQueue(ctx, job)
	if err != nil {
		return fmt.Errorf("invalid queue: %w", err)
	}
	vjob.Spec.Queue = queuename
	// tasks
	roles := make([]batchv1alpha1.TaskSpec, 0, len(job.Spec.Roles))
	for _, role := range job.Spec.Roles {
		volumes, volumeMounts, err := r.convertMount(ctx, job, role.Mounts)
		if err != nil {
			return fmt.Errorf("job role [%s] invalid mounts: %w", role.Name, err)
		}
		resourceList, skuselector, err := r.convertSku(ctx, role.StockKeepingUnitName, job.Namespace)
		if err != nil {
			return fmt.Errorf("job role [%s] invalid sku: %w", role.Name, err)
		}
		if !role.SHMSize.IsZero() {
			volumes = append(volumes, v1.Volume{
				Name: "dshm",
				VolumeSource: v1.VolumeSource{
					EmptyDir: &v1.EmptyDirVolumeSource{
						Medium:    v1.StorageMediumMemory,
						SizeLimit: &role.SHMSize,
					},
				},
			})
			volumeMounts = append(volumeMounts, v1.VolumeMount{
				Name:      "dshm",
				MountPath: "/dev/shm",
			})
		}
		nodesel := make(map[string]string)
		maps.Copy(nodesel, role.NodeSelector)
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
							Env: role.Env,
							Ports: func() []v1.ContainerPort {
								ports := make([]v1.ContainerPort, 0, len(role.Ports))
								for _, port := range role.Ports {
									ports = append(ports, v1.ContainerPort{
										Name:          port.Name,
										ContainerPort: port.Port,
									})
								}
								return ports
							}(),
						},
					},
					Volumes:      volumes,
					NodeSelector: nodesel,
				},
			},
		}
		roles = append(roles, role)
	}
	// sort by name
	slices.SortFunc(roles, func(a, b batchv1alpha1.TaskSpec) bool {
		return strings.Compare(a.Name, b.Name) < 0
	})
	vjob.Spec.Tasks = roles
	return nil
}

func (r *VolcanoJobProvider) convertStorageSet(ctx context.Context, ssname string, ns string) (string, bool, error) {
	ss := &paiv1beta1.StorageSet{}
	if err := r.Client.Get(ctx, client.ObjectKey{Name: ssname, Namespace: ns}, ss); err != nil {
		return "", false, err
	}
	if !ss.Spec.IsVirtual && ss.Status.PersistentVolumeClaimName == "" {
		return "", false, fmt.Errorf("storage set %s has no pvc", ssname)
	}
	if ss.Spec.IsVirtual {
		return ssname, false, nil
	}
	return ss.Status.PersistentVolumeClaimName, true, nil
}

func (r *VolcanoJobProvider) convertMount(
	ctx context.Context, job *paiv1beta1.Job, mounts []paiv1beta1.StorageSetMount,
) ([]v1.Volume, []v1.VolumeMount, error) {
	volumes, volumeMounts := []v1.Volume{}, []v1.VolumeMount{}
	for _, vol := range mounts {
		pvcname, haspvc, err := r.convertStorageSet(ctx, vol.Name, job.Namespace)
		if err != nil {
			return nil, nil, err
		}
		volumeMounts = append(volumeMounts, v1.VolumeMount{Name: vol.Name, MountPath: vol.Path, ReadOnly: vol.Readonly})
		if haspvc {
			volumes = append(volumes, v1.Volume{
				Name: vol.Name,
				VolumeSource: v1.VolumeSource{
					PersistentVolumeClaim: &v1.PersistentVolumeClaimVolumeSource{ClaimName: pvcname, ReadOnly: vol.Readonly},
				},
			})
		} else {
			volumes = append(volumes, v1.Volume{
				Name: vol.Name,
				VolumeSource: v1.VolumeSource{
					EmptyDir: &v1.EmptyDirVolumeSource{},
				},
			})
		}
	}
	// sort by name
	slices.SortFunc(volumeMounts, func(a, b v1.VolumeMount) bool {
		return strings.Compare(a.Name, b.Name) < 0
	})
	slices.SortFunc(volumes, func(a, b v1.Volume) bool {
		return strings.Compare(a.Name, b.Name) < 0
	})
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
	skuname string, ns string,
) (corev1.ResourceList, map[string]string, error) {
	sku := &paiv1beta1.StockKeepingUnit{}
	if err := r.Client.Get(ctx, client.ObjectKey{Name: skuname, Namespace: ns}, sku); err != nil {
		return nil, nil, err
	}
	resourceList, selector := corev1.ResourceList{}, map[string]string{}
	for _, resource := range sku.Spec.Resources {
		resourceList[v1.ResourceName(resource.Name)] = resource.Quantity
		maps.Copy(selector, resource.Labels)
	}
	return resourceList, selector, nil
}

func (r *VolcanoJobProvider) convertQueue(ctx context.Context, job *paiv1beta1.Job) (string, error) {
	queuename := job.Spec.QueueName
	if queuename == "" {
		return "default", nil
	}
	queue := &schedulingv1beta1.Queue{ObjectMeta: metav1.ObjectMeta{Name: queuename, Namespace: job.Namespace}}
	if err := r.Client.Get(ctx, client.ObjectKeyFromObject(queue), queue); err != nil {
		return "", err
	}
	return queue.Name, nil
}
