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
	"encoding/json"
	"errors"
	"net"
	"strconv"
	"strings"

	"github.com/go-logr/logr"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/client-go/tools/record"
	"kubegems.io/pai/pkg/apis/pai"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
	"sigs.k8s.io/controller-runtime/pkg/source"
	schedulingv1beta1 "volcano.sh/apis/pkg/apis/scheduling/v1beta1"
)

type VisualConfigReconciler struct {
	PaiNamespace  string
	Client        client.Client
	EventRecorder record.EventRecorder
	logr.Logger
	*IngressOptions
	Options *Options
}

const (
	VisualConfigIngressHostsAnnotation    = "visualconfig.kubegems.io/ingress-hosts"
	VisualConfigIngressHostPortAnnotation = "visualconfig.kubegems.io/ingress-host-port"
	VisualConfigForJobLabel               = "visualconfig.kubegems.io/for-job"
	// 2023-11-27: 添加控制节点优先选项，即优先将vc的pod调度到非gpu节点，默认启用，当这个label为yes时，不启用
	VisualConfigDisableCtrlNodePrefered = "visualconfig.kubegems.io/disable-ctrl-node-preferred"

	HostForTFBoard      = "tensorboard"
	HostForPortExposure = "portExposure"

	StatusPaused    = "paused"
	StatusPartReady = "part-ready"
	StatusReady     = "ready"
	StatusPending   = "pending"
	StatusFailed    = "failed"
)

func (r *VisualConfigReconciler) SetupController(_ context.Context, mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&paiv1beta1.VisualConfig{}).
		// 监听deployment状态变化，更新visualconfig的状态
		Watches(&source.Kind{Type: &schedulingv1beta1.PodGroup{}}, &handler.EnqueueRequestForOwner{
			IsController: true,
			OwnerType:    &paiv1beta1.VisualConfig{},
		}).
		// 监听pai job 的变化，更新visualconfig的状态
		Watches(&source.Kind{Type: &paiv1beta1.Job{}}, handler.EnqueueRequestsFromMapFunc(r.mapJobFn)).
		Complete(
			NewBetterReconciler[*paiv1beta1.VisualConfig](r, mgr, func(bro *BetterReconcilerOptions) {
				bro.skipSetMessage = true
			}),
		)
}

func (r *VisualConfigReconciler) mapJobFn(obj client.Object) []reconcile.Request {
	job, ok := obj.(*paiv1beta1.Job)
	if !ok {
		return nil
	}
	var vcList paiv1beta1.VisualConfigList
	r.Client.List(context.TODO(), &vcList, client.MatchingLabels(map[string]string{
		VisualConfigForJobLabel: job.Name,
	}))
	reqs := []reconcile.Request{}
	for _, vc := range vcList.Items {
		reqs = append(reqs, reconcile.Request{
			NamespacedName: client.ObjectKey{
				Name:      vc.Name,
				Namespace: vc.Namespace,
			},
		})
	}
	return reqs
}

func vcCommonLabels(obj *paiv1beta1.VisualConfig) map[string]string {
	return map[string]string{
		"visualconfig": scopedTfboardName(obj),
		"app":          "tensorboard",
	}
}

func scopedTfboardName(obj *paiv1beta1.VisualConfig) string {
	return EncodeToK8sName("vc-" + obj.Name)
}

func scopedPortExposureName(obj *paiv1beta1.VisualConfig) string {
	return EncodeToK8sName("vcp-" + obj.Name)
}

func (r *VisualConfigReconciler) hostWithPrefix(host string) string {
	_, port, _ := net.SplitHostPort(r.IngressOptions.BaseHost)
	prefix := "http://"
	realAddr := host
	if r.IngressOptions.SecretName != "" {
		prefix = "https://"
	}
	if !strings.HasPrefix(host, prefix) {
		realAddr = prefix + host
	}
	if port != "" && !strings.HasSuffix(realAddr, ":"+port) {
		realAddr = realAddr + ":" + port
	}
	return realAddr
}

