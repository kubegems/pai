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

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"syscall"
	"time"

	"github.com/go-logr/logr"
	"github.com/spf13/cobra"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"kubegems.io/pai/pkg/api"
	"kubegems.io/pai/pkg/bootstrap"
	"kubegems.io/pai/pkg/storage"
	"sigs.k8s.io/yaml"
	"xiaoshiai.cn/common/collections"
	"xiaoshiai.cn/common/config"
)

func main() {
	if err := NewDumpCmd().Execute(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

func NewDumpCmd() *cobra.Command {
	options := NewDefaultOptions()
	cmd := &cobra.Command{
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := config.Parse(cmd.Flags()); err != nil {
				return err
			}
			ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer cancel()
			return Dump(ctx, options)
		},
	}
	config.RegisterFlags(cmd.Flags(), "", options)
	return cmd
}

type Options struct {
	Database *storage.Options `json:"database,omitempty" description:"database options"`
	Output   string           `json:"output,omitempty" description:"output directory"`
}

func NewDefaultOptions() *Options {
	db := storage.NewDefaultOptions()
	db.Addr = "kubegems-pai-mysql.kubegems-pai:3306"
	db.Driver = "mysql"
	db.Username = "root"
	db.Password = "password"
	return &Options{
		Database: db,
		Output:   "pkg/bootstrap",
	}
}

func Dump(ctx context.Context, options *Options) error {
	log := logr.FromContextOrDiscard(ctx)
	fmt.Printf("dumping templates from %s username %s password %s",
		options.Database.Addr, options.Database.Username, options.Database.Password)

	store, err := storage.NewGormStorage(ctx, options.Database)
	if err != nil {
		return fmt.Errorf("failed to create storage: %w", err)
	}

	jobtemplates := []api.JobTemplate{}
	if err := store.List(ctx, &jobtemplates); err != nil {
		return err
	}
	for i := range jobtemplates {
		job := &jobtemplates[i]
		job.CreatedAt = time.Time{}
		job.Creator = ""
		job.UpdatedAt = time.Time{}
		job.DeletedAt = nil
		delete(job.Annotations, "apply-configuration")
		if len(job.Annotations) == 0 {
			job.Annotations = nil
		}
		if len(job.Labels) == 0 {
			job.Labels = nil
		}
	}

	dump := bootstrap.DumpResult[api.JobTemplate]{TableName: "jobtemplates", Items: jobtemplates}
	if err := writedump(options.Output, dump); err != nil {
		return err
	}

	storagesettemplates := []api.StorageSetTemplate{}
	if err := store.List(ctx, &storagesettemplates); err != nil {
		return err
	}
	for i := range storagesettemplates {
		storageset := &storagesettemplates[i]
		storageset.CreatedAt = time.Time{}
		storageset.Creator = ""
		storageset.UpdatedAt = time.Time{}
		storageset.DeletedAt = nil
		delete(storageset.Annotations, "apply-configuration")
		configapply, _ := storageset.Config["apply"].(map[string]any)
		if configapply != nil {
			template := api.StorageSetTemplate{}
			jsondata, _ := json.Marshal(configapply)
			if err := json.Unmarshal(jsondata, &template); err != nil {
				log.Error(err, "failed to unmarshal apply configuration")
			}
			storageset.Downloaders = template.Downloaders
		}
		delete(storageset.Config, "apply")

		// remove poosible token in downloaders
		for i := range storageset.Downloaders {
			delete(storageset.Downloaders[i].Config, "token")
			storageset.Downloaders[i].CompletionTimestamp = nil
			storageset.Downloaders[i].CreateTimestamp = metav1.Time{}
			storageset.Downloaders[i].Creator = ""
			storageset.Downloaders[i].StartTimestamp = nil
		}
	}

	ssdump := bootstrap.DumpResult[api.StorageSetTemplate]{TableName: "storagesettemplates", Items: storagesettemplates}
	if err := writedump(options.Output, ssdump); err != nil {
		return err
	}
	return nil
}

func writedump[T any](output string, data bootstrap.DumpResult[T]) error {
	filename := filepath.Join(output, data.TableName+".yaml")
	fmt.Println("write file", filename)
	f, err := os.Create(filename)
	if err != nil {
		return err
	}
	defer f.Close()

	yamldata, err := yaml.Marshal(data)
	if err != nil {
		return err
	}

	mapdata := collections.Any{}
	if err := yaml.Unmarshal(yamldata, &mapdata); err != nil {
		return err
	}
	RemoveEmptyOrNull2(&mapdata)
	yamldata, err = yaml.Marshal(mapdata)
	if err != nil {
		return err
	}
	if _, err := f.Write(yamldata); err != nil {
		return err
	}
	return nil
}

func RemoveEmptyOrNull2(val *collections.Any) {
	if val.Value != nil {
		switch v := val.Value.(type) {
		case string:
			if v == "" || v == "0001-01-01T00:00:00Z" || v == "null" {
				val.Value = nil
			} else {
				// multi line must not endwith ' \n', if then it will not show as a block
				v = spacereturnRegexp.ReplaceAllString(v, "\n")
				// remove suffix space
				v = suffixspaceRegexp.ReplaceAllString(v, "")
				val.Value = v
			}
		}
		return
	}
	for i := range val.List {
		RemoveEmptyOrNull2(&val.List[i])
	}
	for i := range val.Dict {
		RemoveEmptyOrNull2(&val.Dict[i].Value)
	}
	val.Dict = slices.DeleteFunc(val.Dict, func(item collections.OrderedMapEntry[string, collections.Any]) bool {
		if key := item.Key; key == "annotations" || key == "labels" {
			// remove empty annotations and labels
			if len(item.Value.Dict) == 0 {
				item.Value.Dict = nil
			}
		}
		return item.Value.List == nil && item.Value.Dict == nil && item.Value.Value == nil
	})
}

// nolint: cyclop
func RemoveEmptyOrNull(m map[string]any) {
	for k, v := range m {
		switch v := v.(type) {
		case map[string]any:
			RemoveEmptyOrNull(v)
			// if len(v) == 0 {
			// 	delete(m, k)
			// }
		case []any:
			for i := range v {
				switch v := v[i].(type) {
				case map[string]any:
					RemoveEmptyOrNull(v)
				}
			}
			if len(v) == 0 {
				delete(m, k)
			}
		case nil:
			delete(m, k)
		case string:
			if v == "" || v == "0001-01-01T00:00:00Z" || v == "null" {
				delete(m, k)
				continue
			}
			// multi line must not endwith ' \n', if then it will not show as a block
			v = spacereturnRegexp.ReplaceAllString(v, "\n")
			// remove suffix space
			v = suffixspaceRegexp.ReplaceAllString(v, "")
			m[k] = v
		}
	}
}

var (
	spacereturnRegexp = regexp.MustCompile(`\s+\n`)
	suffixspaceRegexp = regexp.MustCompile(`\s+$`)
)
