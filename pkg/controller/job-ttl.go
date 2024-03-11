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
	"time"

	"github.com/go-logr/logr"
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
	if job.Spec.TTL == nil ||
		job.Spec.TTL.Duration == 0 ||
		job.Status.State.RunningTimestamp == nil ||
		time.Since(job.Status.State.RunningTimestamp.Time) < job.Spec.TTL.Duration {
		return false, nil
	}
	// is reached ttl
	if err := r.JobProvider.RemoveJob(ctx, job); err != nil {
		return false, err
	}
	job.Status.State.Phase = paiv1beta1.JonPhaseOverdue
	job.Status.State.Reason = "Reach time to live"
	job.Status.State.FinishTimestamp = &metav1.Time{Time: time.Now()}
	return true, nil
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
			if !isPodStarted(ctx, *pod) {
				return
			}

			jobnamespace := pod.Namespace
			paijob := &paiv1beta1.Job{}
			if err := r.Client.Get(ctx,
				client.ObjectKey{Name: jobname, Namespace: jobnamespace}, paijob); err != nil {
				return
			}
			if paijob.Status.State.RunningTimestamp != nil {
				return
			}
			req := reconcile.Request{NamespacedName: client.ObjectKeyFromObject(paijob)}
			// notifiy job that start running
			rli.Add(req)
			// notifiy job after ttl
			if paijob.Spec.TTL == nil || paijob.Spec.TTL.Duration == 0 {
				return
			}
			rli.AddAfter(req, paijob.Spec.TTL.Duration)
			return
		},
	}
}

func isPodStarted(_ context.Context, pod corev1.Pod) bool {
	// once pod start running, add job to ttl check list
	for _, status := range pod.Status.ContainerStatuses {
		if status.State.Running != nil {
			return true
		}
	}
	return false
}

func (r *JobReconciler) checkTTL(ctx context.Context, job *paiv1beta1.Job, jobstatus *JobProviderStatus) error {
	if job.Spec.TTL == nil || job.Spec.TTL.Duration == 0 || jobstatus.StartTimestamp == nil {
		return nil
	}
	runtime := time.Since(jobstatus.StartTimestamp.Time)
	if runtime < job.Spec.TTL.Duration {
		return nil
	}
	// is reached ttl
	log := logr.FromContextOrDiscard(ctx)
	log.Info("job is overdue", "job", job.Name, "namespace",
		job.Namespace, "ttl", job.Spec.TTL.Duration, "runtime", runtime)
	if err := r.JobProvider.RemoveJob(ctx, job); err != nil {
		return err
	}
	job.Status.State.Phase = paiv1beta1.JonPhaseOverdue
	job.Status.State.Reason = "Reach time to live"
	job.Status.State.FinishTimestamp = &metav1.Time{Time: time.Now()}
	return nil
}

func (r *JobReconciler) CheckJobStart(ctx context.Context, job *paiv1beta1.Job) (bool, error) {
	// job already started
	if job.Status.State.RunningTimestamp != nil {
		return false, nil
	}
	pods := &corev1.PodList{}
	if err := r.Client.List(ctx, pods,
		client.InNamespace(job.Namespace),
		client.MatchingLabels{pai.LabelJobName: job.Name}); err != nil {
		return false, err
	}
	for _, pod := range pods.Items {
		if isPodStarted(ctx, pod) {
			job.Status.State.RunningTimestamp = &metav1.Time{Time: time.Now()}
			return true, nil
		}
	}
	return false, nil
}
