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

package api

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	pluginsv1beta1 "kubegems.io/pai/pkg/apis/plugins/v1beta1"
	"kubegems.io/pai/pkg/bootstrap"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"
	hypernodev1alpha1 "volcano.sh/apis/pkg/apis/topology/v1alpha1"
	"volcano.sh/volcano/pkg/scheduler/conf"
	"xiaoshiai.cn/common/collections"
	"xiaoshiai.cn/common/errors"
	"xiaoshiai.cn/common/openapi"
	"xiaoshiai.cn/common/rest/api"
)

const (
	PluginsNamespace = "kubegems-installer"

	PluginSchedulerName   = "xpai-scheduler"
	PluginDeschedulerName = "xpai-descheduler"
)

var _ conf.SchedulerConfiguration

// SchedulerConfig is frontend friendly version of [conf.SchedulerConfiguration].
type SchedulerConfig struct {
	Actions              []string               `json:"actions"`
	Tiers                []SchedulerConfigTier  `json:"tiers"`
	Configurations       []VolcanoConfiguration `json:"configurations,omitempty"`
	MetricsConfiguration map[string]string      `json:"metrics,omitempty"`
}

type SchedulerConfigTier struct {
	Plugins []SchedulerConfigPlugin `json:"plugins"`
}

type SchedulerConfigPlugin struct {
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments,omitempty"`
}

func (s SchedulerConfigPlugin) ToVolcanoPluginOption() VolcanoPluginOption {
	toBoolPtr := func(v any) *bool {
		if b, ok := v.(bool); ok {
			return &b
		}
		return nil
	}
	ret := VolcanoPluginOption{
		Name:      s.Name,
		Arguments: make(map[string]any, len(s.Arguments)),
	}
	for k, v := range s.Arguments {
		switch k {
		case "enableJobOrder":
			ret.EnabledJobOrder = toBoolPtr(v)
		case "enablePreemptable":
			ret.EnabledPreemptable = toBoolPtr(v)
		case "enableHierarchy":
			ret.EnabledHierarchy = toBoolPtr(v)
		case "enableJobReady":
			ret.EnabledJobReady = toBoolPtr(v)
		case "enableJobPipelined":
			ret.EnabledJobPipelined = toBoolPtr(v)
		case "enableTaskOrder":
			ret.EnabledTaskOrder = toBoolPtr(v)
		case "enableReclaimable":
			ret.EnabledReclaimable = toBoolPtr(v)
		case "enablePreemptive":
			ret.EnablePreemptive = toBoolPtr(v)
		case "enableQueueOrder":
			ret.EnabledQueueOrder = toBoolPtr(v)
		case "enableClusterOrder":
			ret.EnabledClusterOrder = toBoolPtr(v)
		case "enablePredicate":
			ret.EnabledPredicate = toBoolPtr(v)
		case "enableBestNode":
			ret.EnabledBestNode = toBoolPtr(v)
		case "enableNodeOrder":
			ret.EnabledNodeOrder = toBoolPtr(v)
		case "enableTargetJob":
			ret.EnabledTargetJob = toBoolPtr(v)
		case "enableReservedNodes":
			ret.EnabledReservedNodes = toBoolPtr(v)
		case "enableJobEnqueued":
			ret.EnabledJobEnqueued = toBoolPtr(v)
		case "enabledVictim":
			ret.EnabledVictim = toBoolPtr(v)
		case "enableJobStarving":
			ret.EnabledJobStarving = toBoolPtr(v)
		case "enabledOverused":
			ret.EnabledOverused = toBoolPtr(v)
		case "enabledAllocatable":
			ret.EnabledAllocatable = toBoolPtr(v)
		default:
			// other arguments are passed as-is
			ret.Arguments[k] = v
		}
	}
	return ret
}

// SchedulerConfConfiguration is [conf.SchedulerConfiguration] for scheduler
type VolcanoSchedulerConfiguration struct {
	Actions              string                 `json:"actions"`
	Tiers                []VolcanoTier          `json:"tiers"`
	Configurations       []VolcanoConfiguration `json:"configurations,omitempty"`
	MetricsConfiguration map[string]string      `json:"metrics,omitempty"`
}

// VolcanoConfiguration is [conf.Configuration]
type VolcanoConfiguration struct {
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments"`
}

// VolcanoTier is [conf.Tier]
type VolcanoTier struct {
	Plugins []VolcanoPluginOption `json:"plugins"`
}