func (r *VisualConfigReconciler) isTfBoard(obj *paiv1beta1.VisualConfig) bool {
	if obj.Spec.TensorBoardSpec != nil {
		return obj.Spec.TensorBoardSpec.Enabled
	}
	return false
}

func (r *VisualConfigReconciler) isPortExposure(obj *paiv1beta1.VisualConfig) bool {
	if obj.Spec.PortExposureSpec != nil {
		return obj.Spec.PortExposureSpec.Enabled
	}
	return false
}

func GetVisualConfigOwnerOrDefault(vc *paiv1beta1.VisualConfig) metav1.OwnerReference {
	ownerkind := paiv1beta1.SchemeGroupVersion.WithKind("Job")
	if owner := GetOwner(vc, ownerkind); owner != nil {
		return *owner
	}
	return metav1.OwnerReference{APIVersion: ownerkind.GroupVersion().Identifier(), Kind: ownerkind.Kind, Name: vc.Name}
}

func (r *VisualConfigReconciler) getOwnerJob(ctx context.Context, obj *paiv1beta1.VisualConfig) (*paiv1beta1.Job, error) {
	var job paiv1beta1.Job
	ref := GetVisualConfigOwnerOrDefault(obj)
	if err := r.Client.Get(ctx, client.ObjectKey{Name: ref.Name, Namespace: obj.Namespace}, &job); err != nil {
		return nil, err
	}
	return &job, nil
}

func (r *VisualConfigReconciler) getPvc(ctx context.Context, job *paiv1beta1.Job, obj *paiv1beta1.VisualConfig) (*corev1.PersistentVolumeClaim, error) {
	pvc := corev1.PersistentVolumeClaim{}
	err := r.Client.Get(ctx, client.ObjectKey{
		Name:      obj.Spec.TensorBoardSpec.PVCReference.Name,
		Namespace: r.PaiNamespace,
	}, &pvc)
	return &pvc, err
}

func (r *VisualConfigReconciler) setOwnerReference(owner *paiv1beta1.Job, obj *paiv1beta1.VisualConfig) (modified bool, err error) {
	var exist bool
	for _, owr := range obj.GetOwnerReferences() {
		if *owr.Controller {
			if owr.APIVersion == obj.APIVersion && owr.Name == owner.GetName() && owr.Kind == owner.Kind {
				exist = true
				break
			} else {
				err = errors.New("visualconfig should not have more than one controller owner")
			}
		}
	}
	if !exist {
		err = controllerutil.SetControllerReference(owner, obj, r.Client.Scheme())
		modified = true
	}
	return
}

