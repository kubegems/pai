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
	"fmt"
	"os"
	"strconv"
	"strings"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"kubegems.io/pai/pkg/apis/pai"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type PVC struct {
	Name      string `json:"name" validate:"required"`
	MountPath string `json:"mountPath" validate:"required"`
}
type Tensorboard struct {
	Logdir  string   `json:"logdir"`
	Image   string   `json:"image"`
	Port    int32    `json:"port"`
	Command []string `json:"command"`
	PVC     PVC      `json:"pvc,omitempty" validate:"required"`
}

type Port struct {
	Name string `json:"name,omitempty"`
	Port int32  `json:"port"`
}

type PortExposure struct {
	Selector map[string]string `json:"selector"`
	Ports    []Port            `json:"ports"`
}

type VisualConfig struct {
	Base         `json:",inline"`
	Tenant       string             `json:"tenant"`
	Paused       bool               `json:"paused"`
	Tensorboard  *Tensorboard       `json:"tensorboard,omitempty"`
	PortExposure *PortExposure      `json:"portExposure,omitempty"`
	Status       VisualConfigStatus `json:"status,omitempty"`
}

func (j VisualConfig) ObjectName() string {
	return fmt.Sprintf("%s-%s", j.Tenant, j.Name)
}

type VisualConfigStatus struct {
	Status             string             `json:"status,omitempty"`
	Message            string             `json:"message,omitempty"`
	TensorboardStatus  TensorboardStatus  `json:"tensorboard,omitempty"`
	PortExposureStatus PortExposureStatus `json:"portExposure,omitempty"`
}

type TensorboardStatus struct {
	Ready bool   `json:"ready,omitempty"`
	Phase string `json:"phase,omitempty"`
	Host  string `json:"host,omitempty"`
}

type PortExposureStatus struct {
	Ready      bool                           `json:"ready,omitempty"`
	PortStates []paiv1beta1.PortExposureState `json:"portStates,omitempty"`
}

func (m *CoreService) ListVisualConfig(ctx context.Context, region, tenant string) ([]*VisualConfig, error) {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return nil, err
	}
	var crlist paiv1beta1.VisualConfigList
	opts := []client.ListOption{client.InNamespace(m.options.Namespace)}
	if tenant != "" {
		opts = append(opts, client.MatchingLabels(map[string]string{
			pai.LabelTenant: tenant,
		}))
	}
	if err := cli.List(ctx, &crlist, opts...); err != nil {
		return nil, err
	}
	list := []*VisualConfig{}
	for i := range crlist.Items {
		vcCR := &crlist.Items[i]
		vc := &VisualConfig{}
		vc.fromCR(vcCR)
		list = append(list, vc)
	}
	return list, nil
}

func (m *CoreService) GetVisualConfig(ctx context.Context, region, tenant, name string) (*VisualConfig, error) {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return nil, err
	}

	vcr := &paiv1beta1.VisualConfig{}
	vc := VisualConfig{Base: Base{Name: name}, Tenant: tenant}
	vc.ToCR(vcr, m.options.Namespace)

	if err := cli.Get(ctx, client.ObjectKeyFromObject(vcr), vcr); err != nil {
		return nil, err
	}
	vc.fromCR(vcr)
	return &vc, nil
}

func (m *CoreService) CreateVisualConfig(ctx context.Context, region, tenant string, vc *VisualConfig) error {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return err
	}
	created := &paiv1beta1.VisualConfig{}
	vc.ToCR(created, m.options.Namespace)
	return cli.Create(ctx, created)
}

func (m *CoreService) UpdateVisualConfig(ctx context.Context, region, tenant string, vc *VisualConfig) error {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return err
	}
	exist := &paiv1beta1.VisualConfig{
		ObjectMeta: metav1.ObjectMeta{
			Name:      vc.ObjectName(),
			Namespace: m.options.Namespace,
		},
	}
	if err := cli.Get(ctx, client.ObjectKeyFromObject(exist), exist); err != nil {
		return err
	}
	vc.ToCR(exist, m.options.Namespace)
	return cli.Update(ctx, exist)
}

func (m *CoreService) DeleteVisualConfig(ctx context.Context, region, tenant, name string) error {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return err
	}
	vcr := &paiv1beta1.VisualConfig{
		ObjectMeta: v1.ObjectMeta{
			Name:      VisualConfig{Base: Base{Name: name}, Tenant: tenant}.ObjectName(),
			Namespace: m.options.Namespace,
		},
	}
	return cli.Delete(ctx, vcr)
}

