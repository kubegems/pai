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
	"strconv"
	"time"

	"github.com/go-logr/logr"
	"golang.org/x/exp/maps"
	v1 "k8s.io/api/core/v1"
	schedulingv1 "k8s.io/api/scheduling/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/utils/pointer"
	"kubegems.io/pai/pkg/apis/pai"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	batchv1alpha1 "volcano.sh/apis/pkg/apis/batch/v1alpha1"
	schedulingv1beta1 "volcano.sh/apis/pkg/apis/scheduling/v1beta1"
)

const DefaultHistoryLimit = 10

var _ JobProvider = &VolcanoJobProvider{}

type VolcanoJobProvider struct {
	Client client.Client
	Images *ImagesOptions
}

func (r *JobReconciler) volcanoPodGroupPhaseChanges() predicate.Predicate {
	return &predicate.Funcs{
		UpdateFunc: func(ue event.UpdateEvent) bool {
			newPodGroup, ok := ue.ObjectNew.(*schedulingv1beta1.PodGroup)
			if !ok {
				return false
			}
			oldPodGroup, ok := ue.ObjectOld.(*schedulingv1beta1.PodGroup)
			if !ok {
				return false
			}
			if newPodGroup.Status.Phase == oldPodGroup.Status.Phase {
				return false
			}
			return true
		},
	}
}

func (r *JobReconciler) volcanoJobPhaseChanges() predicate.Predicate {
	return &predicate.Funcs{
		UpdateFunc: func(ue event.UpdateEvent) bool {
			newJob, ok := ue.ObjectNew.(*batchv1alpha1.Job)
			if !ok {
				return false
			}
			oldJob, ok := ue.ObjectOld.(*batchv1alpha1.Job)
			if !ok {
				return false
			}
			if newJob.Status.State.Phase == oldJob.Status.State.Phase {
				return false
			}
			return true
		},
	}
}

// VolcanoJobProvider update the job status from volcano job status changes
func (r *VolcanoJobProvider) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := logr.FromContextOrDiscard(ctx)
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
		log.Error(err, "failed to update job status")
	}
	if !originaljob.Spec.Paused && isFinalPhase(job.Status.State.Phase) {
		// job is completed, set paused to true
		pre := job.DeepCopy()
		job.Spec.Paused = true
		if err := r.Client.Patch(ctx, job, client.MergeFrom(pre)); err != nil {
			log.Error(err, "failed to set job paused")
			return ctrl.Result{}, err
		}
	}
	return ctrl.Result{}, nil
}

func (r *VolcanoJobProvider) updateJobStatus(ctx context.Context,
	job *paiv1beta1.Job, volcanoJob *batchv1alpha1.Job,
) error {
	// check podgroup status
	podgroup := &schedulingv1beta1.PodGroup{}
	pgname := volcanoJob.Name + "-" + string(volcanoJob.UID)
	if err := r.Client.Get(ctx, client.ObjectKey{Name: pgname, Namespace: job.Namespace}, podgroup); err != nil {
		if !apierrors.IsNotFound(err) {
			return err
		}
		// podgroup not found, check job status
		return r.updateJobStatusFromJob(ctx, job, volcanoJob)
	}
	switch podgroup.Status.Phase {
	case schedulingv1beta1.PodGroupPending:
		job.Status.State.Phase = paiv1beta1.JobPhasePending
		job.Status.Message = ""
		// fill reason and message
		for _, cond := range podgroup.Status.Conditions {
			if cond.Status == v1.ConditionTrue && cond.Type == schedulingv1beta1.PodGroupUnschedulableType {
				job.Status.Message = cond.Reason + ": " + cond.Message
				break
			}
		}
	case schedulingv1beta1.PodGroupInqueue:
		job.Status.State.Phase = paiv1beta1.JobPhaseQueued
		job.Status.Message = ""
	case schedulingv1beta1.PodGroupCompleted:
		job.Status.State.Phase = paiv1beta1.JobPhaseCompleted
		job.Status.Message = ""
	case schedulingv1beta1.PodGroupRunning:
		// pogroup is running, check job status
		return r.updateJobStatusFromJob(ctx, job, volcanoJob)
	}
	return nil
}

