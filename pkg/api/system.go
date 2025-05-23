package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"k8s.io/apimachinery/pkg/types"
	pluginsv1beta1 "kubegems.io/pai/pkg/apis/plugins/v1beta1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"volcano.sh/volcano/pkg/scheduler/conf"
	"xiaoshiai.cn/common/openapi"
	"xiaoshiai.cn/common/rest/api"
)

const (
	PluginsNamespace  = "kubegems-installer"
	PluginVolcanoName = "volcano"
)

type SchedulerConfig struct {
	// Actions defines the actions list of scheduler in order
	Actions []string `json:"actions"`
	// Tiers defines plugins in different tiers
	Tiers []conf.Tier `json:"tiers"`
	// Configurations is configuration for actions
	Configurations       []conf.Configuration `yaml:"configurations"`
	MetricsConfiguration map[string]string    `yaml:"metrics"`
}

func SchedulerConfigFromSchedulerConfiguration(config conf.SchedulerConfiguration) SchedulerConfig {
	return SchedulerConfig{
		Actions:              strings.Split(config.Actions, ","),
		Tiers:                config.Tiers,
		Configurations:       config.Configurations,
		MetricsConfiguration: config.MetricsConfiguration,
	}
}

func (c SchedulerConfig) ToSchedulerConfiguration() conf.SchedulerConfiguration {
	return conf.SchedulerConfiguration{
		Actions:              strings.Join(c.Actions, ","),
		Tiers:                c.Tiers,
		Configurations:       c.Configurations,
		MetricsConfiguration: c.MetricsConfiguration,
	}
}

func (s *API) GetSchedulerConfig(w http.ResponseWriter, r *http.Request) {
	s.OnRegion(w, r, func(ctx context.Context, region string) (any, error) {
		config := SchedulerConfig{}
		if err := api.Body(r, &config); err != nil {
			return nil, err
		}
		cli, err := s.service.ClientOf(region)
		if err != nil {
			return nil, err
		}
		volcanoplugin := pluginsv1beta1.Plugin{}
		if err := cli.Get(ctx, client.ObjectKey{Name: PluginVolcanoName, Namespace: PluginsNamespace}, &volcanoplugin); err != nil {
			return nil, err
		}
		type FullPluginValues struct {
			Config conf.SchedulerConfiguration `json:"config"`
		}
		typevalues := &FullPluginValues{}
		if json.Unmarshal(volcanoplugin.Spec.Values.Raw, &typevalues) != nil {
			return nil, err
		}
		existsConfig := SchedulerConfigFromSchedulerConfiguration(typevalues.Config)
		return existsConfig, nil
	})
}

func (s *API) SetSchedulerConfig(w http.ResponseWriter, r *http.Request) {
	s.OnRegion(w, r, func(ctx context.Context, region string) (any, error) {
		config := SchedulerConfig{}
		if err := api.Body(r, &config); err != nil {
			return nil, err
		}
		cli, err := s.service.ClientOf(region)
		if err != nil {
			return nil, err
		}
		volcanoplugin := pluginsv1beta1.Plugin{}
		volcanoplugin.Name = PluginVolcanoName
		volcanoplugin.Namespace = PluginsNamespace

		patch := MergePatchFromMap(map[string]any{
			"values": map[string]any{
				"config": config.ToSchedulerConfiguration(),
			},
		})
		if err := cli.Patch(ctx, &volcanoplugin, patch); err != nil {
			return nil, err
		}
		return config, nil
	})
}

type PresetSchedulerConfig struct {
	Name            string `json:"name"`
	Description     string `json:"description"`
	SchedulerConfig `json:",inline"`
}

func (s *API) ListSchedulerPresetConfigs(w http.ResponseWriter, r *http.Request) {
	s.OnRegion(w, r, func(ctx context.Context, region string) (any, error) {
		presets := []PresetSchedulerConfig{
			{
				Name:        "Default",
				Description: "Default scheduler config",
				SchedulerConfig: SchedulerConfig{
					Actions: []string{"enqueue", "allocate", "backfill"},
					Tiers: []conf.Tier{
						{
							Plugins: []conf.PluginOption{
								{Name: "priority"},
								{Name: "gang", EnabledPreemptable: new(bool)},
								{Name: "conformance"},
							},
						},
						{
							Plugins: []conf.PluginOption{
								{Name: "overcommit"},
								{Name: "drf", EnabledPreemptable: new(bool)},
								{Name: "predicates"},
								{Name: "proportion"},
								{Name: "nodeorder"},
								{Name: "binpack"},
							},
						},
					},
				},
			},
		}
		return presets, nil
	})
}

type SchedulerParameters struct {
	Actions []SchedulerAction `json:"actions"`
	Plugins []SchedulerPlugin `json:"plugins"`
}