func (r *VisualConfigReconciler) Sync(ctx context.Context, obj *paiv1beta1.VisualConfig) error {
	// 找owner关联的job, 如果job不存在，则直接返回

	// TENSORBOARD 流程
	// 找到job关联的pvc, 如果pvc不存在，则直接返回
	// 创建podgroup, 使用job的queueName和priorityName
	// 创建或者更新 deployment
	// 创建或者更新 tensorboard service
	// 创建或者更新 tensorboard ingress
	// 更新 visualconfig 的状态

	// PORTEXPOSURE 流程
	// 2023-09-08: update add portExposure
	// 创建或者更新 service，通过selector关联
	// 创建或者更新 ingress
	// 更新 portExposure状态

	logger := r.Logger.WithValues("visualconfig", obj.Name)

	updateReason := func(status, reason string, tfReady, peReady bool, hosts map[string]ingressInfo) {
		obj.Status.Status = status
		obj.Status.Message = reason
		if r.isTfBoard(obj) {
			if vhost, ok := hosts[HostForTFBoard]; ok {
				obj.Status.TensorBoardStatus.Host = r.hostWithPrefix(vhost.host)
				obj.Status.TensorBoardStatus.Ready = tfReady
			} else {
				obj.Status.TensorBoardStatus.Host = ""
				obj.Status.TensorBoardStatus.Ready = tfReady
			}
		}
		if r.isPortExposure(obj) {
			if vhost, ok := hosts[HostForPortExposure]; ok {
				var states []paiv1beta1.PortExposureState
				if len(vhost.paths) > 0 {
					for name, path := range vhost.paths {
						states = append(states, paiv1beta1.PortExposureState{
							Name: name,
							URL:  r.hostWithPrefix(vhost.host) + path,
						})
					}
				} else {
					states = append(states, paiv1beta1.PortExposureState{
						Name: "default",
						URL:  r.hostWithPrefix(vhost.host),
					})
				}
				obj.Status.PortExposureStatus.PortStates = states
				obj.Status.PortExposureStatus.Ready = peReady
			} else {
				obj.Status.PortExposureStatus.PortStates = []paiv1beta1.PortExposureState{}
				obj.Status.PortExposureStatus.Ready = peReady
			}
		}
		r.Client.Status().Update(ctx, obj)
	}

	if obj.Spec.Paused {
		updateReason(StatusPaused, "", false, false, nil)
		// require event rabc
		// r.EventRecorder.AnnotatedEventf(obj, nil, "Normal", "Paused", "VisualConfig %s is paused", obj.Name)
		return r.RemoveSubResources(ctx, obj)
	}
	var tfpvc *corev1.PersistentVolumeClaim

	owner, err := r.getOwnerJob(ctx, obj)
	if err != nil || owner == nil {
		updateReason(StatusFailed, "no matching owner job found", false, false, nil)
		return err
	}

	if r.isTfBoard(obj) {
		pvc, err := r.getPvc(ctx, owner, obj)
		if err != nil {
			updateReason(StatusFailed, "tensorboard spec enabled, but no matching pvc found", false, false, nil)
			return err
		}
		tfpvc = pvc
	}

	// 为obj注入关联的job的label
	labelChanged := false
	if obj.Labels[VisualConfigForJobLabel] != owner.GetName() {
		obj.Labels = labels.Merge(obj.Labels, map[string]string{VisualConfigForJobLabel: owner.GetName()})
		labelChanged = true
	}

	// 为obj注入owner reference
	ownerChanged, err := r.setOwnerReference(owner, obj)
	if err != nil {
		return err
	}

	// 为obj注入ingress信息
	ingressInfos, annotationChanged, err := r.generateIngress(obj, r.IngressOptions.ClassName, r.IngressOptions.SecretName)
	if err != nil {
		logger.Info("generate ingress faield", "err", err)
		return err
	}

	if labelChanged || ownerChanged || annotationChanged {
		logger.Info("update visualconfig info", "labelChanged", labelChanged, "ownerChanged", ownerChanged, "annotationChanged", annotationChanged)
		return r.Client.Update(ctx, obj)
	}

	if r.isTfBoard(obj) {
		peReady := obj.Status.PortExposureStatus.Ready
		if _, err := r.syncPodGroup(ctx, obj, owner); err != nil {
			logger.Info("sync podgroup failed", "err", err)
			updateReason(StatusFailed, "apply podgroup for tensorboard failed", false, peReady, ingressInfos)
			return err
		}

		if _, err := r.syncWorkload(ctx, obj, tfpvc, owner); err != nil {
			logger.Info("sync workload failed", "err", err)
			updateReason(StatusFailed, "apply deployment for tensorboard failed", false, peReady, ingressInfos)
			return err
		}
	}

	if _, err := r.syncService(ctx, obj); err != nil {
		logger.Info("sync service failed", "err", err)
		updateReason(StatusFailed, "apply service failed", false, false, ingressInfos)
		return err
	}

	if _, err := r.syncIngress(ctx, obj, ingressInfos); err != nil {
		logger.Info("sync ingress failed", err, err)
		updateReason(StatusFailed, "apply ingress failed", false, false, ingressInfos)
		return err
	}

	peReadyz := false
	tfReadyz := false
	tfReason := ""
	if r.isPortExposure(obj) {
		peReadyz = true
	}
	if r.isTfBoard(obj) {
		reason, err := func() (string, error) {
			var pg schedulingv1beta1.PodGroup
			if err := r.Client.Get(ctx, client.ObjectKey{
				Name:      scopedTfboardName(obj),
				Namespace: r.PaiNamespace,
			}, &pg); err != nil {
				return "PodGroup for tensorboard not ready", errors.New("PodGroup for tensorboard not ready")
			}
			if pg.Status.Phase != schedulingv1beta1.PodGroupRunning {
				return "tensorboard's PodGroup phase is not running, now is " + string(pg.Status.Phase), nil
			}
			var dep appsv1.Deployment
			if err := r.Client.Get(ctx, client.ObjectKey{
				Name:      scopedTfboardName(obj),
				Namespace: r.PaiNamespace,
			}, &dep); err != nil {
				return "tensorboard's Deployment is missing", err
			}
			if dep.Status.ReadyReplicas == 0 {
				return "tensorboard's workload is creating", nil
			} else {
				if dep.Status.ReadyReplicas != dep.Status.Replicas {
					return "tensorboard's workload is not ready", nil
				}
			}
			return "ready", nil
		}()
		if err != nil {
			tfReadyz = false
			tfReason = reason
		} else {
			tfReadyz = reason == "ready"
			tfReason = reason
		}
	}
	st := StatusPending
	switch {
	case !r.isTfBoard(obj) && !r.isPortExposure(obj):
		st = StatusPending
	case r.isTfBoard(obj) && !r.isPortExposure(obj):
		if tfReadyz {
			st = StatusReady
		} else {
			st = StatusPending
		}
	case !r.isTfBoard(obj) && r.isPortExposure(obj):
		if peReadyz {
			st = StatusReady
		} else {
			st = StatusPending
		}
	case r.isTfBoard(obj) && r.isPortExposure(obj):
		switch {
		case !tfReadyz && !peReadyz:
			st = StatusPending
		case tfReadyz && !peReadyz:
			st = StatusPartReady
		case !tfReadyz && peReadyz:
			st = StatusPartReady
		case tfReadyz && peReadyz:
			st = StatusReady
		}
	}
	updateReason(st, tfReason, tfReadyz, peReadyz, ingressInfos)
	return nil
}