func (r *VolcanoJobProvider) updateJobStatusFromJob(
	ctx context.Context, job *paiv1beta1.Job, volcanoJob *batchv1alpha1.Job,
) error {
	switch volcanoJob.Status.State.Phase {
	case batchv1alpha1.Failed, batchv1alpha1.Terminated, batchv1alpha1.Aborted:
		job.Status.State.Phase = paiv1beta1.JobPhaseFailed
		job.Status.State.FinishTimestamp = volcanoJob.Status.State.LastTransitionTime.DeepCopy()

		// add failed pod reason
		r.sumFailedPodReason(ctx, job)

	case batchv1alpha1.Completed:
		job.Status.State.FinishTimestamp = volcanoJob.Status.State.LastTransitionTime.DeepCopy()
		job.Status.State.Phase = paiv1beta1.JobPhaseCompleted
	case batchv1alpha1.Running:
		job.Status.State.Phase = paiv1beta1.JobPhaseRunning
		job.Status.Message = ""
	case "":
		// unknown phase ignore
	default:
		job.Status.State.Phase = paiv1beta1.JobPhase(volcanoJob.Status.State.Phase)
	}
	return nil
}

func (r *VolcanoJobProvider) sumFailedPodReason(ctx context.Context, job *paiv1beta1.Job) {
	podlist := &v1.PodList{}
	r.Client.List(ctx, podlist, client.InNamespace(job.Namespace), client.MatchingLabels{
		pai.LabelJobName: job.Name,
	})
	reasons := make(map[string]int)
	for _, pod := range podlist.Items {
		if pod.Status.Phase != v1.PodFailed {
			continue
		}
		for _, container := range pod.Status.ContainerStatuses {
			if terminated := container.State.Terminated; terminated != nil {
				if terminated.Reason != "" {
					reasons[terminated.Reason]++
				}
			}
		}
	}
	if len(reasons) == 0 {
		return
	}
	mainReason := ""
	for reason, count := range reasons {
		if count > reasons[mainReason] {
			mainReason = reason
		}
	}
	job.Status.Message = mainReason
}

func (r *VolcanoJobProvider) SyncJob(ctx context.Context, job *paiv1beta1.Job) error {
	// every time we edit the job, we will create a new volcano job
	volcanojobname := job.Name
	volcanoJob := &batchv1alpha1.Job{ObjectMeta: metav1.ObjectMeta{Name: volcanojobname, Namespace: job.Namespace}}

	if err := r.Client.Get(ctx, client.ObjectKeyFromObject(volcanoJob), volcanoJob); err != nil {
		if !apierrors.IsNotFound(err) {
			return err
		}
		// not found, create a new one
	} else {
		// already exists, check if we need to update
		return nil
	}

	if err := r.toVolcannoJob(ctx, volcanoJob, job); err != nil {
		return err
	}
	if err := client.IgnoreAlreadyExists(r.Client.Create(ctx, volcanoJob)); err != nil {
		return err
	}
	// fille job role status's resources
	for _, task := range volcanoJob.Spec.Tasks {
		resources := v1.ResourceRequirements{
			Limits:   v1.ResourceList{},
			Requests: v1.ResourceList{},
		}
		for _, c := range task.Template.Spec.Containers {
			AddResourceList(resources.Requests, c.Resources.Requests)
			AddResourceList(resources.Limits, c.Resources.Limits)
		}
		GetOrCreateRoleStatus(job, task.Name).Resources = resources
	}
	if job.Status.State.Phase == "" {
		job.Status.State.Phase = paiv1beta1.JobPhasePending
	}
	return nil
}

func (r *VolcanoJobProvider) CheckJob(ctx context.Context, job *paiv1beta1.Job) error {
	volcanoJob := &batchv1alpha1.Job{ObjectMeta: metav1.ObjectMeta{Name: job.Name, Namespace: job.Namespace}}
	if err := r.Client.Get(ctx, client.ObjectKeyFromObject(volcanoJob), volcanoJob); err != nil {
		if !apierrors.IsNotFound(err) {
			return err
		}
		return nil
	}
	return r.updateJobStatus(ctx, job, volcanoJob)
}

