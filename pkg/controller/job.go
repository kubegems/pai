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
	"strings"
	"time"

	"github.com/containers/image/v5/docker/reference"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"kubegems.io/pai/pkg/apis/pai"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/source"
	batchv1alpha1 "volcano.sh/apis/pkg/apis/batch/v1alpha1"
	schedulingv1beta1 "volcano.sh/apis/pkg/apis/scheduling/v1beta1"
)

const (
	JobFinalizer = "job.finalizers.pai.kubegems.io"
)

func JobRolePodLabel(job *paiv1beta1.Job, role paiv1beta1.JobRole) map[string]string {
	return map[string]string{
		pai.LabelJobName:  job.Name,
		pai.LabelRoleName: role.Name,
	}
}

type JobReconciler struct {
	Client          client.Client
	NetworkProvider NetworkProvider
	JobProvider     JobProvider
}

func (r *JobReconciler) SetupController(_ context.Context, mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&paiv1beta1.Job{}).
		Watches(&source.Kind{Type: &corev1.Pod{}}, r.StartedEventHandler()).
		Owns(&batchv1alpha1.Job{}, builder.WithPredicates(r.volcanoJobPhaseChanges())).

		// we enqueue the volcano job name/namespace when the podgroup phase changes
		// it is just ok when pai job name is same as volcano job name
		Watches(&source.Kind{Type: &schedulingv1beta1.PodGroup{}},
			&handler.EnqueueRequestForOwner{OwnerType: &batchv1alpha1.Job{}, IsController: true},
			builder.WithPredicates(r.volcanoPodGroupPhaseChanges())).
		Complete(
			NewBetterReconciler[*paiv1beta1.Job](r, mgr,
				WithFinalizer(JobFinalizer),
				WithReversionCheckPolicy(ReversionCheckPolicyNotLess),
			),
		)
}

func isFinalPhase(phase paiv1beta1.JobPhase) bool {
	return phase == "" ||
		phase == paiv1beta1.JobPhaseCompleted ||
		phase == paiv1beta1.JobPhaseFailed ||
		phase == paiv1beta1.JobPhasePaused ||
		phase == paiv1beta1.JonPhaseOverdue
}

func (r *JobReconciler) Sync(ctx context.Context, job *paiv1beta1.Job) error {
	if err := r.checkPause(ctx, job); err != nil {
		return err
	}
	// is start
	// nolint complexity
	if !job.Spec.Paused && isFinalPhase(job.Status.State.Phase) {
		// check sku limit
		if err := r.checkSKULimit(ctx, job); err != nil {
			job.Status.State.Phase = paiv1beta1.JobPhaseFailed
			return fmt.Errorf("check sku limit: %w", err)
		}
		// job image pull secret
		if err := r.syncJobPullSecret(ctx, job); err != nil {
			return err
		}
		if err := r.recordHistory(ctx, job); err != nil {
			return err
		}
		if err := r.JobProvider.RemoveJob(ctx, job); err != nil {
			return err
		}
		if err := r.JobProvider.SyncJob(ctx, job); err != nil {
			return err
		}
		if err := r.NetworkProvider.SyncJobNetwork(ctx, job); err != nil {
			return err
		}
		job.Status.Message = ""
		job.Status.State = paiv1beta1.JobStatusState{
			Phase:          paiv1beta1.JobPhasePending,
			StartTimestamp: &metav1.Time{Time: time.Now()},
		}
	}
	if err := r.checkTTL(ctx, job); err != nil {
		return err
	}
	if err := r.JobProvider.CheckJob(ctx, job); err != nil {
		return err
	}
	if job.Status.State.Reason != "" {
		job.Status.Message = job.Status.State.Reason
	}
	if job.Status.State.FinishTimestamp != nil && !job.Spec.Paused {
		if err := r.Client.Status().Update(ctx, job); err != nil {
			return err
		}
		job.Spec.Paused = true
		if err := r.Client.Update(ctx, job); err != nil {
			return err
		}
	}
	return nil
}

