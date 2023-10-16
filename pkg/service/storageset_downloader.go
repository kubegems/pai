package service

import (
	"context"
	"fmt"

	"golang.org/x/exp/maps"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	"kubegems.io/pai/pkg/controller"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	NameJobNameSeparator = "@"
)

type ListDownloaderOptions struct {
	StorageSetName string
	Kind           string
	Tenant         string
}

const (
	DownloaderPhasePending   = "Pending"
	DownloaderPhaseRunning   = "Running"
	DownloaderPhaseSucceeded = "Succeeded"
	DownloaderPhasePaused    = "Paused"
)

type Downloader struct {
	Name                string                             `json:"name,omitempty"`
	StorageSetName      string                             `json:"storageSetName"`
	JobName             string                             `json:"jobName"`
	Kind                paiv1beta1.StorageDownloaderKind   `json:"kind,omitempty"`
	Config              paiv1beta1.StorageDownloaderConfig `json:"config,omitempty"`
	Tenant              string                             `json:"tenant"`
	Creator             string                             `json:"creator"`
	Message             string                             `json:"message,omitempty"`
	CreateTimestamp     metav1.Time                        `json:"createTimestamp,omitempty"`
	StartTimestamp      *metav1.Time                       `json:"startTimestamp,omitempty"`
	CompletionTimestamp *metav1.Time                       `json:"completionTimestamp,omitempty"`
	Phase               string                             `json:"phase,omitempty"`
}

func (m *CoreService) ListStorageSetDownloaders(ctx context.Context, region string,
	opts ListDownloaderOptions,
) ([]Downloader, error) {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return nil, err
	}
	if opts.StorageSetName != "" {
		sset := StorageSet{Base: Base{Name: opts.StorageSetName}, Tenant: opts.Tenant}
		ss := &paiv1beta1.StorageSet{}
		sset.To(ss, m.options.Namespace)
		if err := cli.Get(ctx, client.ObjectKeyFromObject(ss), ss); err != nil {
			return nil, err
		}
		return parseStorageSetDownloaders(ss, opts), nil
	}
	sslist := &paiv1beta1.StorageSetList{}
	if err := cli.List(ctx, sslist, client.InNamespace(m.options.Namespace)); err != nil {
		return nil, err
	}
	list := []Downloader{}
	for _, ss := range sslist.Items {
		list = append(list, parseStorageSetDownloaders(&ss, opts)...)
	}
	return list, nil
}

func parseStorageSetDownloaders(ss *paiv1beta1.StorageSet, options ListDownloaderOptions) []Downloader {
	sset := StorageSet{}
	sset.From(ss)
	if options.Tenant != "" && sset.Tenant != options.Tenant {
		return nil
	}
	downloaders := map[string]Downloader{}
	for _, d := range ss.Spec.Downloaders {
		kind := d.Kind
		if options.Kind != "" && options.Kind != string(kind) {
			continue
		}
		downloaders[d.Name] = Downloader{
			Name:            string(sset.Kind) + "/" + sset.Name + NameJobNameSeparator + d.Name,
			StorageSetName:  sset.Name,
			JobName:         d.Name,
			Tenant:          sset.Tenant,
			Kind:            kind,
			Config:          d.Config,
			CreateTimestamp: ss.CreationTimestamp,
			Creator:         sset.Creator,
		}
	}
	for _, s := range ss.Status.DownloaderStates {
		if d, ok := downloaders[s.Name]; ok {
			d.Message = s.Message
			d.StartTimestamp = s.StartTimestamp
			d.CompletionTimestamp = s.CompletionTimestamp

			if d.CompletionTimestamp != nil {
				d.Phase = DownloaderPhaseSucceeded
				if d.Message == "paused" {
					d.Phase = DownloaderPhasePaused
				}
			} else if d.StartTimestamp != nil {
				d.Phase = DownloaderPhaseRunning
			} else {
				d.Phase = DownloaderPhasePending
			}

			downloaders[s.Name] = d
		}
	}
	return maps.Values(downloaders)
}

type StorageSetDownloaderCmdAction string

const (
	StorageSetDownloaderCmdActionRestart StorageSetDownloaderCmdAction = "restart"
	StorageSetDownloaderCmdActionStop    StorageSetDownloaderCmdAction = "stop"
)

type StorageSetDownloaderCmd struct {
	Kind           StorageSetKind                `json:"kind"`
	StorageSetName string                        `json:"storageSetName"`
	DownloaderName string                        `json:"downloaderName"`
	Action         StorageSetDownloaderCmdAction `json:"action"`
}

func (m *CoreService) ControlStorageSetDownloader(
	ctx context.Context, region string, tenant string, cmd StorageSetDownloaderCmd,
) error {
	cli, err := m.c.ClientOf(region)
	if err != nil {
		return err
	}
	sset := StorageSet{Base: Base{Name: cmd.StorageSetName}, Tenant: tenant, Kind: cmd.Kind}
	ss := &paiv1beta1.StorageSet{}
	sset.To(ss, m.options.Namespace)
	if err := cli.Get(ctx, client.ObjectKeyFromObject(ss), ss); err != nil {
		return err
	}
	originss := ss.DeepCopy()
	for i := range ss.Spec.Downloaders {
		if ss.Spec.Downloaders[i].Name == cmd.DownloaderName {
			switch cmd.Action {
			case StorageSetDownloaderCmdActionRestart:
				// reset status
				state := controller.GetStorageSetDownloaderState(cmd.DownloaderName, &ss.Status)
				state.StartTimestamp = nil
				state.CompletionTimestamp = nil
				state.Message = ""
			case StorageSetDownloaderCmdActionStop:
				// set paused
				if ss.Spec.Downloaders[i].Config == nil {
					ss.Spec.Downloaders[i].Config = map[string]string{}
				}
				ss.Spec.Downloaders[i].Config[paiv1beta1.StorageDownloaderConfigPaused] = "true"
			}
			return cli.Patch(ctx, ss, client.MergeFrom(originss))
		}
	}
	return fmt.Errorf("downloader %s not found", cmd.DownloaderName)
}