// PluginOption is [conf.PluginOption]
type VolcanoPluginOption struct {
	Name                 string         `json:"name"`
	EnabledJobOrder      *bool          `json:"enableJobOrder,omitempty"`
	EnabledPreemptable   *bool          `json:"enablePreemptable,omitempty"`
	EnabledHierarchy     *bool          `json:"enableHierarchy,omitempty"`
	EnabledJobReady      *bool          `json:"enableJobReady,omitempty"`
	EnabledJobPipelined  *bool          `json:"enableJobPipelined,omitempty"`
	EnabledTaskOrder     *bool          `json:"enableTaskOrder,omitempty"`
	EnabledReclaimable   *bool          `json:"enableReclaimable,omitempty"`
	EnablePreemptive     *bool          `json:"enablePreemptive,omitempty"`
	EnabledQueueOrder    *bool          `json:"enableQueueOrder,omitempty"`
	EnabledClusterOrder  *bool          `json:"enableClusterOrder,omitempty"`
	EnabledPredicate     *bool          `json:"enablePredicate,omitempty"`
	EnabledBestNode      *bool          `json:"enableBestNode,omitempty"`
	EnabledNodeOrder     *bool          `json:"enableNodeOrder,omitempty"`
	EnabledTargetJob     *bool          `json:"enableTargetJob,omitempty"`
	EnabledReservedNodes *bool          `json:"enableReservedNodes,omitempty"`
	EnabledJobEnqueued   *bool          `json:"enableJobEnqueued,omitempty"`
	EnabledVictim        *bool          `json:"enabledVictim,omitempty"`
	EnabledJobStarving   *bool          `json:"enableJobStarving,omitempty"`
	EnabledOverused      *bool          `json:"enabledOverused,omitempty"`
	EnabledAllocatable   *bool          `json:"enabledAllocatable,omitempty"`
	Arguments            map[string]any `json:"arguments,omitempty"`
}

func SchedulerConfigPluginFrom(plugin VolcanoPluginOption) SchedulerConfigPlugin {
	setMapValue := func(m map[string]any, key string, value *bool) {
		if value != nil {
			m[key] = *value
		}
	}
	ret := SchedulerConfigPlugin{
		Name:      plugin.Name,
		Arguments: make(map[string]any, len(plugin.Arguments)),
	}
	setMapValue(ret.Arguments, "enableJobOrder", plugin.EnabledJobOrder)
	setMapValue(ret.Arguments, "enablePreemptable", plugin.EnabledPreemptable)
	setMapValue(ret.Arguments, "enableHierarchy", plugin.EnabledHierarchy)
	setMapValue(ret.Arguments, "enableJobReady", plugin.EnabledJobReady)
	setMapValue(ret.Arguments, "enableJobPipelined", plugin.EnabledJobPipelined)
	setMapValue(ret.Arguments, "enableTaskOrder", plugin.EnabledTaskOrder)
	setMapValue(ret.Arguments, "enableReclaimable", plugin.EnabledReclaimable)
	setMapValue(ret.Arguments, "enablePreemptive", plugin.EnablePreemptive)
	setMapValue(ret.Arguments, "enableQueueOrder", plugin.EnabledQueueOrder)
	setMapValue(ret.Arguments, "enableClusterOrder", plugin.EnabledClusterOrder)
	setMapValue(ret.Arguments, "enablePredicate", plugin.EnabledPredicate)
	setMapValue(ret.Arguments, "enableBestNode", plugin.EnabledBestNode)
	setMapValue(ret.Arguments, "enableNodeOrder", plugin.EnabledNodeOrder)
	setMapValue(ret.Arguments, "enableTargetJob", plugin.EnabledTargetJob)
	setMapValue(ret.Arguments, "enableReservedNodes", plugin.EnabledReservedNodes)
	setMapValue(ret.Arguments, "enableJobEnqueued", plugin.EnabledJobEnqueued)
	setMapValue(ret.Arguments, "enabledVictim", plugin.EnabledVictim)
	setMapValue(ret.Arguments, "enableJobStarving", plugin.EnabledJobStarving)
	setMapValue(ret.Arguments, "enabledOverused", plugin.EnabledOverused)
	setMapValue(ret.Arguments, "enabledAllocatable", plugin.EnabledAllocatable)
	maps.Copy(ret.Arguments, plugin.Arguments)
	return ret
}

