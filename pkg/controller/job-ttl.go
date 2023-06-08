package controller

import (
	"context"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/util/workqueue"
	"kubegems.io/pai/pkg/apis/pai"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
)

type JobReconcilerTTL struct {
	Client client.Client
}

type jobttlstate struct {
	start time.Time
}

func (r *JobReconciler) CheckOverdue(ctx context.Context, job *paiv1beta1.Job) (bool, error) {
	if job.Status.State.Phase == paiv1beta1.JonPhaseOverdue {
		return true, nil
	}
	if job.Spec.TTL == nil || job.Spec.TTL.Duration == 0 {
		return false, nil
	}
	if job.Status.State.StartTimestamp == nil {
		return false, nil
	}
	if time.Since(job.Status.State.StartTimestamp.Time) < job.Spec.TTL.Duration {
		return false, nil
	}
	job.Status.State.StartTimestamp = nil // reset start time
	if err := r.JobProvider.RemoveJob(ctx, job); err != nil {
		return false, err
	}
	job.Status.State.Phase = paiv1beta1.JonPhaseOverdue
	return true, fmt.Errorf("job reach time to live %s", job.Spec.TTL.Duration.String())
}

func (r *JobReconciler) StartedEventHandler() handler.EventHandler {
	// job changes
	return handler.Funcs{
		UpdateFunc: func(ue event.UpdateEvent, rli workqueue.RateLimitingInterface) {
			pod, ok := ue.ObjectNew.(*corev1.Pod)
			if !ok {
				return
			}
			if pod.DeletionTimestamp != nil || pod.Labels == nil {
				return
			}
			jobname := pod.Labels[pai.LabelJobName]
			if jobname == "" {
				return
			}
			ctx := context.Background()
			if !r.isPodStarted(ctx, *pod) {
				return
			}

			jobnamespace := pod.Namespace
			paijob := &paiv1beta1.Job{}
			if err := r.Client.Get(ctx,
				client.ObjectKey{Name: jobname, Namespace: jobnamespace}, paijob); err != nil {
				return
			}
			if paijob.Status.State.StartTimestamp != nil {
				return
			}
			req := reconcile.Request{NamespacedName: client.ObjectKeyFromObject(paijob)}
			// notifiy job that start running
			rli.Add(req)
			// notifiy job after ttl
			rli.AddAfter(req, paijob.Spec.TTL.Duration)
			return
		},
	}
}

func (r *JobReconciler) isPodStarted(ctx context.Context, pod corev1.Pod) bool {
	// once pod start running, add job to ttl check list
	for _, status := range pod.Status.ContainerStatuses {
		if status.State.Running != nil {
			return true
		}
	}
	return false
}

func (r *JobReconciler) CheckJobTTL(ctx context.Context, job *paiv1beta1.Job) (bool, error) {
	if continu, err := r.CheckOverdue(ctx, job); err != nil || continu {
		return continu, err
	}
	if hasStart, err := r.CheckJobStart(ctx, job); err != nil || hasStart {
		return hasStart, err
	}
	return false, nil
}

func (r *JobReconciler) CheckJobStart(ctx context.Context, job *paiv1beta1.Job) (bool, error) {
	// job already started
	if job.Status.State.StartTimestamp != nil {
		return false, nil
	}
	pods := &corev1.PodList{}
	if err := r.Client.List(ctx, pods,
		client.InNamespace(job.Namespace),
		client.MatchingLabels{pai.LabelJobName: job.Name}); err != nil {
		return false, err
	}
	for _, pod := range pods.Items {
		if r.isPodStarted(ctx, pod) {
			job.Status.State.StartTimestamp = &metav1.Time{Time: time.Now()}
			return true, nil
		}
	}
	return false, nil
}
