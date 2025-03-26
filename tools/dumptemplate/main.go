package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"syscall"
	"time"

	"github.com/go-logr/logr"
	"github.com/spf13/cobra"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"kubegems.io/library/config"
	"kubegems.io/pai/pkg/api"
	"kubegems.io/pai/pkg/bootstrap"
	"kubegems.io/pai/pkg/storage"
	"sigs.k8s.io/yaml"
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
	config.AutoRegisterFlags(cmd.Flags(), "", options)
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

	mapdata := map[string]any{}
	if err := yaml.Unmarshal(yamldata, &mapdata); err != nil {
		return err
	}

	removeEmptyOrNull(mapdata)
	yamldata, err = yaml.Marshal(mapdata)
	if err != nil {
		return err
	}
	if _, err := f.Write(yamldata); err != nil {
		return err
	}
	return nil
}

// nolint: cyclop
func removeEmptyOrNull(m map[string]any) {
	for k, v := range m {
		switch v := v.(type) {
		case map[string]any:
			removeEmptyOrNull(v)
			if len(v) == 0 {
				delete(m, k)
			}
		case []any:
			for i := range v {
				switch v := v[i].(type) {
				case map[string]any:
					removeEmptyOrNull(v)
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