func SchedulerConfigFromSchedulerConfiguration(config VolcanoSchedulerConfiguration) SchedulerConfig {
	tiers := make([]SchedulerConfigTier, len(config.Tiers))
	for i, tier := range config.Tiers {
		plugins := make([]SchedulerConfigPlugin, len(tier.Plugins))
		for j, plugin := range tier.Plugins {
			plugins[j] = SchedulerConfigPluginFrom(plugin)
		}
		tiers[i] = SchedulerConfigTier{Plugins: plugins}
	}
	return SchedulerConfig{
		Actions:              strings.Split(config.Actions, ","),
		Tiers:                tiers,
		Configurations:       config.Configurations,
		MetricsConfiguration: config.MetricsConfiguration,
	}
}

func (c SchedulerConfig) ToVolcanoSchedulerConfiguration() VolcanoSchedulerConfiguration {
	tiers := make([]VolcanoTier, len(c.Tiers))
	for i, tier := range c.Tiers {
		plugins := make([]VolcanoPluginOption, len(tier.Plugins))
		for j, plugin := range tier.Plugins {
			plugins[j] = plugin.ToVolcanoPluginOption()
		}
		tiers[i] = VolcanoTier{Plugins: plugins}
	}
	if c.MetricsConfiguration == nil {
		c.MetricsConfiguration = map[string]string{"type": "prometheus_adaptor"}
	}
	return VolcanoSchedulerConfiguration{
		Actions:              strings.Join(c.Actions, ","),
		Tiers:                tiers,
		Configurations:       c.Configurations,
		MetricsConfiguration: c.MetricsConfiguration,
	}
}

var DefaultSchedulerConfig = SchedulerConfig{
	Actions: []string{
		"enqueue",
		"allocate",
		"reclaim",
		"preempt",
		"backfill",
	},
	Tiers: []SchedulerConfigTier{
		{
			Plugins: []SchedulerConfigPlugin{
				{Name: "priority"},
				{Name: "gang", Arguments: map[string]any{"enablePreemptable": true}},
				{Name: "conformance"},
			},
		},
		{
			Plugins: []SchedulerConfigPlugin{
				{
					Name: "overcommit",
					Arguments: map[string]any{
						"overcommit-factor": 2.0,
					},
				},
				{Name: "drf", Arguments: map[string]any{"enablePreemptable": true}},
				{Name: "predicates"},
				{Name: "deviceshare"},
				{Name: "proportion"},
				{Name: "nodeorder"},
				{
					Name: "binpack",
					Arguments: map[string]any{
						"binpack.cpu":                              5,
						"binpack.weight":                           10,
						"binpack.resources.nvidia.com/gpu":         10,
						"binpack.resources.volcano.sh/vgpu-number": 10,
					},
				},
				{
					Name: "numa-aware",
					Arguments: map[string]any{
						"weight": 10,
					},
				},
			},
		},
	},
}

type PartialSchedulerPluginValues struct {
	SchedulerConfig VolcanoSchedulerConfiguration `json:"schedulerConfig"`
}

func (s *API) GetSchedulerConfig(w http.ResponseWriter, r *http.Request) {
	s.OnRegion(w, r, func(ctx context.Context, region string) (any, error) {
		cli, err := s.service.ClientOf(region)
		if err != nil {
			return nil, err
		}
		schedulerplugin := pluginsv1beta1.Plugin{}
		if err := cli.Get(ctx, client.ObjectKey{Name: PluginSchedulerName, Namespace: PluginsNamespace}, &schedulerplugin); err != nil {
			return nil, err
		}
		typevalues := &PartialSchedulerPluginValues{}
		if json.Unmarshal(schedulerplugin.Spec.Values.Raw, &typevalues) != nil {
			return nil, err
		}
		// no custom actions defined, use default config
		if typevalues.SchedulerConfig.Actions == "" {
			return DefaultSchedulerConfig, nil
		}
		return SchedulerConfigFromSchedulerConfiguration(typevalues.SchedulerConfig), nil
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
		schedulerplugin := pluginsv1beta1.Plugin{}
		schedulerplugin.Name = PluginSchedulerName
		schedulerplugin.Namespace = PluginsNamespace

		patch := MergePatchFromMap(map[string]any{
			"spec": map[string]any{
				"values": PartialSchedulerPluginValues{
					SchedulerConfig: config.ToVolcanoSchedulerConfiguration(),
				},
			},
		})
		if err := cli.Patch(ctx, &schedulerplugin, patch); err != nil {
			return nil, err
		}
		return config, nil
	})
}