func (vc *VisualConfig) ToCR(vccr *paiv1beta1.VisualConfig, namespace string) {
	vc.Base.To(vccr)
	vccr.Name = vc.ObjectName()
	vccr.Namespace = namespace
	if vccr.Labels == nil {
		vccr.Labels = map[string]string{}
	}
	vccr.Spec.Paused = vc.Paused
	vccr.Labels[pai.LabelTenant] = vc.Tenant

	if vc.Tensorboard != nil {
		if vc.Tensorboard.Image == "" {
			if img_fromenv := os.Getenv("TENSORBOARD_IMAGE"); img_fromenv != "" {
				vc.Tensorboard.Image = img_fromenv
			}
		}
		if vc.Tensorboard.Logdir == "" {
			vc.Tensorboard.Logdir = vc.Tensorboard.PVC.MountPath
		}
		vccr.Spec.TensorBoardSpec = &paiv1beta1.TensorBoardSpec{
			LogDir:  vc.Tensorboard.Logdir,
			Image:   vc.Tensorboard.Image,
			Port:    vc.Tensorboard.Port,
			Command: vc.Tensorboard.Command,
			PVCReference: paiv1beta1.PVCReference{
				Name:      vc.Tensorboard.PVC.Name,
				MountPath: vc.Tensorboard.PVC.MountPath,
			},
		}
	}
	if vc.PortExposure != nil {
		vccr.Spec.PortExposureSpec = &paiv1beta1.PortExposureSpec{
			Selector: vc.PortExposure.Selector,
			Ports: func() []corev1.ServicePort {
				ret := []corev1.ServicePort{}
				for _, p := range vc.PortExposure.Ports {
					if p.Name == "" {
						p.Name = "port-" + strconv.FormatUint(uint64(p.Port), 10)
					}
					ret = append(ret, corev1.ServicePort{
						Name:       p.Name,
						Port:       p.Port,
						TargetPort: intstr.FromInt(int(p.Port)),
					})
				}
				return ret
			}(),
		}
	}
}

func (vc *VisualConfig) fromCR(vccr *paiv1beta1.VisualConfig) {
	vc.Base.From(vccr)
	if vccr.Labels != nil {
		if tenant := vccr.Labels[pai.LabelTenant]; tenant != "" {
			vc.Tenant = tenant
		}
	}
	vc.Name = vccr.Name
	if vc.Tenant != "" {
		notenantname := strings.TrimPrefix(vccr.Name, vc.Tenant+"-")
		vc.Name = notenantname
	}
	vc.Paused = vccr.Spec.Paused
	vc.Labels = vccr.Labels
	if vccr.Spec.TensorBoardSpec != nil {
		vc.Tensorboard = &Tensorboard{
			Logdir:  vccr.Spec.TensorBoardSpec.LogDir,
			Image:   vccr.Spec.TensorBoardSpec.Image,
			Port:    vccr.Spec.TensorBoardSpec.Port,
			Command: vccr.Spec.TensorBoardSpec.Command,
			PVC: PVC{
				Name:      vccr.Spec.TensorBoardSpec.PVCReference.Name,
				MountPath: vccr.Spec.TensorBoardSpec.PVCReference.MountPath,
			},
		}
	}

	if vccr.Spec.PortExposureSpec != nil {
		vc.PortExposure = &PortExposure{
			Selector: vccr.Spec.PortExposureSpec.Selector,
			Ports: func() []Port {
				ret := []Port{}
				for _, p := range vccr.Spec.PortExposureSpec.Ports {
					ret = append(ret, Port{
						Name: p.Name,
						Port: p.Port,
					})
				}
				return ret
			}(),
		}
	}

	vc.Status = VisualConfigStatus{
		Status:  vccr.Status.Status,
		Message: vccr.Status.Message,
		TensorboardStatus: TensorboardStatus{
			Phase: vccr.Status.TensorBoardStatus.Phase,
			Ready: vccr.Status.TensorBoardStatus.Ready,
			Host:  vccr.Status.TensorBoardStatus.Host,
		},
		PortExposureStatus: PortExposureStatus{
			Ready:      vccr.Status.PortExposureStatus.Ready,
			PortStates: vccr.Status.PortExposureStatus.PortStates,
		},
	}
}