func (r *VolcanoJobProvider) RemoveJob(ctx context.Context, job *paiv1beta1.Job) error {
	vjob := &batchv1alpha1.Job{ObjectMeta: metav1.ObjectMeta{Name: job.Name, Namespace: job.Namespace}}
	if err := client.IgnoreNotFound(r.Client.Delete(ctx, vjob)); err != nil {
		return err
	}
	return wait.PollImmediateUntil(time.Second, func() (bool, error) {
		if err := r.Client.Get(ctx, client.ObjectKeyFromObject(vjob), vjob); err != nil {
			if apierrors.IsNotFound(err) {
				return true, nil
			}
			return false, err
		}
		return false, nil
	}, ctx.Done())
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
	priorityClassName, err := r.convertPriorityClass(ctx, job.Spec.PriorityName)
	if err != nil {
		return fmt.Errorf("invalid priority: %w", err)
	}
	vjob.Spec.PriorityClassName = priorityClassName // used on pod group only

	// queue
	queuename, err := r.convertQueue(ctx, job)
	if err != nil {
		return fmt.Errorf("invalid queue: %w", err)
	}
	vjob.Spec.Queue = queuename

	// tasks
	tasks := make([]batchv1alpha1.TaskSpec, 0, len(job.Spec.Roles))
	for _, role := range job.Spec.Roles {
		task := batchv1alpha1.TaskSpec{Name: role.Name}
		if role.PodSpec != nil {
			task.Template.Spec = *role.PodSpec
		}
		// apply priority class on pod spec
		if task.Template.Spec.PriorityClassName == "" {
			task.Template.Spec.PriorityClassName = vjob.Spec.PriorityClassName
		}
		if err := r.applyBasic(ctx, job, &role, &task); err != nil {
			return fmt.Errorf("job role [%s] invalid basic: %w", role.Name, err)
		}
		if err := r.applyPorts(ctx, job, &role, &task); err != nil {
			return fmt.Errorf("job role [%s] invalid ports: %w", role.Name, err)
		}
		if err := r.applyMounts(ctx, job, &role, &task); err != nil {
			return fmt.Errorf("job role [%s] invalid mounts: %w", role.Name, err)
		}
		if err := r.applyShm(ctx, job, &role, &task); err != nil {
			return fmt.Errorf("job role [%s] invalid shm: %w", role.Name, err)
		}
		if err := r.applySku(ctx, job, &role, &task); err != nil {
			return fmt.Errorf("job role [%s] invalid sku: %w", role.Name, err)
		}
		if err := r.applyDistributionInfo(ctx, job, &role, &task); err != nil {
			return fmt.Errorf("job role [%s] invalid distribution info: %w", role.Name, err)
		}
		if role.Privileged {
			for i := range task.Template.Spec.Containers {
				if task.Template.Spec.Containers[i].SecurityContext == nil {
					task.Template.Spec.Containers[i].SecurityContext = &v1.SecurityContext{}
				}
				task.Template.Spec.Containers[i].SecurityContext.Privileged = pointer.Bool(true)
			}
		}
		tasks = append(tasks, task)
	}
	vjob.Spec.Tasks = tasks

	// plugins
	if err := r.applyPlugins(ctx, vjob, job); err != nil {
		return fmt.Errorf("invalid plugins: %w", err)
	}
	return nil
}

