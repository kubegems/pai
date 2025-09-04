// Copyright 2025 The Kubegems Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package service

import (
	"context"
	"fmt"
	"reflect"

	"golang.org/x/exp/maps"
	"golang.org/x/exp/slices"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/selection"
	"kubegems.io/pai/pkg/apis/pai"
	"kubegems.io/pai/pkg/apis/pai/v1beta1"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	"kubegems.io/pai/pkg/controller"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	NameJobNameSeparator = "@"
)

type Downloaders []Downloader

func (d Downloaders) ToDownloadersSpec(kind StorageSetKind) []paiv1beta1.StorageDownloader {
	downloaders := make([]paiv1beta1.StorageDownloader, len(d))
	for i, downloader := range d {
		downloaders[i] = paiv1beta1.StorageDownloader{
			Name:   downloader.Name,
			Kind:   downloader.Kind,
			Config: paiv1beta1.StorageDownloaderConfig(downloader.Config.DeepCopy()),
		}
	}
	return downloaders
}

func parseStorageSetDownloaders(ss *paiv1beta1.StorageSet, sset *StorageSet) []Downloader {
	downloaders := map[string]Downloader{}
	for _, d := range ss.Spec.Downloaders {
		downloaders[d.Name] = Downloader{
			StorageDownloaderState: v1beta1.StorageDownloaderState{StorageDownloader: d},
			StorageSetName:         sset.Name,
			StorageSetKind:         sset.Kind,
			FullName:               string(sset.Kind) + "/" + sset.Name + NameJobNameSeparator + d.Name,
			Tenant:                 sset.Tenant,
			CreateTimestamp:        ss.CreationTimestamp,
			Creator:                sset.Creator,
		}
	}
	for _, s := range ss.Status.DownloaderStates {
		d, ok := downloaders[s.Name]
		if !ok {
			continue
		}
		down := d.StorageDownloader
		d.StorageDownloaderState = *s.DeepCopy()
		d.StorageDownloader = down
		d.Phase = s.PodStatus
		downloaders[s.Name] = d
	}
	return maps.Values(downloaders)
}

type ListDownloaderOptions struct {
	StorageSetNames []string
	StorageSetKinds []string
	ExcludeKinds    []string
	Tenant          string
	Region          string
}

type Downloader struct {
	paiv1beta1.StorageDownloaderState `json:",inline"`
	StorageSetName                    string         `json:"storageSetName"`
	StorageSetKind                    StorageSetKind `json:"storageSetKind"`
	FullName                          string         `json:"fullName"`
	Tenant                            string         `json:"tenant"`
	Region                            string         `json:"region"`
	Creator                           string         `json:"creator"`
	CreateTimestamp                   metav1.Time    `json:"createTimestamp,omitempty"`
	Phase                             string         `json:"phase"`
}

func (m *CoreService) ListStorageSetDownloaders(ctx context.Context, region string,
	opts ListDownloaderOptions,
) ([]Downloader, error) {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return nil, err
	}
	sslist := &paiv1beta1.StorageSetList{}

	// nolint: nestif
	if len(opts.StorageSetNames) == 1 && len(opts.StorageSetKinds) == 1 {
		sset := StorageSet{
			Base:   Base{Name: opts.StorageSetNames[0]},
			Kind:   StorageSetKind(opts.StorageSetKinds[0]),
			Tenant: opts.Tenant,
		}
		ss := &paiv1beta1.StorageSet{}
		sset.To(ss, m.options.Namespace)
		if err := cli.Get(ctx, client.ObjectKeyFromObject(ss), ss); err != nil {
			return nil, err
		}
		sslist.Items = []paiv1beta1.StorageSet{*ss}
	} else {
		labelSel := labels.NewSelector()
		if len(opts.StorageSetKinds) != 0 {
			req, err := labels.NewRequirement(pai.LabelStorageSetKind, selection.In, opts.StorageSetKinds)
			if err != nil {
				return nil, err
			}
			labelSel = labelSel.Add(*req)
		}
		if err := cli.List(ctx, sslist,
			client.InNamespace(m.options.Namespace),
			client.MatchingLabelsSelector{Selector: labelSel}); err != nil {
			return nil, err
		}
	}
	list := []Downloader{}
	for _, ss := range sslist.Items {
		sset := StorageSet{Base: Base{Name: ss.Name}, Tenant: opts.Tenant}
		sset.FromWithOptions(&ss, false)
		for _, d := range sset.Downloaders {
			if opts.Tenant != "" && d.Tenant != opts.Tenant {
				continue
			}
			if slices.Contains(opts.ExcludeKinds, string(d.Kind)) {
				continue
			}
			if len(opts.StorageSetNames) > 0 && !slices.Contains(opts.StorageSetNames, d.StorageSetName) {
				continue
			}
			list = append(list, d)
		}
	}
	return list, nil
}

