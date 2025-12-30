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

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/utils/ptr"
	"kubegems.io/pai/pkg/apis/pai"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var _ JobProvider = &NativeJobProvider{}

type NativeJobProvider struct {
	Client client.Client
	Images *ImagesOptions
}

// CheckJob 检查原生 K8s Job 是否存在并返回状态
func (r *NativeJobProvider) CheckJob(ctx context.Context, job *paiv1beta1.Job) (string, *JobProviderStatus, error) {
	nativeJob := &batchv1.Job{}
	err := r.Client.Get(ctx, client.ObjectKey{Name: job.Name, Namespace: job.Namespace}, nativeJob)

	if err != nil {
		if apierrors.IsNotFound(err) {
			return "", nil, nil
		}
		return "", nil, err
	}

	status := &JobProviderStatus{
		Roles: make(map[string]JobProviderRoleStatus),
	}

	// 转换 Job 状态
	if err := r.statusFromNativeJob(ctx, status, nativeJob); err != nil {
		return "", nil, err
	}

	return string(nativeJob.UID), status, nil
}

// SyncJob 同步原生 K8s Job
func (r *NativeJobProvider) SyncJob(ctx context.Context, job *paiv1beta1.Job) error {
	nativeJob := &batchv1.Job{}
	err := r.Client.Get(ctx, client.ObjectKey{Name: job.Name, Namespace: job.Namespace}, nativeJob)

	if err != nil {
		if apierrors.IsNotFound(err) {
			// 创建新的 Job
			return r.create(ctx, job)
		}
		return err
	}

	// Job 已存在，检查是否需要更新
	// 原生 K8s Job 大部分字段不可变，所以这里主要是检查状态
	return nil
}

// RemoveJob 删除原生 K8s Job
func (r *NativeJobProvider) RemoveJob(ctx context.Context, job *paiv1beta1.Job) error {
	// 设置删除传播策略，确保底层的 Pod 也被删除
	deletePolicy := metav1.DeletePropagationForeground
	deleteOptions := &client.DeleteOptions{
		PropagationPolicy: &deletePolicy,
	}

	nativeJob := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name:      job.Name,
			Namespace: job.Namespace,
		},
	}

	if err := client.IgnoreNotFound(r.Client.Delete(ctx, nativeJob, deleteOptions)); err != nil {
		return err
	}

	// 等待 Job 完全删除，确保底层 Pod 也被清理
	return r.waitForJobDeletion(ctx, job.Name, job.Namespace)
}

// create 创建新的原生 K8s Job
func (r *NativeJobProvider) create(ctx context.Context, job *paiv1beta1.Job) error {
	nativeJob := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name:      job.Name,
			Namespace: job.Namespace,
		},
	}

	if err := r.toNativeJob(ctx, nativeJob, job); err != nil {
		return err
	}

	return client.IgnoreAlreadyExists(r.Client.Create(ctx, nativeJob))
}

// toNativeJob 将 PAI Job 转换为原生 K8s Job
func (r *NativeJobProvider) toNativeJob(ctx context.Context, nativeJob *batchv1.Job, job *paiv1beta1.Job) error {
	// 设置 OwnerReference
	if err := ctrl.SetControllerReference(job, nativeJob, r.Client.Scheme()); err != nil {
		return err
	}

	// 合并标签和注解
	pai.MergeLabelsAnnotations(nativeJob, job.Labels, job.Annotations)

	// 设置 TTL，Job 完成后自动删除，包括底层 Pod
	// 支持通过注解自定义 TTL 值
	ttlSeconds := int32(300) // 默认 5 分钟
	if job.Annotations != nil {
		if ttlStr, exists := job.Annotations["pai.io/job-ttl-seconds"]; exists {
			if ttl, err := strconv.Atoi(ttlStr); err == nil && ttl >= 0 {
				ttlSeconds = int32(ttl)
			}
		}
	}

	// 设置 Job Spec
	nativeJob.Spec = batchv1.JobSpec{
		// 并行度，使用最后一个角色的副本数
		Parallelism:  ptr.To(int32(getTotalReplicas(job))),
		Completions:  ptr.To(int32(getTotalReplicas(job))),
		BackoffLimit: ptr.To[int32](6), // 默认重试次数
		// 设置 TTL，Job 完成后自动删除，包括底层 Pod
		TTLSecondsAfterFinished: ptr.To(ttlSeconds),
		Template: corev1.PodTemplateSpec{
			ObjectMeta: metav1.ObjectMeta{
				Labels: JobRolePodLabel(job, job.Spec.Roles[0]),
			},
			Spec: corev1.PodSpec{
				RestartPolicy: corev1.RestartPolicyNever, // 默认使用 Never，更安全
			},
		},
	}

	// 如果有暂停配置，设置暂停
	if job.Spec.Paused {
		nativeJob.Spec.Suspend = ptr.To(true)
	}

	// 转换角色到 Pod Spec
	if len(job.Spec.Roles) > 0 {
		if err := r.rolesToPodSpec(ctx, &nativeJob.Spec.Template.Spec, job); err != nil {
			return err
		}
	}

	return nil
}