func MergePatchFromMap(kvs map[string]any) client.Patch {
	data, err := json.Marshal(kvs)
	if err != nil {
		panic(err)
	}
	return client.RawPatch(types.MergePatchType, data)
}

type SchedulerActionParams struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type SchedulerPluginParams struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Schema      *openapi.Schema `json:"schema"`
}

func (s *API) GetSchedulerParameters(w http.ResponseWriter, r *http.Request) {
	s.OnRegion(w, r, func(ctx context.Context, region string) (any, error) {
		return s.GetSchedulerParams(ctx)
	})
}

type SchedulerParameters struct {
	Actions []SchedulerActionParams `json:"actions"`
	Plugins []SchedulerPluginParams `json:"plugins"`
	Presets []PresetSchedulerConfig `json:"presets"`
}

type PresetSchedulerConfig struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Config      SchedulerConfig `json:"config"`
}

func (s *API) GetSchedulerParams(ctx context.Context) (SchedulerParameters, error) {
	params := SchedulerParameters{}
	data, err := bootstrap.GetVolcanoParametersFile()
	if err != nil {
		return params, err
	}
	if err := yaml.Unmarshal(data, &params); err != nil {
		return params, err
	}
	return params, nil
}

type DeschedulerConfig map[string]any

func (s *API) GetDeschedulerConfig(w http.ResponseWriter, r *http.Request) {
	s.OnRegion(w, r, func(ctx context.Context, region string) (any, error) {
		cli, err := s.service.ClientOf(region)
		if err != nil {
			return nil, err
		}
		schedulerplugin := pluginsv1beta1.Plugin{}
		if err := cli.Get(ctx, client.ObjectKey{Name: PluginDeschedulerName, Namespace: PluginsNamespace}, &schedulerplugin); err != nil {
			return nil, err
		}
		return schedulerplugin.Spec.Values.Object, nil
	})
}

func (s *API) SetDeschedulerConfig(w http.ResponseWriter, r *http.Request) {
	s.OnRegion(w, r, func(ctx context.Context, region string) (any, error) {
		config := DeschedulerConfig{}
		if err := api.Body(r, &config); err != nil {
			return nil, err
		}
		cli, err := s.service.ClientOf(region)
		if err != nil {
			return nil, err
		}
		schedulerplugin := pluginsv1beta1.Plugin{}
		schedulerplugin.Name = PluginDeschedulerName
		schedulerplugin.Namespace = PluginsNamespace

		patch := MergePatchFromMap(map[string]any{"values": config})
		if err := cli.Patch(ctx, &schedulerplugin, patch); err != nil {
			return nil, err
		}
		return config, nil
	})
}

type NodeTopology struct {
	Trees []collections.Tree[NodeTopologyValue] `json:"trees"`
	Nodes []NodeTopologyNode                    `json:"nodes"`
}

type NodeTopologyNode struct {
	corev1.Node `json:",inline"`
	Used        bool `json:"used"` // whether the node is used in the topology
}

func (s *API) GetNodeTopology(w http.ResponseWriter, r *http.Request) {
	s.OnRegion(w, r, func(ctx context.Context, region string) (any, error) {
		cli, err := s.service.ClientOf(region)
		if err != nil {
			return nil, err
		}
		hypernodelist := hypernodev1alpha1.HyperNodeList{}
		if err := cli.List(ctx, &hypernodelist); err != nil {
			return nil, err
		}
		nodelist := corev1.NodeList{}
		if err := cli.List(ctx, &nodelist); err != nil {
			return nil, err
		}
		ret := BuildNodeTopology(hypernodelist.Items, nodelist.Items)
		return ret, nil
	})
}

func (s *API) SetNodeTopology(w http.ResponseWriter, r *http.Request) {
	s.OnRegion(w, r, func(ctx context.Context, region string) (any, error) {
		topo := NodeTopology{}
		if err := api.Body(r, &topo); err != nil {
			return nil, err
		}
		cli, err := s.service.ClientOf(region)
		if err != nil {
			return nil, err
		}
		return nil, ApplyNodeTopology(ctx, cli, topo.Trees)
	})
}

