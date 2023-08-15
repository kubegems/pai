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
	"fmt"
	"strings"

	"golang.org/x/exp/slices"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/util/workqueue"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
	"sigs.k8s.io/controller-runtime/pkg/source"
	batchv1alpha1 "volcano.sh/apis/pkg/apis/batch/v1alpha1"
)

type ConfigMapController struct {
	Client client.Client
}

func (r *ConfigMapController) SetupController(_ context.Context, mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&corev1.ConfigMap{}).
		Watches(&source.Kind{Type: &corev1.Pod{}}, &PodEventHandler{}).Complete(r)
}

func (cmr *ConfigMapController) Reconcile(ctx context.Context, req reconcile.Request) (reconcile.Result, error) {
	cm := corev1.ConfigMap{}
	if e := client.IgnoreNotFound(cmr.Client.Get(ctx, req.NamespacedName, &cm)); e != nil {
		return reconcile.Result{}, e
	}
	if len(cm.OwnerReferences) == 0 {
		return reconcile.Result{}, nil
	}
	owner := cm.OwnerReferences[0]

	if owner.Kind != "Job" || owner.APIVersion != batchv1alpha1.SchemeGroupVersion.String() {
		return reconcile.Result{}, nil
	}

	paijob := paiv1beta1.Job{}
	if e := client.IgnoreNotFound(cmr.Client.Get(ctx, types.NamespacedName{Name: owner.Name, Namespace: req.Namespace}, &paijob)); e != nil {
		return reconcile.Result{}, nil
	}

	polist := corev1.PodList{}
	if e := cmr.Client.List(ctx, &polist, client.InNamespace(req.Namespace), client.MatchingLabels{"volcano.sh/job-name": owner.Name}); e != nil {
		return reconcile.Result{}, e
	}
	poIps := make(map[string][]string)

	hostfileContent := []string{}
	for _, po := range polist.Items {
		poRole, exist := po.Annotations["pai.kubegems.io/role-name"]
		if !exist {
			continue
		}
		netStatus, exist := po.Annotations["k8s.v1.cni.cncf.io/networks-status"]
		if !exist {
			continue
		}
		networkIP := getNetworkIP(netStatus, paijob.Spec.NetworkAttachmentName)
		if networkIP == "" {
			poIps[poRole] = append(poIps[poRole], networkIP)
		}
		gpuNum, exist := po.Spec.Containers[0].Resources.Limits["nvidia.com/gpu"]
		gpu, ok := gpuNum.AsInt64()
		if !exist || !ok {
			continue
		}
		hostfileContent = append(hostfileContent, fmt.Sprintf("%s\tslots=%d", networkIP, gpu))
	}
	if len(poIps) == 0 {
		return reconcile.Result{}, nil
	}
	slices.Sort[string](hostfileContent)
	cm.Data["hostfile"] = strings.Join(hostfileContent, "\n")
	for role, ips := range poIps {
		slices.Sort[string](ips)
		cm.Data[role] = strings.Join(ips, "\n")
	}
	if e := cmr.Client.Patch(ctx, &cm, client.MergeFrom(&cm)); e != nil {
		return reconcile.Result{}, e
	}
	return reconcile.Result{}, nil
}

type PodEventHandler struct{}

func (peh *PodEventHandler) handlePo(obj interface{}, rli workqueue.RateLimitingInterface) {
	po, ok := obj.(*corev1.Pod)
	if !ok {
		return
	}
	_, exist := po.Annotations["k8s.v1.cni.cncf.io/networks"]
	if !exist {
		return
	}
	job, exist := po.Labels["volcano.sh/job-name"]
	if !exist {
		return
	}
	cmName := job + "-svc"
	rli.Add(reconcile.Request{NamespacedName: types.NamespacedName{Namespace: po.Namespace, Name: cmName}})
}

func (peh *PodEventHandler) Create(e event.CreateEvent, rli workqueue.RateLimitingInterface) {
	peh.handlePo(e.Object, rli)
}
func (peh *PodEventHandler) Update(e event.UpdateEvent, rli workqueue.RateLimitingInterface) {
	peh.handlePo(e.ObjectNew, rli)
}
func (peh *PodEventHandler) Delete(e event.DeleteEvent, rli workqueue.RateLimitingInterface) {
	peh.handlePo(e.Object, rli)
}
func (peh *PodEventHandler) Generic(e event.GenericEvent, rli workqueue.RateLimitingInterface) {
	peh.handlePo(e.Object, rli)
}

type NetworkStatus struct {
	Name string   `json:"name"`
	IPs  []string `json:"ips"`
}

func getNetworkIP(content, networkAttachmentName string) string {
	stlist := []NetworkStatus{}
	if e := json.Unmarshal([]byte(content), &stlist); e != nil {
		return ""
	}
	for _, st := range stlist {
		if st.Name == networkAttachmentName {
			if len(st.IPs) > 0 {
				return st.IPs[0]
			}
		}
	}
	return ""
}