type StorageSetDownloaderCmdAction string

const (
	StorageSetDownloaderCmdActionRestart StorageSetDownloaderCmdAction = "restart"
	StorageSetDownloaderCmdActionStop    StorageSetDownloaderCmdAction = "stop"
	StorageSetDownloaderCmdActionStart   StorageSetDownloaderCmdAction = "start"
)

type StorageSetDownloaderCmd struct {
	StorageSetKind StorageSetKind                `json:"storageSetKind"`
	StorageSetName string                        `json:"storageSetName"`
	Name           string                        `json:"name"`
	Action         StorageSetDownloaderCmdAction `json:"action"`
}

func (m *CoreService) ApplyStorageSetDownloader(
	ctx context.Context, region string, tenant string, downloader Downloader,
) error {
	return m.patchStorageSet(ctx, region, tenant, downloader.StorageSetName, string(downloader.StorageSetKind),
		func(ss *paiv1beta1.StorageSet) error {
			index := slices.IndexFunc(ss.Spec.Downloaders, func(val paiv1beta1.StorageDownloader) bool {
				return val.Name == downloader.Name
			})
			if index < 0 {
				// add downloader
				ss.Spec.Downloaders = append(ss.Spec.Downloaders, paiv1beta1.StorageDownloader{
					Name:   downloader.Name,
					Kind:   downloader.Kind,
					Config: downloader.Config,
				})
			} else {
				// update downloader
				ss.Spec.Downloaders[index].Kind = downloader.Kind
				ss.Spec.Downloaders[index].Config = downloader.Config
			}
			return nil
		},
	)
}

func (m *CoreService) RemoveStorageSetDownloader(
	ctx context.Context, region string, tenant string, downloader Downloader,
) error {
	return m.patchStorageSet(ctx, region, tenant, downloader.StorageSetName, string(downloader.StorageSetKind),
		func(ss *paiv1beta1.StorageSet) error {
			index := slices.IndexFunc(ss.Spec.Downloaders, func(val paiv1beta1.StorageDownloader) bool {
				return val.Name == downloader.Name
			})
			if index >= 0 {
				// remove downloader
				ss.Spec.Downloaders = append(ss.Spec.Downloaders[:index], ss.Spec.Downloaders[index+1:]...)
			}
			return nil
		},
	)
}

func (m *CoreService) ControlStorageSetDownloader(
	ctx context.Context, region string, tenant string, cmd StorageSetDownloaderCmd,
) error {
	ssname, sskind, downname := cmd.StorageSetName, string(cmd.StorageSetKind), cmd.Name
	return m.patchStorageSet(ctx, region, tenant, ssname, string(sskind),
		func(ss *paiv1beta1.StorageSet) error {
			for i := range ss.Spec.Downloaders {
				if ss.Spec.Downloaders[i].Name == downname {
					switch cmd.Action {
					case StorageSetDownloaderCmdActionRestart:
						// reset status
						state := controller.GetStorageSetDownloaderState(downname, &ss.Status)
						state.StartTimestamp = nil
						state.CompletionTimestamp = nil
						state.Message = ""
					case StorageSetDownloaderCmdActionStart:
						// unset paused
						delete(ss.Spec.Downloaders[i].Config, paiv1beta1.StorageDownloaderConfigPaused)
					case StorageSetDownloaderCmdActionStop:
						// set paused
						if ss.Spec.Downloaders[i].Config == nil {
							ss.Spec.Downloaders[i].Config = map[string]string{}
						}
						ss.Spec.Downloaders[i].Config[paiv1beta1.StorageDownloaderConfigPaused] = "true"
					}
					return nil
				}
			}
			return fmt.Errorf("downloader %s not found", downname)
		},
	)
}

func (m *CoreService) RefreshStorageSetDownloaders(ctx context.Context, region, tenant, name, sskind string) error {
	return m.patchStorageSet(ctx, region, tenant, name, sskind, func(ss *paiv1beta1.StorageSet) error {
		ss.Status.DownloaderStates = nil
		return nil
	})
}

func (m *CoreService) patchStorageSet(ctx context.Context, region, tenant, storageset, sskind string,
	fn func(ss *paiv1beta1.StorageSet) error,
) error {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return err
	}
	sset := StorageSet{Base: Base{Name: storageset}, Tenant: tenant, Kind: StorageSetKind(sskind)}
	ss := &paiv1beta1.StorageSet{}
	sset.To(ss, m.options.Namespace)
	if err := cli.Get(ctx, client.ObjectKeyFromObject(ss), ss); err != nil {
		return err
	}
	originss := ss.DeepCopy()
	if err := fn(ss); err != nil {
		return err
	}
	if !reflect.DeepEqual(originss.Status, ss.Status) {
		return cli.Status().Patch(ctx, ss, client.MergeFrom(originss))
	}
	return cli.Patch(ctx, ss, client.MergeFrom(originss))
}