type SchedulerAction struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type SchedulerPlugin struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Schema      openapi.Schema `json:"schema"`
}

func (s *API) GetSchedulerParameters(w http.ResponseWriter, r *http.Request) {
	s.OnRegion(w, r, func(ctx context.Context, region string) (any, error) {
		params := SchedulerParameters{
			Actions: []SchedulerAction{
				{
					Name: "reclaim",
				},
				{
					Name: "allocate",
				},
				{
					Name: "backfill",
				},
				{
					Name: "preempt",
				},
				{
					Name: "enqueue",
				},
				{
					Name: "shuffle",
				},
			},
			Plugins: []SchedulerPlugin{
				{
					Name:        "drf",
					Description: "Dominant Resource Fairness scheduling plugin",
					Schema:      openapi.Schema{},
				},
				{
					Name:        "gang",
					Description: "Gang scheduling plugin",
					Schema:      openapi.Schema{},
				},
				{
					Name:        "deviceshare",
					Description: "Device sharing scheduling plugin",
					Schema:      openapi.Schema{},
				},
				{
					Name:        "predicates",
					Description: "Predicates scheduling plugin",
					Schema:      openapi.Schema{},
				},
				{
					Name:        "priority",
					Description: "Priority scheduling plugin",
					Schema:      openapi.Schema{},
				},
				{
					Name:        "nodeorder",
					Description: "Node order scheduling plugin",
					Schema:      openapi.Schema{},
				},
				{
					Name:        "conformance",
					Description: "Conformance scheduling plugin",
					Schema:      openapi.Schema{},
				},
				{
					Name:        "binpack",
					Description: "Binpack scheduling plugin",
					Schema:      openapi.Schema{},
				},
				{
					Name:        "tdm",
					Description: "Topology Domain Management scheduling plugin",
					Schema:      openapi.Schema{},
				},
				{
					Name:        "overcommit",
					Description: "Overcommit scheduling plugin",
					Schema:      openapi.Schema{},
				},
				{
					Name:        "sla",
					Description: "Service Level Agreement scheduling plugin",
					Schema:      openapi.Schema{},
				},
				{
					Name:        "tasktopology",
					Description: "Task topology scheduling plugin",
					Schema:      openapi.Schema{},
				},
				{
					Name:        "numaaware",
					Description: "NUMA aware scheduling plugin",
					Schema:      openapi.Schema{},
				},
				{
					Name:        "cdp",
					Description: "Custom Data Placement scheduling plugin",
					Schema:      openapi.Schema{},
				},
				{
					Name:        "rescheduling",
					Description: "Rescheduling plugin",
					Schema:      openapi.Schema{},
				},
				{
					Name:        "usage",
					Description: "Usage scheduling plugin",
					Schema:      openapi.Schema{},
				},
				{
					Name:        "pdb",
					Description: "Pod Disruption Budget scheduling plugin",
					Schema:      openapi.Schema{},
				},
				{
					Name:        "nodegroup",
					Description: "Node group scheduling plugin",
					Schema:      openapi.Schema{},
				},
				{
					Name:        "proportion",
					Description: "Proportion scheduling plugin (for queues)",
					Schema:      openapi.Schema{},
				},
				{
					Name:        "capacity",
					Description: "Capacity scheduling plugin (for queues)",
					Schema:      openapi.Schema{},
				},
				{
					Name:        "extender",
					Description: "Extender scheduling plugin",
					Schema:      openapi.Schema{},
				},
				{
					Name:        "resourcequota",
					Description: "Resource quota scheduling plugin",
					Schema:      openapi.Schema{},
				},
			},
		}
		return params, nil
	})
}

func MergePatchFromMap(kvs map[string]any) client.Patch {
	data, err := json.Marshal(kvs)
	if err != nil {
		panic(err)
	}
	return client.RawPatch(types.MergePatchType, data)
}

func (s *API) SystemGroup() api.Group {
	return api.
		NewGroup("/regions/{region}").
		SubGroup(
			api.NewGroup("/schedulers/default").
				Tag("Schedulers").
				Route(
					api.GET("/config").
						To(s.GetSchedulerConfig).
						Response(SchedulerConfig{}).
						Operation("get scheduler config"),

					api.PUT("/config").
						Operation("set scheduler config").
						To(s.SetSchedulerConfig).
						Param(
							api.BodyParam("config", SchedulerConfig{}),
						),

					api.GET("/parameters").
						To(s.GetSchedulerParameters).
						Response(SchedulerParameters{}).
						Operation("get scheduler parameters"),

					api.GET("/preset-configs").
						To(s.ListSchedulerPresetConfigs).
						Response([]PresetSchedulerConfig{}).
						Operation("list scheduler presets"),
				),
		)
}