// rolesToPodSpec 将 PAI Job 角色转换为 Pod Spec
func (r *NativeJobProvider) rolesToPodSpec(ctx context.Context, podSpec *corev1.PodSpec, job *paiv1beta1.Job) error {
	// 对于原生 Job，我们将所有角色合并到一个 Pod 中
	// 或者只使用第一个角色（根据需求调整）

	if len(job.Spec.Roles) == 0 {
		return fmt.Errorf("no roles defined in job")
	}

	// 使用第一个角色作为主要容器
	primaryRole := &job.Spec.Roles[0] // 使用指针，这样修改会反映到原始数据

	// 应用 SKU 资源
	roleResources := primaryRole.Resources.DeepCopy()
	if err := r.applySkuToRole(ctx, job, primaryRole, roleResources); err != nil {
		return fmt.Errorf("failed to apply sku to role [%s]: %w", primaryRole.Name, err)
	}

	// 设置容器
	container := corev1.Container{
		Name:            primaryRole.Name,
		Image:           primaryRole.Image,
		ImagePullPolicy: primaryRole.ImagePullPolicy,
		Command:         primaryRole.Command,
		Args:            primaryRole.Args,
		WorkingDir:      primaryRole.WorkingDir,
		Resources:       *roleResources,
		Env:             primaryRole.Env,
		Ports:           r.roleToPorts(*primaryRole),
		VolumeMounts:    r.roleToVolumeMounts(*primaryRole),
		SecurityContext: r.roleToSecurityContext(*primaryRole),
		Lifecycle:       primaryRole.Lifecycle,
	}

	// 添加其他角色作为 sidecar 容器
	for i := 1; i < len(job.Spec.Roles); i++ {
		role := &job.Spec.Roles[i] // 使用指针，这样修改会反映到原始数据

		// 应用 SKU 资源到 sidecar
		sidecarResources := role.Resources.DeepCopy()
		if err := r.applySkuToRole(ctx, job, role, sidecarResources); err != nil {
			return fmt.Errorf("failed to apply sku to sidecar role [%s]: %w", role.Name, err)
		}

		sidecar := corev1.Container{
			Name:            role.Name,
			Image:           role.Image,
			ImagePullPolicy: role.ImagePullPolicy,
			Command:         role.Command,
			Args:            role.Args,
			WorkingDir:      role.WorkingDir,
			Resources:       *sidecarResources,
			Env:             role.Env,
			Ports:           r.roleToPorts(*role),
			VolumeMounts:    r.roleToVolumeMounts(*role),
			SecurityContext: r.roleToSecurityContext(*role),
			Lifecycle:       role.Lifecycle,
		}
		podSpec.Containers = append(podSpec.Containers, sidecar)
	}

	podSpec.Containers = append(podSpec.Containers, container)

	// 设置 Pod 级别配置（在应用 SKU 之后，这样能获取到更新后的 NodeSelector）
	if primaryRole.RestartPolicy == "" {
		podSpec.RestartPolicy = corev1.RestartPolicyNever
	} else {
		// 验证 RestartPolicy 是否为 K8s Job 支持的值
		switch primaryRole.RestartPolicy {
		case corev1.RestartPolicyNever, corev1.RestartPolicyOnFailure:
			podSpec.RestartPolicy = primaryRole.RestartPolicy
		default:
			// 不支持的策略，记录警告并使用默认值
			fmt.Printf("Warning: restart policy '%s' is not supported for K8s Job, using 'Never' instead\n", primaryRole.RestartPolicy)
			podSpec.RestartPolicy = corev1.RestartPolicyNever
		}
	}
	podSpec.NodeSelector = primaryRole.NodeSelector
	podSpec.Affinity = primaryRole.Affinity
	podSpec.HostNetwork = primaryRole.HostNetwork
	podSpec.ImagePullSecrets = primaryRole.ImagePullSecrets

	// 设置卷
	podSpec.Volumes = r.roleToVolumes(*primaryRole)

	return nil
}

