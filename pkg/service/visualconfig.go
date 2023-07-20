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
	"os"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"kubegems.io/pai/pkg/apis/pai"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type PVC struct {
	Name      string `json:"name"`
	MountPath string `json:"mountPath"`
}
type Tensorboard struct {
	Logdir  string   `json:"logdir"`
	Image   string   `json:"image"`
	Port    int32    `json:"port"`
	Command []string `json:"command"`
}

type VisualConfig struct {
	Base        `json:",inline"`
	Namespace   string             `json:"namespace"`
	Job         string             `json:"job"`
	Paused      bool               `json:"paused"`
	PVC         PVC                `json:"pvc"`
	Tensorboard Tensorboard        `json:"tensorboard"`
	Status      VisualConfigStatus `json:"status,omitempty"`
}

type VisualConfigStatus struct {
	Phase  string `json:"phase,omitempty"`
	Host   string `json:"host,omitempty"`
	Reason string `json:"reason,omitempty"`
}

func (m *CoreService) ListVisualConfig(ctx context.Context, region, tenant string) ([]*VisualConfig, error) {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return nil, err
	}
	var (
		crlist paiv1beta1.VisualConfigList
	)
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
	for _, vcCR := range crlist.Items {
		vc := &VisualConfig{}
		vc.fromCR(&vcCR)
		list = append(list, vc)
	}
	return list, nil
}

func (m *CoreService) GetVisualConfig(ctx context.Context, region, tenant, name string) (*VisualConfig, error) {
	var (
		vc   VisualConfig
		vcCR paiv1beta1.VisualConfig
	)
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return nil, err
	}
	if err := cli.Get(ctx, client.ObjectKey{
		Namespace: m.options.Namespace,
		Name:      name,
	}, &vcCR); err != nil {
		return nil, err
	}
	vc.fromCR(&vcCR)
	return &vc, nil
}

func (m *CoreService) CreateVisualConfig(ctx context.Context, region, tenant string, vc *VisualConfig) error {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return err
	}
	vcCR := vc.ToCR(tenant)
	vcCR.Namespace = m.options.Namespace
	return cli.Create(ctx, vcCR)
}

func (m *CoreService) UpdateVisualConfig(ctx context.Context, region, tenant string, vc *VisualConfig) error {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return err
	}
	var exist paiv1beta1.VisualConfig
	if err := cli.Get(ctx, client.ObjectKey{
		Namespace: m.options.Namespace,
		Name:      vc.Name,
	}, &exist); err != nil {
		return err
	}
	vcCR := vc.ToCR(tenant)
	vcCR.Namespace = m.options.Namespace
	vcCR.ResourceVersion = exist.ResourceVersion
	return cli.Update(ctx, vcCR)
}

func (m *CoreService) DeleteVisualConfig(ctx context.Context, region, tenant, name string) error {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return err
	}
	vcCR := &paiv1beta1.VisualConfig{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: m.options.Namespace,
		},
	}
	return cli.Delete(ctx, vcCR)
}

func (vc *VisualConfig) ToCR(tenant string) *paiv1beta1.VisualConfig {
	if vc.Tensorboard.Image == "" {
		if img_fromenv := os.Getenv("TENSORBOARD_IMAGE"); img_fromenv != "" {
			vc.Tensorboard.Image = img_fromenv
		} else {
			vc.Tensorboard.Image = "harbor.cloudminds.com/pai/tensorflow:2.12.0"
		}
	}
	if vc.Tensorboard.Port == 0 {
		vc.Tensorboard.Port = 6006
	}
	if vc.Tensorboard.Command == nil {
		vc.Tensorboard.Command = []string{
			"tensorboard",
			"--bind_all",
			"--detect_file_replacement",
			"true",
			"--logdir",
			vc.Tensorboard.Logdir,
			"--port",
			"6006",
		}
	}
	if vc.Tensorboard.Logdir == "" {
		vc.Tensorboard.Logdir = vc.PVC.MountPath
	}
	return &paiv1beta1.VisualConfig{
		ObjectMeta: metav1.ObjectMeta{
			Name:      vc.Name,
			Namespace: vc.Namespace,
			Labels: map[string]string{
				pai.LabelTenant: tenant,
			},
		},
		Spec: paiv1beta1.VisualConfigSpec{
			Paused: vc.Paused,
			OwnerRef: &paiv1beta1.OwnerRef{
				Name: vc.Job,
			},
			PVCRef: paiv1beta1.PVCRef{
				Name:      vc.PVC.Name,
				MountPath: vc.PVC.MountPath,
			},
			TensorBoardSpec: paiv1beta1.TensorBoardSpec{
				LogDir:  vc.Tensorboard.Logdir,
				Image:   vc.Tensorboard.Image,
				Port:    vc.Tensorboard.Port,
				Command: vc.Tensorboard.Command,
			},
		},
	}
}

func (vc *VisualConfig) fromCR(vccr *paiv1beta1.VisualConfig) {
	vc.Name = vccr.Name
	vc.Paused = vccr.Spec.Paused
	vc.Labels = vccr.Labels
	vc.Namespace = vccr.Namespace
	vc.Job = vccr.Spec.OwnerRef.Name
	vc.PVC = PVC{
		Name:      vccr.Spec.PVCRef.Name,
		MountPath: vccr.Spec.PVCRef.MountPath,
	}
	vc.Tensorboard = Tensorboard{
		Logdir:  vccr.Spec.TensorBoardSpec.LogDir,
		Image:   vccr.Spec.TensorBoardSpec.Image,
		Port:    vccr.Spec.TensorBoardSpec.Port,
		Command: vccr.Spec.TensorBoardSpec.Command,
	}
	vc.Status = VisualConfigStatus{
		Phase:  vccr.Status.TensorBoardStatus.Phase,
		Host:   vccr.Status.TensorBoardStatus.Host,
		Reason: vccr.Status.TensorBoardStatus.Reason,
	}
}