func (r *VolcanoJobProvider) applyPlugins(_ context.Context, vjob *batchv1alpha1.Job, job *paiv1beta1.Job) error {
	plugins := vjob.Spec.Plugins
	if plugins == nil {
		plugins = make(map[string][]string)
	}
	// svc
	if job.Spec.DistributionSpec != nil && job.Spec.DistributionSpec.Enabled {
		plugins["svc"] = []string{
			"--disable-network-policy",
			"--publish-not-ready-addresses",
		}
	} else {
		plugins["svc"] = []string{
			"--disable-network-policy",
		}
	}
	total_replicas := 0
	for _, role := range job.Spec.Roles {
		total_replicas += int(role.Replicas)
	}
	// multi-replica job
	if total_replicas > 1 || len(vjob.Spec.Tasks) > 1 {
		plugins["ssh"] = []string{
			// "--ssh-private-key=", // x509 encode private key string
			// "--ssh-public-key=",  // x509 encode public key string
		}
	}
	// multi-role job
	if len(vjob.Spec.Tasks) > 1 {
		// enable ssh and mpi plugin on multi-role job
		plugins["mpi"] = []string{
			"--master", vjob.Spec.Tasks[0].Name,
			"--worker", vjob.Spec.Tasks[1].Name,
		}
	}
	vjob.Spec.Plugins = plugins
	return nil
}

func (r *VolcanoJobProvider) getStorageSet(
	ctx context.Context, name string, ns string,
) (*paiv1beta1.StorageSet, error) {
	ss := &paiv1beta1.StorageSet{}
	if err := r.Client.Get(ctx, client.ObjectKey{Name: name, Namespace: ns}, ss); err != nil {
		return nil, err
	}
	return ss, nil
}

func (r *VolcanoJobProvider) applyBasic(ctx context.Context,
	job *paiv1beta1.Job, role *paiv1beta1.JobRole, task *batchv1alpha1.TaskSpec,
) error {
	rolelabels := map[string]string{}
	maps.Copy(rolelabels, job.Labels)
	maps.Copy(rolelabels, role.Labels)
	maps.Copy(rolelabels, JobRolePodLabel(job, *role))
	rolelabels[pai.AnnotationSKUName] = role.StockKeepingUnitName // also add sku name in labels

	roleannotations := map[string]string{
		pai.AnnotationSKUName: role.StockKeepingUnitName,
	}
	maps.Copy(roleannotations, job.Annotations)
	maps.Copy(roleannotations, role.Annotations)

	task.Template.Labels = pai.MergeMap(task.Template.Labels, rolelabels)
	if job.Spec.NetworkAttachmentName != "" {
		roleannotations[pai.AnnotationNetworkAttachmentName] = job.Spec.NetworkAttachmentName
	}

	task.Template.Annotations = pai.MergeMap(task.Template.Annotations, roleannotations)

	task.Replicas = int32(role.Replicas)
	task.Template.Spec.ImagePullSecrets = append(task.Template.Spec.ImagePullSecrets, role.ImagePullSecrets...)
	task.Template.Spec.RestartPolicy = v1.RestartPolicyNever
	c := getOrCreateContainer(task, role.Name)
	c.Resources = role.Resources
	if role.Image != "" {
		c.Image = role.Image
	}
	if role.ImagePullPolicy != "" {
		c.ImagePullPolicy = role.ImagePullPolicy
	}
	if role.Command != nil {
		c.Command = role.Command
	}
	if role.Env != nil {
		c.Env = role.Env
	}
	if role.WorkingDir != "" {
		c.WorkingDir = role.WorkingDir
	}
	return nil
}

func (r *VolcanoJobProvider) applyPorts(ctx context.Context,
	job *paiv1beta1.Job, role *paiv1beta1.JobRole, task *batchv1alpha1.TaskSpec,
) error {
	ports := make([]v1.ContainerPort, 0, len(role.Ports))
	for _, port := range role.Ports {
		ports = append(ports, v1.ContainerPort{
			Name:          port.Name,
			ContainerPort: port.Port,
		})
	}
	getOrCreateContainer(task, role.Name).Ports = ports
	return nil
}

func (r *VolcanoJobProvider) applyShm(ctx context.Context,
	job *paiv1beta1.Job, role *paiv1beta1.JobRole, task *batchv1alpha1.TaskSpec,
) error {
	if role.SHMSize.IsZero() {
		return nil
	}
	container := getOrCreateContainer(task, role.Name)
	container.VolumeMounts = append(container.VolumeMounts, v1.VolumeMount{
		Name:      "dshm",
		MountPath: "/dev/shm",
	})
	task.Template.Spec.Volumes = append(task.Template.Spec.Volumes, v1.Volume{
		Name: "dshm",
		VolumeSource: v1.VolumeSource{
			EmptyDir: &v1.EmptyDirVolumeSource{
				Medium:    v1.StorageMediumMemory,
				SizeLimit: &role.SHMSize,
			},
		},
	})
	return nil
}