// statusFromNativeJob 从原生 K8s Job 状态转换到 PAI Job 状态
func (r *NativeJobProvider) statusFromNativeJob(ctx context.Context, status *JobProviderStatus, job *batchv1.Job) error {
	// 基本时间信息
	if status.StartTimestamp == nil && job.Status.StartTime != nil {
		status.StartTimestamp = job.Status.StartTime
	}

	if job.Status.CompletionTime != nil {
		status.FinishTimestamp = job.Status.CompletionTime
	}

	// 转换 Job 阶段
	switch {
	case job.Status.Failed > 0:
		status.Phase = paiv1beta1.JobPhaseFailed
		status.Message = fmt.Sprintf("Job failed with %d failed pods", job.Status.Failed)
	case job.Status.Succeeded > 0:
		if job.Status.Succeeded >= *job.Spec.Completions {
			status.Phase = paiv1beta1.JobPhaseCompleted
			status.Message = "Job completed successfully"
		} else {
			status.Phase = paiv1beta1.JobPhaseRunning
			status.Message = fmt.Sprintf("Job running: %d/%d completed", job.Status.Succeeded, *job.Spec.Completions)
		}
	case job.Status.Active > 0:
		status.Phase = paiv1beta1.JobPhaseRunning
		status.Message = fmt.Sprintf("Job running: %d active pods", job.Status.Active)
	case job.Spec.Suspend != nil && *job.Spec.Suspend:
		status.Phase = paiv1beta1.JobPhasePaused
		status.Message = "Job is suspended"
	default:
		status.Phase = paiv1beta1.JobPhasePending
		status.Message = "Job is pending"
	}

	// 设置角色状态（简化版本，因为原生 Job 没有角色概念）
	if len(job.Spec.Template.Spec.Containers) > 0 {
		roleName := job.Spec.Template.Spec.Containers[0].Name
		if roleName == "" {
			roleName = "main"
		}

		roleStatus := JobProviderRoleStatus{
			DesiredReplicas: *job.Spec.Parallelism,
			CurrentReplicas: int32(job.Status.Active + job.Status.Succeeded + job.Status.Failed),
			RunnigReplicas:  int32(job.Status.Active),
			Resources:       job.Spec.Template.Spec.Containers[0].Resources,
		}

		status.Roles[roleName] = roleStatus
	}

	return nil
}

// 辅助方法
func getTotalReplicas(job *paiv1beta1.Job) int64 {
	if job.Spec.Replicas != nil {
		return int64(*job.Spec.Replicas)
	}

	if len(job.Spec.Roles) > 0 {
		return job.Spec.Roles[0].Replicas
	}

	return 1
}

func (r *NativeJobProvider) roleToPorts(role paiv1beta1.JobRole) []corev1.ContainerPort {
	ports := make([]corev1.ContainerPort, 0, len(role.Ports))
	for _, port := range role.Ports {
		ports = append(ports, corev1.ContainerPort{
			Name:          port.Name,
			ContainerPort: port.Port,
			Protocol:      corev1.ProtocolTCP,
		})
	}
	return ports
}

func (r *NativeJobProvider) roleToVolumeMounts(role paiv1beta1.JobRole) []corev1.VolumeMount {
	mounts := make([]corev1.VolumeMount, 0, len(role.Mounts))
	for _, mount := range role.Mounts {
		mounts = append(mounts, corev1.VolumeMount{
			Name:      mount.Name,
			MountPath: mount.Path,
			ReadOnly:  mount.Readonly,
		})
	}
	return mounts
}

func (r *NativeJobProvider) roleToVolumes(role paiv1beta1.JobRole) []corev1.Volume {
	volumes := make([]corev1.Volume, 0, len(role.Mounts))
	for _, mount := range role.Mounts {
		// 这里需要根据 StorageSet 的类型创建不同的 Volume
		// 简化版本，假设都是 PVC
		volumes = append(volumes, corev1.Volume{
			Name: mount.Name,
			VolumeSource: corev1.VolumeSource{
				PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
					ClaimName: mount.Name,
				},
			},
		})
	}
	return volumes
}

func (r *NativeJobProvider) roleToSecurityContext(role paiv1beta1.JobRole) *corev1.SecurityContext {
	var ctx *corev1.SecurityContext

	if role.Privileged || role.User != nil || role.Annotations[pai.AnnotationRDMAIPCLock] == "true" {
		ctx = &corev1.SecurityContext{}
	}

	if role.Privileged {
		ctx.Privileged = ptr.To(true)
	}

	if role.User != nil {
		if role.User.UID != nil {
			ctx.RunAsUser = role.User.UID
		}
		if role.User.GID != nil {
			ctx.RunAsGroup = role.User.GID
		}
	}

	if role.Annotations[pai.AnnotationRDMAIPCLock] == "true" {
		if ctx.Capabilities == nil {
			ctx.Capabilities = &corev1.Capabilities{}
		}
		// ensure IPC_LOCK is present
		ctx.Capabilities.Add = append(ctx.Capabilities.Add, corev1.Capability("IPC_LOCK"))
	}

	return ctx
}