func (r *JobReconciler) checkPause(ctx context.Context, job *paiv1beta1.Job) error {
	if job.Spec.Paused {
		if !isFinalPhase(job.Status.State.Phase) {
			job.Status.State.Phase = paiv1beta1.JobPhasePaused
			job.Status.State.Reason = "Paused"
			job.Status.State.FinishTimestamp = &metav1.Time{Time: time.Now()}
			// remve job when initiative paused
			if err := r.JobProvider.RemoveJob(ctx, job); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *JobReconciler) recordHistory(ctx context.Context, job *paiv1beta1.Job) error {
	prehistory := job.Status.State.DeepCopy()
	// avoid record empty history or pending history
	if prehistory.StartTimestamp.IsZero() || prehistory.Phase == paiv1beta1.JobPhasePending {
		return nil
	}
	// record a history of job status
	job.Status.History = append([]paiv1beta1.JobStatusState{*prehistory}, job.Status.History...)
	// remove the old history
	if job.Spec.HistoryLimit <= 0 {
		job.Spec.HistoryLimit = DefaultHistoryLimit
	}
	// remove last history
	if len(job.Status.History) > job.Spec.HistoryLimit {
		job.Status.History = job.Status.History[:job.Spec.HistoryLimit]
	}
	return nil
}

func (r *JobReconciler) syncJobPullSecret(ctx context.Context, job *paiv1beta1.Job) error {
	for i, role := range job.Spec.Roles {
		if len(job.Spec.Roles[i].ImagePullSecrets) != 0 ||
			role.Annotations == nil || role.Annotations[pai.AnnotationImageAuth] == "" {
			continue
		}
		image, imageauth := role.Image, role.Annotations[pai.AnnotationImageAuth]
		if imageauth == "" || image == "" {
			continue
		}
		named, err := reference.ParseNormalizedNamed(image)
		if err != nil {
			continue
		}
		domain := reference.Domain(named)
		if domain == "" {
			domain = "docker.io"
		}
		secret := &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{
				Name:      job.Name + "-" + role.Name + "-image-pull-secret",
				Namespace: job.Namespace,
			},
		}
		if _, err := controllerutil.CreateOrUpdate(ctx, r.Client, secret, func() error {
			secret.Type = corev1.SecretTypeDockerConfigJson
			secret.Data = map[string][]byte{
				corev1.DockerConfigJsonKey: []byte(`{"auths":{"` + domain + `":{"auth":"` + imageauth + `"}}}`),
			}
			return ctrl.SetControllerReference(job, secret, r.Client.Scheme()) // cascade delete secret when job deleted
		}); err != nil {
			return err
		}
		job.Spec.Roles[i].ImagePullSecrets = append(
			job.Spec.Roles[i].ImagePullSecrets,
			corev1.LocalObjectReference{Name: secret.Name})
	}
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

func (r *JobReconciler) checkSKULimit(ctx context.Context, job *paiv1beta1.Job) error {
	if job.Labels == nil {
		return nil
	}
	tenantname := job.Labels[pai.LabelTenant]
	if tenantname == "" {
		return nil
	}
	tenant := &paiv1beta1.Tenant{
		ObjectMeta: metav1.ObjectMeta{Name: tenantname, Namespace: job.Namespace},
	}
	if err := client.IgnoreNotFound(r.Client.Get(ctx, client.ObjectKeyFromObject(tenant), tenant)); err != nil {
		return err
	}
	skulimits := make(map[string]int64)
	for resourcename, capacity := range tenant.Spec.Resources.Limits {
		if !strings.HasPrefix(string(resourcename), "sku/") {
			continue
		}
		// zero is no limit
		if capacity.IsZero() {
			continue
		}
		skulimits[strings.TrimPrefix(string(resourcename), "sku/")] = capacity.Value()
	}
	// no sku limit for tenant
	if len(skulimits) == 0 {
		return nil
	}
	// find inuse sku
	joblist := &paiv1beta1.JobList{}
	if err := r.Client.List(ctx, joblist,
		client.InNamespace(job.Namespace),
		client.MatchingLabels{pai.LabelTenant: tenantname}); err != nil {
		return err
	}
	inusesku := make(map[string]int64)
	for _, job := range joblist.Items {
		if job.Status.State.Phase != paiv1beta1.JobPhaseRunning &&
			job.Status.State.Phase != paiv1beta1.JobPhasePending {
			continue
		}
		for _, role := range job.Spec.Roles {
			sku := role.StockKeepingUnitName
			if sku == "" {
				continue
			}
			inusesku[sku] = inusesku[sku] + 1
		}
	}
	for _, role := range job.Spec.Roles {
		skuname := role.StockKeepingUnitName
		if skuname == "" {
			continue
		}
		if limit, haslimit := skulimits[skuname]; haslimit && inusesku[skuname] >= limit {
			return fmt.Errorf("role [%s]: sku [%s] reach limit %d/%d", role.Name, skuname, inusesku[skuname], limit)
		}
	}
	return nil
}

func GetOrCreateRoleStatus(job *paiv1beta1.Job, name string) *paiv1beta1.JobRoleStatus {
	// remove role status when role not exists
	existsRoleNames := make(map[string]struct{})
	for _, role := range job.Spec.Roles {
		existsRoleNames[role.Name] = struct{}{}
	}
	updated := make([]paiv1beta1.JobRoleStatus, 0, len(existsRoleNames))
	for _, role := range job.Status.Roles {
		_, ok := existsRoleNames[role.Name]
		if ok {
			updated = append(updated, role)
		}
	}
	job.Status.Roles = updated
	// return role
	for i := range job.Status.Roles {
		if job.Status.Roles[i].Name == name {
			return &job.Status.Roles[i]
		}
	}
	job.Status.Roles = append(job.Status.Roles, paiv1beta1.JobRoleStatus{Name: name})
	return &job.Status.Roles[len(job.Status.Roles)-1]
}