func (r *VisualConfigReconciler) Remove(ctx context.Context, obj *paiv1beta1.VisualConfig) error {
	if e := r.RemoveSubResources(ctx, obj); e != nil {
		return e
	}
	return client.IgnoreNotFound(r.Client.Delete(ctx, obj))
}

func (r *VisualConfigReconciler) RemoveSubResources(ctx context.Context, obj *paiv1beta1.VisualConfig) error {
	// 1. 删除 ingress
	// 2. 删除 service
	// 3. 删除 deployment
	// 4. 删除 podgroup

	if e := client.IgnoreNotFound(r.Client.Delete(ctx, &networkingv1.Ingress{
		ObjectMeta: metav1.ObjectMeta{
			Name:      scopedTfboardName(obj),
			Namespace: r.PaiNamespace,
		},
	})); e != nil {
		return e
	}
	if e := client.IgnoreNotFound(r.Client.Delete(ctx, &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      scopedTfboardName(obj),
			Namespace: r.PaiNamespace,
		},
	})); e != nil {
		return e
	}
	if e := client.IgnoreNotFound(r.Client.Delete(ctx, &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      scopedTfboardName(obj),
			Namespace: r.PaiNamespace,
		},
	})); e != nil {
		return e
	}
	if e := client.IgnoreNotFound(r.Client.Delete(ctx, &schedulingv1beta1.PodGroup{
		ObjectMeta: metav1.ObjectMeta{
			Name:      scopedTfboardName(obj),
			Namespace: r.PaiNamespace,
		},
	})); e != nil {
		return e
	}
	if e := client.IgnoreNotFound(r.Client.Delete(ctx, &networkingv1.Ingress{
		ObjectMeta: metav1.ObjectMeta{
			Name:      scopedPortExposureName(obj),
			Namespace: r.PaiNamespace,
		},
	})); e != nil {
		return e
	}
	if e := client.IgnoreNotFound(r.Client.Delete(ctx, &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      scopedPortExposureName(obj),
			Namespace: r.PaiNamespace,
		},
	})); e != nil {
		return e
	}
	return nil
}