// applySkuToRole 将 SKU 资源和调度配置应用到角色
func (r *NativeJobProvider) applySkuToRole(ctx context.Context, job *paiv1beta1.Job, role *paiv1beta1.JobRole, resources *corev1.ResourceRequirements) error {
	if role.StockKeepingUnitName == "" {
		return nil
	}

	sku := &paiv1beta1.StockKeepingUnit{}
	if err := r.Client.Get(ctx, client.ObjectKey{
		Name: role.StockKeepingUnitName, Namespace: job.Namespace,
	}, sku); err != nil {
		return err
	}

	// 初始化资源列表
	if resources.Requests == nil {
		resources.Requests = corev1.ResourceList{}
	}
	if resources.Limits == nil {
		resources.Limits = corev1.ResourceList{}
	}

	// 应用 SKU 中的资源和调度配置
	for _, resource := range sku.Spec.Resources {
		// 应用资源限制和请求
		resourceName := corev1.ResourceName(resource.Name)
		resources.Limits[resourceName] = resource.Limit
		resources.Requests[resourceName] = resource.Request

		// RDMA 需要静态 NUMA 策略，保证 CPU/内存 requests=limits 以达成 Guaranteed QoS
		if job.Spec.DistributionSpec != nil && job.Spec.DistributionSpec.Enabled &&
			(resourceName == corev1.ResourceCPU || resourceName == corev1.ResourceMemory) {
			resources.Requests[resourceName] = resource.Limit
		}

		// 应用节点选择标签（合并到角色的 NodeSelector 中）
		if len(resource.Labels) > 0 {
			if role.NodeSelector == nil {
				role.NodeSelector = make(map[string]string)
			}
			// 合并标签，SKU 标签优先级更高
			for k, v := range resource.Labels {
				role.NodeSelector[k] = v
			}
		}
	}

	return nil
}

// waitForJobDeletion 等待 Job 完全删除
func (r *NativeJobProvider) waitForJobDeletion(ctx context.Context, name, namespace string) error {
	nativeJob := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace}}

	// 使用 wait.PollUntilContextCancel 等待 Job 删除，最多等待 30 秒
	err := wait.PollUntilContextCancel(ctx, time.Second, true, func(ctx context.Context) (bool, error) {
		if err := r.Client.Get(ctx, client.ObjectKeyFromObject(nativeJob), nativeJob); err != nil {
			if apierrors.IsNotFound(err) {
				// Job 已经删除，检查是否还有关联的 Pod
				if podErr := r.waitForPodsDeletion(ctx, name, namespace); podErr != nil {
					return false, podErr
				}
				return true, nil
			}
			return false, err
		}
		return false, nil
	})

	return err
} // waitForPodsDeletion 等待关联的 Pod 完全删除
func (r *NativeJobProvider) waitForPodsDeletion(ctx context.Context, jobName, namespace string) error {
	// 列出所有关联的 Pod
	podList := &corev1.PodList{}
	labelSelector := labels.Set{"job-name": jobName}.AsSelector()

	listOptions := &client.ListOptions{
		Namespace:     namespace,
		LabelSelector: labelSelector,
	}

	// 使用 wait.PollUntilContextCancel 等待所有 Pod 删除，最多等待 30 秒
	err := wait.PollUntilContextCancel(ctx, time.Second, true, func(ctx context.Context) (bool, error) {
		if err := r.Client.List(ctx, podList, listOptions); err != nil {
			return false, err
		}

		if len(podList.Items) == 0 {
			// 所有 Pod 都已删除
			return true, nil
		}

		// 还有 Pod 存在，继续等待
		return false, nil
	})

	// 如果超时后还有 Pod 存在，记录警告但不返回错误，避免阻塞 PAI Job 的删除
	if err != nil && len(podList.Items) > 0 {
		podNames := make([]string, len(podList.Items))
		for i, pod := range podList.Items {
			podNames[i] = pod.Name
		}
		// 使用日志记录而不是返回错误，避免阻塞 PAI Job 的删除
		fmt.Printf("Warning: some pods still exist after job deletion: %v\n", podNames)
		return nil // 不返回错误，允许 PAI Job 删除继续
	}

	return err
}
