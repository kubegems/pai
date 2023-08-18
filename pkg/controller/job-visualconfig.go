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
	"errors"
	"net"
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
}

const (
	VisualConfigIngressHostAnnotation     = "visualconfig.kubegems.io/ingress-host"
	VisualConfigIngressHostPortAnnotation = "visualconfig.kubegems.io/ingress-host-port"
	VisualConfigForJobLabel               = "visualconfig.kubegems.io/for-job"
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
			NewBetterReconciler[*paiv1beta1.VisualConfig](r, mgr),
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

func commonLabels(obj *paiv1beta1.VisualConfig) map[string]string {
	return map[string]string{
		"visualconfig": scopedName(obj),
		"app":          "tensorboard",
	}
}

func tenantName(obj *paiv1beta1.VisualConfig) string {
	return obj.GetLabels()[pai.LabelTenant]
}

func scopedName(obj *paiv1beta1.VisualConfig) string {
	str := "vc-" + tenantName(obj) + "-" + obj.Name
	if len(str) > 64 {
		return str[:64]
	}
	return str
}

func (r *VisualConfigReconciler) Sync(ctx context.Context, obj *paiv1beta1.VisualConfig) error {
	// 首先回去关联的pvc，如果不存在关联的pvc，则直接返回
	// 然后去找owner关联的job, 如果job不存在，则直接返回
	// 创建podgroup, 使用job的queueName和priorityName
	// 创建或者更新 deployment
	// 创建或者更新 tensorboard service
	// 创建或者更新 tensorboard ingress
	// 更新 visualconfig 的状态

	updateReason := func(reason, host string) {
		prefix := "http://"
		if r.IngressOptions.SecretName != "" {
			prefix = "https://"
		}
		obj.Status.TensorBoardStatus.Reason = reason
		if !strings.HasPrefix(host, prefix) {
			host = prefix + host
		}
		obj.Status.TensorBoardStatus.Host = host
		r.Client.Status().Update(ctx, obj)
	}

	if obj.Spec.Paused {
		updateReason("paused", "")
		// require event rabc
		// r.EventRecorder.AnnotatedEventf(obj, nil, "Normal", "Paused", "VisualConfig %s is paused", obj.Name)
		return r.RemoveSubResources(ctx, obj)
	}
	var (
		pvc corev1.PersistentVolumeClaim
		job paiv1beta1.Job
	)
	tenantName := tenantName(obj)
	if tenantName == "" {
		return errors.New("visualconfig should have tenant label")
	}
	// TODO: jobname is tenant-jobname format, this may should not be hardcode
	jobName := tenantName + "-" + obj.Spec.OwnerRef.Name
	if obj.Spec.OwnerRef != nil {
		if err := r.Client.Get(ctx, client.ObjectKey{
			Name:      jobName,
			Namespace: r.PaiNamespace,
		}, &job); err != nil {
			obj.Status.TensorBoardStatus.Reason = "no matching job found"
			r.Client.Status().Update(ctx, obj)
			return err
		}
	}

	if err := r.Client.Get(ctx, client.ObjectKey{
		Name:      obj.Spec.PVCRef.Name,
		Namespace: r.PaiNamespace,
	}, &pvc); err != nil {
		obj.Status.TensorBoardStatus.Reason = "no matching pvc found"
		r.Client.Status().Update(ctx, obj)
		return err
	}

	needUpdate := false
	// 为vc生成ingress host， 保存在annotations 中
	if obj.Annotations == nil {
		obj.Annotations = make(map[string]string)
	}
	var ingHost, ingPort, ingRealHost string
	if obj.Annotations[VisualConfigIngressHostAnnotation] == "" || obj.Annotations[VisualConfigIngressHostPortAnnotation] == "" {
		baseHost, basePort, err := net.SplitHostPort(r.IngressOptions.BaseHost)
		if err != nil {
			return errors.New("invalid ingress basehost")
		}
		ingHost = IngressHost("vc", obj.Name, baseHost)
		ingPort = basePort
		obj.Annotations[VisualConfigIngressHostAnnotation] = ingHost
		obj.Annotations[VisualConfigIngressHostPortAnnotation] = ingPort
		needUpdate = true
	} else {
		ingHost = obj.Annotations[VisualConfigIngressHostAnnotation]
		ingPort = obj.Annotations[VisualConfigIngressHostPortAnnotation]
	}
	ingRealHost = ingHost + ":" + ingPort
	if obj.Labels[VisualConfigForJobLabel] != job.Name {
		obj.Labels = labels.Merge(obj.Labels, map[string]string{VisualConfigForJobLabel: job.Name})
		needUpdate = true
	}

	// 如果vc没有job这个owner, 就将job添加到vc的owner中, 这样job删除的时候，vc也会被gc
	var exist bool
	for _, owr := range obj.GetOwnerReferences() {
		if *owr.Controller {
			if owr.APIVersion == obj.APIVersion && owr.Name == job.Name && owr.Kind == job.Kind {
				exist = true
				break
			} else {
				return errors.New("visualconfig should not have more than one controller owner")
			}
		}
	}
	if !exist {
		if err := controllerutil.SetControllerReference(&job, obj, r.Client.Scheme()); err != nil {
			return err
		}
		needUpdate = true
	}
	if needUpdate {
		return r.Client.Update(ctx, obj)
	}

	if _, err := r.syncPodGroup(ctx, obj, &job); err != nil {
		updateReason("apply podgroup failed", ingRealHost)
		return err
	}

	if _, err := r.syncWorkload(ctx, obj, &pvc, &job); err != nil {
		updateReason("apply deployment failed", ingRealHost)
		return err
	}

	if _, err := r.syncService(ctx, obj); err != nil {
		updateReason("apply service failed", ingRealHost)
		return err
	}

	if _, err := r.syncIngress(ctx, obj, ingHost, r.IngressOptions.SecretName, r.IngressOptions.ClassName); err != nil {
		updateReason("apply ingress failed", ingRealHost)
		return err
	}

	var pg schedulingv1beta1.PodGroup
	if err := r.Client.Get(ctx, client.ObjectKey{
		Name:      scopedName(obj),
		Namespace: r.PaiNamespace,
	}, &pg); err != nil {
		updateReason("PodGroup not ready", ingRealHost)
		return errors.New("PodGroup not ready")
	}
	if pg.Status.Phase != schedulingv1beta1.PodGroupRunning {
		updateReason("PodGroup phase is not running, "+string(pg.Status.Phase), ingRealHost)
		return nil
	}
	var dep appsv1.Deployment
	if err := r.Client.Get(ctx, client.ObjectKey{
		Name:      scopedName(obj),
		Namespace: r.PaiNamespace,
	}, &dep); err != nil {
		updateReason("Deployment missing", ingRealHost)
		return err
	}
	if dep.Status.ReadyReplicas == 0 {
		updateReason("workload is creating", ingRealHost)
		return nil
	} else {
		if dep.Status.ReadyReplicas != dep.Status.Replicas {
			updateReason("workload is not ready", ingRealHost)
			return nil
		}
		updateReason("ready", ingRealHost)
	}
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
			Name:      scopedName(obj),
			Namespace: r.PaiNamespace,
		},
	})); e != nil {
		return e
	}
	if e := client.IgnoreNotFound(r.Client.Delete(ctx, &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      scopedName(obj),
			Namespace: r.PaiNamespace,
		},
	})); e != nil {
		return e
	}
	if e := client.IgnoreNotFound(r.Client.Delete(ctx, &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      scopedName(obj),
			Namespace: r.PaiNamespace,
		},
	})); e != nil {
		return e
	}
	if e := client.IgnoreNotFound(r.Client.Delete(ctx, &schedulingv1beta1.PodGroup{
		ObjectMeta: metav1.ObjectMeta{
			Name:      scopedName(obj),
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
			Name:      scopedName(obj),
			Namespace: r.PaiNamespace,
		},
	}
	return controllerutil.CreateOrUpdate(ctx, r.Client, pg, func() error {
		pg.Spec = pgSpec
		pg.Labels = labels.Merge(pg.Labels, commonLabels(obj))
		return controllerutil.SetControllerReference(obj, pg, r.Client.Scheme())
	})
}

func (r *VisualConfigReconciler) syncWorkload(ctx context.Context, obj *paiv1beta1.VisualConfig, pvc *corev1.PersistentVolumeClaim, job *paiv1beta1.Job) (controllerutil.OperationResult, error) {
	deploy := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      scopedName(obj),
			Namespace: r.PaiNamespace,
		},
	}
	deploySpec := appsv1.DeploymentSpec{
		Replicas: func() *int32 {
			i := int32(1)
			return &i
		}(),
		Selector: &metav1.LabelSelector{
			MatchLabels: commonLabels(obj),
		},
		Template: corev1.PodTemplateSpec{
			ObjectMeta: metav1.ObjectMeta{
				Name:      scopedName(obj),
				Namespace: r.PaiNamespace,
				Labels:    commonLabels(obj),
				Annotations: map[string]string{
					schedulingv1beta1.QueueNameAnnotationKey: job.Spec.QueueName,
					"scheduling.k8s.io/group-name":           scopedName(obj),
				},
			},
			Spec: corev1.PodSpec{
				SchedulerName: "volcano",
				Containers: []corev1.Container{
					{
						Name:            "tensorboard",
						Image:           obj.Spec.TensorBoardSpec.Image,
						ImagePullPolicy: obj.Spec.TensorBoardSpec.ImagePullPolicy,
						Env: []corev1.EnvVar{
							{
								Name:  "LOG_DIR",
								Value: obj.Spec.TensorBoardSpec.LogDir,
							},
						},
						Ports: []corev1.ContainerPort{
							{
								Name:          "tensorboard",
								ContainerPort: obj.Spec.TensorBoardSpec.Port,
							},
						},
						Resources: obj.Spec.TensorBoardSpec.Resources,
						Command:   obj.Spec.TensorBoardSpec.Command,
						VolumeMounts: []corev1.VolumeMount{
							{
								Name:      "log-data",
								MountPath: obj.Spec.PVCRef.MountPath,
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
		deploy.Labels = labels.Merge(deploy.Labels, commonLabels(obj))
		return controllerutil.SetControllerReference(obj, deploy, r.Client.Scheme())
	})
}

func (r *VisualConfigReconciler) syncService(ctx context.Context, obj *paiv1beta1.VisualConfig) (controllerutil.OperationResult, error) {
	svc := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      scopedName(obj),
			Namespace: r.PaiNamespace,
		},
	}
	svcSpec := corev1.ServiceSpec{
		Selector: commonLabels(obj),
		Ports: []corev1.ServicePort{
			{
				Name: "tensorboard",
				Port: obj.Spec.TensorBoardSpec.Port,
			},
		},
	}
	return controllerutil.CreateOrUpdate(ctx, r.Client, svc, func() error {
		svc.Spec = svcSpec
		svc.Labels = labels.Merge(svc.Labels, commonLabels(obj))
		return controllerutil.SetControllerReference(obj, svc, r.Client.Scheme())
	})
}

func (r *VisualConfigReconciler) syncIngress(ctx context.Context, obj *paiv1beta1.VisualConfig, host, tlsSecretName, ingClass string) (controllerutil.OperationResult, error) {
	ing := &networkingv1.Ingress{
		ObjectMeta: metav1.ObjectMeta{
			Name:      scopedName(obj),
			Namespace: r.PaiNamespace,
		},
	}
	ingSpec := networkingv1.IngressSpec{
		Rules: []networkingv1.IngressRule{
			{
				Host: host,
				IngressRuleValue: networkingv1.IngressRuleValue{
					HTTP: &networkingv1.HTTPIngressRuleValue{
						Paths: []networkingv1.HTTPIngressPath{
							{
								Path: "/",
								PathType: func() *networkingv1.PathType {
									pt := networkingv1.PathTypeImplementationSpecific
									return &pt
								}(),
								Backend: networkingv1.IngressBackend{
									Service: &networkingv1.IngressServiceBackend{
										Name: scopedName(obj),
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
	if tlsSecretName != "" {
		ingSpec.TLS = []networkingv1.IngressTLS{
			{
				SecretName: tlsSecretName,
				Hosts:      []string{host},
			},
		}
	}
	if ingClass != "" {
		ingSpec.IngressClassName = &ingClass
	}
	return controllerutil.CreateOrUpdate(ctx, r.Client, ing, func() error {
		ing.Spec = ingSpec
		ing.Labels = labels.Merge(ing.Labels, commonLabels(obj))
		return controllerutil.SetControllerReference(obj, ing, r.Client.Scheme())
	})
}