func (r *VisualConfigReconciler) syncPodGroup(ctx context.Context, obj *paiv1beta1.VisualConfig, job *paiv1beta1.Job) (controllerutil.OperationResult, error) {
	minResources := corev1.ResourceList{
		corev1.ResourceCPU:                obj.Spec.TensorBoardSpec.Resources.Requests[corev1.ResourceCPU],
		corev1.ResourceMemory:             obj.Spec.TensorBoardSpec.Resources.Requests[corev1.ResourceMemory],
		corev1.ResourcePods:               resource.MustParse("1"),
		corev1.ResourceRequestsCPU:        obj.Spec.TensorBoardSpec.Resources.Requests[corev1.ResourceCPU],
		corev1.ResourceRequestsMemory:     obj.Spec.TensorBoardSpec.Resources.Requests[corev1.ResourceMemory],
		corev1.ResourceLimitsCPU:          obj.Spec.TensorBoardSpec.Resources.Limits[corev1.ResourceCPU],
		corev1.ResourceLimitsMemory:       obj.Spec.TensorBoardSpec.Resources.Limits[corev1.ResourceMemory],
		corev1.ResourceName("count/pods"): resource.MustParse("1"),
	}
	pgSpec := schedulingv1beta1.PodGroupSpec{
		MinMember:         1,
		Queue:             job.Spec.QueueName,
		PriorityClassName: job.Spec.PriorityName,
		MinResources:      &minResources,
	}
	pg := &schedulingv1beta1.PodGroup{
		ObjectMeta: metav1.ObjectMeta{
			Name:      scopedTfboardName(obj),
			Namespace: r.PaiNamespace,
		},
	}
	return controllerutil.CreateOrUpdate(ctx, r.Client, pg, func() error {
		pg.Spec = pgSpec
		pg.Labels = labels.Merge(pg.Labels, vcCommonLabels(obj))
		return controllerutil.SetControllerReference(obj, pg, r.Client.Scheme())
	})
}