func (r *VolcanoJobProvider) applyMounts(ctx context.Context,
	job *paiv1beta1.Job, role *paiv1beta1.JobRole, task *batchv1alpha1.TaskSpec,
) error {
	c := getOrCreateContainer(task, role.Name)
	volumes, volumeMounts := []v1.Volume{}, []v1.VolumeMount{}
	for _, vol := range role.Mounts {
		ss, err := r.getStorageSet(ctx, vol.Name, job.Namespace)
		if err != nil {
			return err
		}
		switch ss.Spec.Kind {
		case paiv1beta1.StorageProviderKindPersistentVolumeClaim:
			pvcname := tryKeys(ss.Status.State.Status, StorageSetStatusKeyPersistentVolumeClaim)
			if pvcname == "" {
				return fmt.Errorf("storage set %s has no pvc yet", ss.Name)
			}
			// once shared, readonly
			readonly := vol.Readonly || (ss.Labels != nil && ss.Labels[pai.LabelShared] == "true")
			volumes = append(volumes, v1.Volume{Name: vol.Name, VolumeSource: v1.VolumeSource{
				PersistentVolumeClaim: &v1.PersistentVolumeClaimVolumeSource{ClaimName: pvcname, ReadOnly: readonly},
			}})
			volumeMounts = append(volumeMounts, v1.VolumeMount{
				Name:      vol.Name,
				MountPath: vol.Path,
				ReadOnly:  readonly,
				// https://juicefs.com/docs/csi/guide/pv/#automatic-mount-point-recovery
				// set mount propagation to HostToContainer to support automatic mount point recovery from host
				MountPropagation: func() *v1.MountPropagationMode {
					mode := v1.MountPropagationHostToContainer
					return &mode
				}(),
			})
		case paiv1beta1.StorageProviderKindGit:
			if err := r.injectGitInitContainer(ctx, job, role, task, ss.Spec.Config, vol.Name); err != nil {
				return err
			}
			if c.WorkingDir == "" {
				c.WorkingDir = vol.Path
			}
			volumes = append(volumes, v1.Volume{Name: vol.Name, VolumeSource: v1.VolumeSource{
				EmptyDir: &v1.EmptyDirVolumeSource{},
			}})
			volumeMounts = append(volumeMounts, v1.VolumeMount{Name: vol.Name, MountPath: vol.Path})
		}
	}
	// set volumes and volumeMounts
	task.Template.Spec.Volumes = append(task.Template.Spec.Volumes, volumes...)
	c.VolumeMounts = append(c.VolumeMounts, volumeMounts...)
	return nil
}

func getOrCreateContainer(task *batchv1alpha1.TaskSpec, name string) *v1.Container {
	for i, c := range task.Template.Spec.Containers {
		if c.Name == name {
			return &task.Template.Spec.Containers[i]
		}
	}
	task.Template.Spec.Containers = append(task.Template.Spec.Containers, v1.Container{Name: name})
	return &task.Template.Spec.Containers[len(task.Template.Spec.Containers)-1]
}

func getOrCreateInitContainer(task *batchv1alpha1.TaskSpec, name string) *v1.Container {
	for i := range task.Template.Spec.InitContainers {
		if task.Template.Spec.InitContainers[i].Name == name {
			return &task.Template.Spec.InitContainers[i]
		}
	}
	task.Template.Spec.InitContainers = append(task.Template.Spec.InitContainers, v1.Container{Name: name})
	return &task.Template.Spec.InitContainers[len(task.Template.Spec.InitContainers)-1]
}

