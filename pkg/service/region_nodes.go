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

package service

import (
	"context"

	corev1 "k8s.io/api/core/v1"
	"kubegems.io/pai/pkg/apis/pai"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type NodePod struct {
	Base              `json:",inline"`
	Tenant            string `json:"tenant"`
	NodeName          string `json:"nodeName"`
	JobName           string `json:"jobName"`
	RoleName          string `json:"roleName"`
	SKUName           string `json:"skuName"`
	QueueName         string `json:"queueName"`
	PriorityClassName string `json:"priorityClassName"`
	PreemptionPolicy  string `json:"preemptionPolicy"`
	Phase             corev1.PodPhase
}

type ListNodePodOptions struct {
	Tenant string
	Node   string
	Queue  string
	SKU    string
	Phase  string
}

func (m *CoreService) ListRegionNodePods(ctx context.Context,
	region string, options ListNodePodOptions,
) ([]NodePod, error) {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return nil, err
	}
	pods := &corev1.PodList{}
	if err := cli.List(ctx, pods, client.InNamespace(m.options.Namespace)); err != nil {
		return nil, err
	}
	ret := []NodePod{}
	for _, pod := range pods.Items {
		nodepod, ok := parsePod(pod)
		if !ok {
			continue
		}
		if (options.Node != "" && nodepod.NodeName != options.Node) ||
			(options.Queue != "" && nodepod.QueueName != options.Queue) ||
			(options.SKU != "" && nodepod.SKUName != options.SKU) ||
			(options.Tenant != "" && nodepod.Tenant != options.Tenant) ||
			(options.Phase != "" && string(nodepod.Phase) != options.Phase) {
			continue
		}
		// default pending running
		if options.Phase == "" && nodepod.Phase != corev1.PodPending && nodepod.Phase != corev1.PodRunning {
			continue
		}
		ret = append(ret, nodepod)
	}
	return ret, nil
}

func parsePod(pod corev1.Pod) (NodePod, bool) {
	if pod.Labels == nil {
		pod.Labels = map[string]string{}
	}
	if pod.Annotations == nil {
		pod.Annotations = map[string]string{}
	}
	// filter out non-PAI pods
	if _, ok := pod.Labels[pai.LabelJobName]; !ok {
		return NodePod{}, false
	}
	nodepod := NodePod{
		Tenant:            pod.Labels[pai.LabelTenant],
		NodeName:          pod.Spec.NodeName,
		JobName:           pod.Labels[pai.LabelJobName],
		RoleName:          pod.Labels[pai.LabelRoleName],
		SKUName:           pod.Annotations[RawSKUName],
		QueueName:         pod.Labels["volcano.sh/queue-name"],
		PriorityClassName: pod.Spec.PriorityClassName,
		PreemptionPolicy: func() string {
			if pod.Spec.PreemptionPolicy == nil {
				return ""
			}
			return string(*pod.Spec.PreemptionPolicy)
		}(),
		Phase: pod.Status.Phase,
	}
	nodepod.Base.From(&pod)
	return nodepod, true
}