func (r *VisualConfigReconciler) syncWorkload(ctx context.Context,
	obj *paiv1beta1.VisualConfig, pvc *corev1.PersistentVolumeClaim, job *paiv1beta1.Job,
) (controllerutil.OperationResult, error) {
	tbport := func() int32 {
		if obj.Spec.TensorBoardSpec.Port != 0 {
			return obj.Spec.TensorBoardSpec.Port
		}
		return 6006
	}()
	logdir := func() string {
		if obj.Spec.TensorBoardSpec.LogDir != "" {
			return obj.Spec.TensorBoardSpec.LogDir
		}
		return "/logs"
	}()
	command := func() []string {
		if len(obj.Spec.TensorBoardSpec.Command) != 0 {
			return obj.Spec.TensorBoardSpec.Command
		}
		return []string{
			"tensorboard",
			"--bind_all",
			"--detect_file_replacement",
			"true",
			"--logdir",
			logdir,
			"--port",
			strconv.Itoa(int(tbport)),
		}
	}()
	image := func() string {
		if obj.Spec.TensorBoardSpec.Image != "" {
			return obj.Spec.TensorBoardSpec.Image
		}
		return r.Options.Images.Ternsorboard
	}()
	deploy := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      scopedTfboardName(obj),
			Namespace: r.PaiNamespace,
		},
	}
	deploySpec := appsv1.DeploymentSpec{
		Replicas: func() *int32 {
			i := int32(1)
			return &i
		}(),
		Selector: &metav1.LabelSelector{
			MatchLabels: vcCommonLabels(obj),
		},
		Template: corev1.PodTemplateSpec{
			ObjectMeta: metav1.ObjectMeta{
				Name:      scopedTfboardName(obj),
				Namespace: r.PaiNamespace,
				Labels:    vcCommonLabels(obj),
				Annotations: map[string]string{
					schedulingv1beta1.QueueNameAnnotationKey: job.Spec.QueueName,
					"scheduling.k8s.io/group-name":           scopedTfboardName(obj),
				},
			},
			Spec: corev1.PodSpec{
				Affinity: func() *corev1.Affinity {
					if obj.Labels[VisualConfigDisableCtrlNodePrefered] != "yes" {
						return &corev1.Affinity{
							NodeAffinity: &corev1.NodeAffinity{
								PreferredDuringSchedulingIgnoredDuringExecution: []corev1.PreferredSchedulingTerm{
									{
										Weight: 100,
										Preference: corev1.NodeSelectorTerm{
											MatchExpressions: []corev1.NodeSelectorRequirement{
												{
													Key:      pai.LabelNodeRoleManager,
													Operator: corev1.NodeSelectorOpIn,
													Values:   []string{"true"},
												},
											},
										},
									},
								},
							},
						}
					}
					return nil
				}(),
				SchedulerName: "volcano",
				Containers: []corev1.Container{
					{
						Name:            "tensorboard",
						Image:           image,
						ImagePullPolicy: obj.Spec.TensorBoardSpec.ImagePullPolicy,
						Env:             []corev1.EnvVar{{Name: "LOG_DIR", Value: logdir}},
						Ports:           []corev1.ContainerPort{{Name: "tensorboard", ContainerPort: tbport}},
						Resources:       obj.Spec.TensorBoardSpec.Resources,
						Command:         command,
						VolumeMounts: []corev1.VolumeMount{
							{
								Name:      "log-data",
								MountPath: obj.Spec.TensorBoardSpec.PVCReference.MountPath,
							},
						},
					},
				},
				RestartPolicy: corev1.RestartPolicyAlways,
				Volumes: []corev1.Volume{
					{
						Name: "log-data",
						VolumeSource: corev1.VolumeSource{
							PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
								ClaimName: pvc.Name,
								ReadOnly:  true,
							},
						},
					},
				},
			},
		},
	}
	return controllerutil.CreateOrUpdate(ctx, r.Client, deploy, func() error {
		deploy.Spec = deploySpec
		deploy.Labels = labels.Merge(deploy.Labels, vcCommonLabels(obj))
		return controllerutil.SetControllerReference(obj, deploy, r.Client.Scheme())
	})
}

func (r *VisualConfigReconciler) syncService(ctx context.Context, obj *paiv1beta1.VisualConfig) (controllerutil.OperationResult, error) {
	var (
		err error
		ret controllerutil.OperationResult
	)
	if r.isTfBoard(obj) {
		svc := &corev1.Service{
			ObjectMeta: metav1.ObjectMeta{
				Name:      scopedTfboardName(obj),
				Namespace: r.PaiNamespace,
			},
		}
		svcSpec := corev1.ServiceSpec{
			Selector: vcCommonLabels(obj),
			Ports: []corev1.ServicePort{
				{
					Name: "tensorboard",
					Port: obj.Spec.TensorBoardSpec.Port,
				},
			},
		}
		ret, err = controllerutil.CreateOrUpdate(ctx, r.Client, svc, func() error {
			svc.Spec = svcSpec
			svc.Labels = labels.Merge(svc.Labels, vcCommonLabels(obj))
			return controllerutil.SetControllerReference(obj, svc, r.Client.Scheme())
		})
	}
	if err != nil {
		return ret, err
	}
	if r.isPortExposure(obj) {
		svc := &corev1.Service{
			ObjectMeta: metav1.ObjectMeta{
				Name:      scopedPortExposureName(obj),
				Namespace: r.PaiNamespace,
			},
		}
		svcSpec := corev1.ServiceSpec{
			Selector: obj.Spec.PortExposureSpec.Selector,
			Ports:    obj.Spec.PortExposureSpec.Ports,
		}
		ret, err = controllerutil.CreateOrUpdate(ctx, r.Client, svc, func() error {
			svc.Spec = svcSpec
			svc.Labels = labels.Merge(svc.Labels, vcCommonLabels(obj))
			return controllerutil.SetControllerReference(obj, svc, r.Client.Scheme())
		})
	}
	return ret, err
}