func (r *VolcanoJobProvider) convertPriorityClass(ctx context.Context, name string) (string, error) {
	if name == "" {
		return DefaultPriorityClassName, nil
	}
	prio := &schedulingv1.PriorityClass{ObjectMeta: metav1.ObjectMeta{Name: name}}
	if err := r.Client.Get(ctx, client.ObjectKeyFromObject(prio), prio); err != nil {
		return "", err
	}
	return prio.Name, nil
}

func (r *VolcanoJobProvider) applySku(ctx context.Context,
	job *paiv1beta1.Job, role *paiv1beta1.JobRole, task *batchv1alpha1.TaskSpec,
) error {
	if role.StockKeepingUnitName == "" {
		return nil
	}
	sku := &paiv1beta1.StockKeepingUnit{}
	if err := r.Client.Get(ctx, client.ObjectKey{
		Name: role.StockKeepingUnitName, Namespace: job.Namespace,
	}, sku); err != nil {
		return err
	}
	container := getOrCreateContainer(task, role.Name)
	for _, resource := range sku.Spec.Resources {
		if container.Resources.Requests == nil {
			container.Resources.Requests = v1.ResourceList{}
		}
		if container.Resources.Limits == nil {
			container.Resources.Limits = v1.ResourceList{}
		}
		container.Resources.Limits[v1.ResourceName(resource.Name)] = resource.Limit
		container.Resources.Requests[v1.ResourceName(resource.Name)] = resource.Request

		task.Template.Spec.NodeSelector = pai.MergeMap(task.Template.Spec.NodeSelector, resource.Labels)
	}
	return nil
}

func (r *VolcanoJobProvider) applyDistributionInfo(ctx context.Context,
	job *paiv1beta1.Job, role *paiv1beta1.JobRole, task *batchv1alpha1.TaskSpec,
) error {
	if job.Spec.DistributionSpec == nil {
		return nil
	}
	if !job.Spec.DistributionSpec.Enabled {
		return nil
	}

	vl := v1.Volume{Name: "pai-distribution", VolumeSource: v1.VolumeSource{
		EmptyDir: &v1.EmptyDirVolumeSource{},
	}}
	pai.InjectArray[v1.Volume](&task.Template.Spec.Volumes, vl, func(v v1.Volume) string {
		return v.Name
	})

	vm := v1.VolumeMount{Name: "pai-distribution", MountPath: "/distribution"}
	container := getOrCreateContainer(task, role.Name)
	initContainer := getOrCreateInitContainer(task, "pai-distribution")

	initContainer.Image = job.Spec.DistributionSpec.Image
	if initContainer.Image == "" {
		initContainer.Image = r.Images.DistributionInitializer
	}
	roleGPUNum, exist := container.Resources.Limits[GPUResourceName]
	if exist {
		initContainer.Env = append(initContainer.Env, v1.EnvVar{
			Name:  "GPU_NUM",
			Value: roleGPUNum.String(),
		})
	}

	pai.MergeArray[v1.EnvVar](&initContainer.Env, &job.Spec.DistributionSpec.Env, func(v v1.EnvVar) string {
		return v.Name
	})

	pai.InjectArray[v1.VolumeMount](&container.VolumeMounts, vm, func(v v1.VolumeMount) string {
		return v.Name
	})

	pai.InjectArray[v1.VolumeMount](&initContainer.VolumeMounts, vm, func(v v1.VolumeMount) string {
		return v.Name
	})
	return nil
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

const GitInitCloneDir = "/workspace"

func (r *VolcanoJobProvider) injectGitInitContainer(ctx context.Context,
	job *paiv1beta1.Job, role *paiv1beta1.JobRole, task *batchv1alpha1.TaskSpec,
	config paiv1beta1.StorageProviderConfig, intovolname string,
) error {
	initcontainer := getOrCreateInitContainer(task, "git-init")
	initcontainer.WorkingDir = GitInitCloneDir
	initcontainer.VolumeMounts = append(initcontainer.VolumeMounts, v1.VolumeMount{
		Name: intovolname, MountPath: GitInitCloneDir,
	})
	return completedGitContainer(initcontainer, config, r.Images.Git)
}
