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
	"testing"

	"k8s.io/utils/ptr"

	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
)

func TestGetTotalReplicas(t *testing.T) {
	tests := []struct {
		name     string
		job      *paiv1beta1.Job
		expected int64
	}{
		{
			name: "with replicas specified",
			job: &paiv1beta1.Job{
				Spec: paiv1beta1.JobSpec{
					Replicas: ptr.To[int32](5),
				},
			},
			expected: 5,
		},
		{
			name: "without replicas but with roles",
			job: &paiv1beta1.Job{
				Spec: paiv1beta1.JobSpec{
					Roles: []paiv1beta1.JobRole{
						{
							Name:     "worker",
							Replicas: 3,
						},
					},
				},
			},
			expected: 3,
		},
		{
			name: "no replicas and no roles",
			job: &paiv1beta1.Job{
				Spec: paiv1beta1.JobSpec{},
			},
			expected: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := getTotalReplicas(tt.job)
			if result != tt.expected {
				t.Errorf("expected %d but got %d", tt.expected, result)
			}
		})
	}
}

func TestRoleToPorts(t *testing.T) {
	provider := &NativeJobProvider{}

	role := paiv1beta1.JobRole{
		Ports: []paiv1beta1.JobSpecPort{
			{
				Name: "http",
				Port: 8080,
			},
			{
				Name: "grpc",
				Port: 9090,
			},
		},
	}

	ports := provider.roleToPorts(role)

	if len(ports) != 2 {
		t.Errorf("expected 2 ports but got %d", len(ports))
	}

	if ports[0].Name != "http" || ports[0].ContainerPort != 8080 {
		t.Errorf("expected first port to be http:8080 but got %s:%d", ports[0].Name, ports[0].ContainerPort)
	}

	if ports[1].Name != "grpc" || ports[1].ContainerPort != 9090 {
		t.Errorf("expected second port to be grpc:9090 but got %s:%d", ports[1].Name, ports[1].ContainerPort)
	}
}

func TestRoleToVolumeMounts(t *testing.T) {
	provider := &NativeJobProvider{}

	role := paiv1beta1.JobRole{
		Mounts: []paiv1beta1.StorageSetMount{
			{
				Name:     "data",
				Path:     "/data",
				Readonly: true,
			},
			{
				Name:     "cache",
				Path:     "/cache",
				Readonly: false,
			},
		},
	}

	mounts := provider.roleToVolumeMounts(role)

	if len(mounts) != 2 {
		t.Errorf("expected 2 mounts but got %d", len(mounts))
	}

	if mounts[0].Name != "data" || mounts[0].MountPath != "/data" || !mounts[0].ReadOnly {
		t.Errorf("expected first mount to be data:/data readonly but got %s:%s readonly=%v",
			mounts[0].Name, mounts[0].MountPath, mounts[0].ReadOnly)
	}

	if mounts[1].Name != "cache" || mounts[1].MountPath != "/cache" || mounts[1].ReadOnly {
		t.Errorf("expected second mount to be cache:/cache readonly=false but got %s:%s readonly=%v",
			mounts[1].Name, mounts[1].MountPath, mounts[1].ReadOnly)
	}
}

func TestRoleToSecurityContext(t *testing.T) {
	provider := &NativeJobProvider{}

	t.Run("no security context", func(t *testing.T) {
		role := paiv1beta1.JobRole{}
		ctx := provider.roleToSecurityContext(role)
		if ctx != nil {
			t.Errorf("expected nil security context but got %+v", ctx)
		}
	})

	t.Run("privileged role", func(t *testing.T) {
		role := paiv1beta1.JobRole{
			Privileged: true,
		}
		ctx := provider.roleToSecurityContext(role)
		if ctx == nil || ctx.Privileged == nil || !*ctx.Privileged {
			t.Errorf("expected privileged security context but got %+v", ctx)
		}
	})

	t.Run("role with user", func(t *testing.T) {
		uid := int64(1000)
		gid := int64(1000)
		role := paiv1beta1.JobRole{
			User: &paiv1beta1.JobRoleUser{
				UID: &uid,
				GID: &gid,
			},
		}
		ctx := provider.roleToSecurityContext(role)
		if ctx == nil || ctx.RunAsUser == nil || *ctx.RunAsUser != 1000 {
			t.Errorf("expected runAsUser 1000 but got %+v", ctx)
		}
		if ctx == nil || ctx.RunAsGroup == nil || *ctx.RunAsGroup != 1000 {
			t.Errorf("expected runAsGroup 1000 but got %+v", ctx)
		}
	})
}