func (r *VisualConfigReconciler) syncIngress(ctx context.Context, obj *paiv1beta1.VisualConfig, ings map[string]ingressInfo) (controllerutil.OperationResult, error) {
	for _, ingObj := range ings {
		ret, err := controllerutil.CreateOrUpdate(ctx, r.Client, ingObj.ing, func() error {
			ingObj.ing.Spec = ingObj.spec
			ingObj.ing.Labels = labels.Merge(ingObj.ing.Labels, vcCommonLabels(obj))
			return controllerutil.SetControllerReference(obj, ingObj.ing, r.Client.Scheme())
		})
		if err != nil {
			return ret, err
		}
	}
	return controllerutil.OperationResultCreated, nil
}

type ingressInfo struct {
	name  string
	host  string
	paths map[string]string
	ing   *networkingv1.Ingress
	spec  networkingv1.IngressSpec
}

func (r *VisualConfigReconciler) generateIngress(obj *paiv1beta1.VisualConfig, ingClass, tlsSecretName string) (map[string]ingressInfo, bool, error) {
	var (
		hosts        = make(map[string]string)
		ingressInfos = make(map[string]ingressInfo)
		needUpdate   bool
		ingressClass *string
	)
	basesetting := GetBaseIngressSetting(r.IngressOptions)
	baseHost, basePort := basesetting.BaseHost, basesetting.BasePort
	if obj.Annotations == nil {
		obj.Annotations = make(map[string]string)
	}
	if obj.Annotations[VisualConfigIngressHostsAnnotation] != "" {
		if err := json.Unmarshal([]byte(obj.Annotations[VisualConfigIngressHostsAnnotation]), &hosts); err != nil {
			r.Logger.Info("unmarshal ingress hosts annotation failed, will generate new hosts", "err", err)
		}
	}

	if r.isTfBoard(obj) && hosts[HostForTFBoard] == "" {
		hosts[HostForTFBoard] = IngressHost("vc", obj.Name, baseHost)
	}
	if r.isPortExposure(obj) && hosts[HostForPortExposure] == "" {
		hosts[HostForPortExposure] = IngressHost("vcp", obj.Name, baseHost)
	}
	hostsAnnotation, _ := json.Marshal(hosts)
	if obj.Annotations[VisualConfigIngressHostsAnnotation] != string(hostsAnnotation) || obj.Annotations[VisualConfigIngressHostPortAnnotation] != basePort {
		obj.Annotations[VisualConfigIngressHostsAnnotation] = string(hostsAnnotation)
		obj.Annotations[VisualConfigIngressHostPortAnnotation] = basePort
		r.Logger.Info(
			"update visualconfig, annotations changed ",
			"name", obj.Name,
			"originHosts", obj.Annotations[VisualConfigIngressHostsAnnotation],
			"newHosts", string(hostsAnnotation),
			"originPort", obj.Annotations[VisualConfigIngressHostPortAnnotation],
			"newPort", basePort,
		)
		needUpdate = true
	}
	if ingClass != "" {
		ingressClass = &ingClass
	}
	tlsSecret := func() []networkingv1.IngressTLS {
		v := []networkingv1.IngressTLS{}
		if tlsSecretName != "" {
			v = append(v, networkingv1.IngressTLS{
				SecretName: tlsSecretName,
				Hosts: func() []string {
					v := []string{}
					for _, h := range hosts {
						v = append(v, h)
					}
					return v
				}(),
			})
		}
		return v
	}()

	pt := networkingv1.PathTypeImplementationSpecific

	if r.isTfBoard(obj) {
		ingTfboard := &networkingv1.Ingress{
			ObjectMeta: metav1.ObjectMeta{
				Name:      scopedTfboardName(obj),
				Namespace: r.PaiNamespace,
			},
		}
		ingTfboardSpec := networkingv1.IngressSpec{
			TLS:              tlsSecret,
			IngressClassName: ingressClass,
			Rules: []networkingv1.IngressRule{
				{
					Host: hosts[HostForTFBoard],
					IngressRuleValue: networkingv1.IngressRuleValue{
						HTTP: &networkingv1.HTTPIngressRuleValue{
							Paths: []networkingv1.HTTPIngressPath{
								{
									Path:     "/",
									PathType: &pt,
									Backend: networkingv1.IngressBackend{
										Service: &networkingv1.IngressServiceBackend{
											Name: scopedTfboardName(obj),
											Port: networkingv1.ServiceBackendPort{
												Number: obj.Spec.TensorBoardSpec.Port,
											},
										},
									},
								},
							},
						},
					},
				},
			},
		}
		ingressInfos[HostForTFBoard] = ingressInfo{
			name: HostForTFBoard,
			host: hosts[HostForTFBoard],
			ing:  ingTfboard,
			spec: ingTfboardSpec,
		}
	}
	if r.isPortExposure(obj) {
		ingPortExposure := &networkingv1.Ingress{
			ObjectMeta: metav1.ObjectMeta{
				Name:      scopedPortExposureName(obj),
				Namespace: r.PaiNamespace,
			},
		}

		pathMap := make(map[string]string)
		paths := func() []networkingv1.HTTPIngressPath {
			if len(obj.Spec.PortExposureSpec.Ports) == 1 {
				return []networkingv1.HTTPIngressPath{
					{
						Path:     "/",
						PathType: &pt,
						Backend: networkingv1.IngressBackend{
							Service: &networkingv1.IngressServiceBackend{
								Name: scopedPortExposureName(obj),
								Port: networkingv1.ServiceBackendPort{
									Number: obj.Spec.PortExposureSpec.Ports[0].Port,
								},
							},
						},
					},
				}
			}
			thepaths := []networkingv1.HTTPIngressPath{}
			for _, poe := range obj.Spec.PortExposureSpec.Ports {
				pathMap[poe.Name] = "/" + poe.Name
				thepaths = append(thepaths, networkingv1.HTTPIngressPath{
					Path:     "/" + poe.Name,
					PathType: &pt,
					Backend: networkingv1.IngressBackend{
						Service: &networkingv1.IngressServiceBackend{
							Name: scopedPortExposureName(obj),
							Port: networkingv1.ServiceBackendPort{
								Number: poe.Port,
							},
						},
					},
				})
			}
			return thepaths
		}()
		ingPortExposureSpec := networkingv1.IngressSpec{
			TLS:              tlsSecret,
			IngressClassName: ingressClass,
			Rules: []networkingv1.IngressRule{
				{
					Host: hosts[HostForPortExposure],
					IngressRuleValue: networkingv1.IngressRuleValue{
						HTTP: &networkingv1.HTTPIngressRuleValue{
							Paths: paths,
						},
					},
				},
			},
		}
		ingressInfos[HostForPortExposure] = ingressInfo{
			name:  HostForPortExposure,
			host:  hosts[HostForPortExposure],
			paths: pathMap,
			ing:   ingPortExposure,
			spec:  ingPortExposureSpec,
		}
	}
	return ingressInfos, needUpdate, nil
}