func ApplyNodeTopology(ctx context.Context, cli client.Client, topology []collections.Tree[NodeTopologyValue]) error {
	// Get existing nodes
	existingNodes := hypernodev1alpha1.HyperNodeList{}
	if err := cli.List(ctx, &existingNodes); err != nil {
		return err
	}
	diff := DiffHyperNodes(existingNodes.Items, NodeTopologyToHyperNodeList(topology))
	var errs []error
	for _, node := range diff.Created {
		if err := cli.Create(ctx, &node); err != nil {
			errs = append(errs, err)
			continue // continue to apply other changes even if one fails
		}
	}
	for _, update := range diff.Updated {
		patch := MergePatchFromMap(map[string]any{"spec": update.Spec})
		if err := cli.Patch(ctx, &update, patch); err != nil {
			errs = append(errs, err)
			continue // continue to apply other changes even if one fails
		}
	}
	for _, node := range diff.Deleted {
		if err := cli.Delete(ctx, &node); err != nil {
			errs = append(errs, err)
			continue // continue to apply other changes even if one fails
		}
	}
	return errors.NewAggregate(errs)
}

type NodeTopologyValue struct {
	Nodes []hypernodev1alpha1.MemberSelector `json:"nodes,omitempty"`
}

func BuildNodeTopology(hypernodes []hypernodev1alpha1.HyperNode, nodes []corev1.Node) NodeTopology {
	nodesmap := make(map[string]NodeTopologyNode, len(nodes))
	for _, node := range nodes {
		nodesmap[node.Name] = NodeTopologyNode{Node: node, Used: false}
	}
	// filter out not exists nodes
	for i, hypernode := range hypernodes {
		hypernodes[i].Spec.Members = slices.DeleteFunc(hypernode.Spec.Members, func(member hypernodev1alpha1.MemberSpec) bool {
			if member.Type != hypernodev1alpha1.MemberTypeNode {
				return false
			}
			if member.Selector.ExactMatch == nil || member.Selector.ExactMatch.Name == "" {
				return false
			}
			node, exists := nodesmap[member.Selector.ExactMatch.Name]
			if !exists {
				return true // remove this member if the node does not exist
			}
			// mark the node as used
			node.Used = true
			nodesmap[member.Selector.ExactMatch.Name] = node
			return false
		})
	}
	nodelist := slices.Collect(maps.Values(nodesmap))
	slices.SortFunc(nodelist, func(a, b NodeTopologyNode) int {
		return strings.Compare(a.Name, b.Name)
	})
	return NodeTopology{Trees: HyperNodeListToNodeTopology(hypernodes), Nodes: nodelist}
}

func HyperNodeListToNodeTopology(items []hypernodev1alpha1.HyperNode) []collections.Tree[NodeTopologyValue] {
	treesmap := make(map[string]collections.Tree[NodeTopologyValue], len(items))
	for {
		if len(items) == 0 {
			break
		}
		items = buildChildren(items[0], treesmap, items[1:])
	}
	if len(treesmap) == 0 {
		return []collections.Tree[NodeTopologyValue]{}
	}
	return slices.Collect(maps.Values(treesmap))
}

func buildChildren(root hypernodev1alpha1.HyperNode, treemap map[string]collections.Tree[NodeTopologyValue], items []hypernodev1alpha1.HyperNode) []hypernodev1alpha1.HyperNode {
	tree := collections.Tree[NodeTopologyValue]{
		Name:  root.GetName(),
		Value: NodeTopologyValue{},
	}
	for _, member := range root.Spec.Members {
		switch member.Type {
		case hypernodev1alpha1.MemberTypeNode:
			tree.Value.Nodes = append(tree.Value.Nodes, member.Selector)
		case hypernodev1alpha1.MemberTypeHyperNode:
			if member.Selector.ExactMatch != nil && member.Selector.ExactMatch.Name != "" {
				childrenname := member.Selector.ExactMatch.Name
				// find the child in items
				children, leftitems, ok := popItem(items, childrenname)
				if ok {
					items = buildChildren(children, treemap, leftitems)
				}
				if existschild, ok := treemap[childrenname]; ok {
					// if the child already exists, append it to the children
					tree.Children = append(tree.Children, existschild)
					delete(treemap, childrenname)
				}
			}
		}
	}
	treemap[root.GetName()] = tree
	return items
}

func popItem(items []hypernodev1alpha1.HyperNode, name string) (hypernodev1alpha1.HyperNode, []hypernodev1alpha1.HyperNode, bool) {
	for i, item := range items {
		if item.GetName() == name {
			return item, slices.Delete(items, i, i+1), true
		}
	}
	return hypernodev1alpha1.HyperNode{}, items, false
}

type NodeTopologyList []NodeTopologyValue

type NodeTree struct {
	Name     string     `json:"name"`
	Nodes    []string   `json:"nodes,omitempty"`
	Children []NodeTree `json:"children,omitempty"`
}

func NodeTopologyToHyperNodeList(trees []collections.Tree[NodeTopologyValue]) []hypernodev1alpha1.HyperNode {
	nodes := make([]hypernodev1alpha1.HyperNode, 0, len(trees))
	for _, tree := range trees {
		_, hnodes := walkTree(tree)
		nodes = append(nodes, hnodes...)
	}
	return nodes
}

func walkTree(tree collections.Tree[NodeTopologyValue]) (int, []hypernodev1alpha1.HyperNode) {
	hnode := hypernodev1alpha1.HyperNode{
		ObjectMeta: metav1.ObjectMeta{Name: tree.Name},
		Spec: hypernodev1alpha1.HyperNodeSpec{
			Tier: 1, // default tier, can be customized
		},
	}
	for _, n := range tree.Value.Nodes {
		hnode.Spec.Members = append(hnode.Spec.Members, hypernodev1alpha1.MemberSpec{Type: hypernodev1alpha1.MemberTypeNode, Selector: n})
	}
	ret := []hypernodev1alpha1.HyperNode{}
	for _, child := range tree.Children {
		hnode.Spec.Members = append(hnode.Spec.Members, hypernodev1alpha1.MemberSpec{
			Type:     hypernodev1alpha1.MemberTypeHyperNode,
			Selector: hypernodev1alpha1.MemberSelector{ExactMatch: &hypernodev1alpha1.ExactMatch{Name: child.Name}},
		})
		childTier, childNodes := walkTree(child)
		hnode.Spec.Tier = max(hnode.Spec.Tier, childTier+1)
		ret = append(ret, childNodes...)
	}
	return hnode.Spec.Tier, append(ret, hnode)
}

type GraphDiff struct {
	Created []hypernodev1alpha1.HyperNode `json:"created,omitempty"`
	Updated []hypernodev1alpha1.HyperNode `json:"updated,omitempty"`
	Deleted []hypernodev1alpha1.HyperNode `json:"deleted,omitempty"`
}

func DiffHyperNodes(old, new []hypernodev1alpha1.HyperNode) GraphDiff {
	diff := GraphDiff{
		Created: []hypernodev1alpha1.HyperNode{},
		Updated: []hypernodev1alpha1.HyperNode{},
		Deleted: []hypernodev1alpha1.HyperNode{},
	}
	oldMap := make(map[string]hypernodev1alpha1.HyperNode)
	for _, node := range old {
		oldMap[node.GetName()] = node
	}
	newMap := make(map[string]hypernodev1alpha1.HyperNode)
	for _, node := range new {
		newMap[node.GetName()] = node
	}
	for _, node := range new {
		if oldNode, exists := oldMap[node.GetName()]; exists {
			if !reflect.DeepEqual(oldNode.Spec, node.Spec) {
				diff.Updated = append(diff.Updated, node)
			}
			delete(oldMap, node.GetName())
		} else {
			diff.Created = append(diff.Created, node)
		}
	}
	for _, node := range oldMap {
		diff.Deleted = append(diff.Deleted, node)
	}
	return diff
}

func (s *API) SystemGroup() api.Group {
	return api.
		NewGroup("/regions/{region}").
		SubGroup(
			api.NewGroup("/schedulers/default").
				Tag("Schedulers").
				Route(
					api.GET("/parameters").
						To(s.GetSchedulerParameters).
						Response(SchedulerParameters{}).
						Operation("get scheduler parameters"),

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
				),
			api.NewGroup("/schedulers/descheduler").
				Tag("Schedulers").
				Route(
					api.GET("/config").
						To(s.GetDeschedulerConfig).
						Response(DeschedulerConfig{}).
						Operation("get descheduler config"),

					api.PUT("/config").
						Operation("set descheduler config").
						To(s.SetDeschedulerConfig).
						Param(
							api.BodyParam("config", DeschedulerConfig{}),
						),
				),
			api.NewGroup("/node-topology").
				Tag("NodeTopology").
				Route(
					api.GET("").
						To(s.GetNodeTopology).
						Response(NodeTopology{}).
						Operation("get node topology"),

					api.PUT("").
						Operation("set node topology").
						To(s.SetNodeTopology).
						Param(
							api.BodyParam("topology", NodeTopology{}),
						),
				),
		)
}
