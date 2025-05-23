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

package bootstrap

import (
	"context"
	"embed"
	"io/fs"

	"github.com/go-logr/logr"
	"k8s.io/apimachinery/pkg/util/errors"
	"kubegems.io/pai/pkg/service"
	"kubegems.io/pai/pkg/storage"
	"sigs.k8s.io/yaml"
)

//go:embed *.yaml
var datafs embed.FS

func GetVolcanoParametersFile() ([]byte, error) {
	// Read the file from the embedded filesystem
	data, err := datafs.ReadFile("volcano-parameters.yaml")
	if err != nil {
		return nil, err
	}
	return data, nil
}

func InitData(ctx context.Context, db storage.Storage) error {
	log := logr.FromContextOrDiscard(ctx)
	log.Info("initailizing data")

	var errs []error
	fs.WalkDir(datafs, ".", func(ppath string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		fdata, err := datafs.ReadFile(d.Name())
		if err != nil {
			return err
		}
		log.Info("init data from file", "file", d.Name())
		if err := initFromFile(ctx, db, d.Name(), fdata); err != nil {
			log.Error(err, "init data from file failed", "file", d.Name())
			errs = append(errs, err)
		}
		return nil
	})
	return errors.NewAggregate(errs)
}

type DumpResult[T any] struct {
	TableName string `json:"tableName,omitempty"`
	Items     []T    `json:"items,omitempty"`
}

const cachesize = 4096

// nolint: gocognit,cyclop
func initFromFile(ctx context.Context, db storage.Storage, filename string, data []byte) error {
	log := logr.FromContextOrDiscard(ctx)

	switch filename {
	case "jobtemplates.yaml":
		dump := DumpResult[service.JobTemplate]{}
		if err := yaml.Unmarshal(data, &dump); err != nil {
			return err
		}
		list := []service.JobTemplate{}
		if err := db.List(ctx, &list); err != nil {
			return err
		}
		listmap := make(map[string]service.JobTemplate, len(list))
		for _, item := range list {
			listmap[item.Name] = item
		}
		for _, item := range dump.Items {
			if _, ok := listmap[item.Name]; ok {
				continue
			}
			log.Info("create job template", "name", item.Name)
			if err := db.Create(ctx, &item); err != nil {
				return err
			}
		}
	case "storagesettemplates.yaml":
		dump := DumpResult[service.StorageSetTemplate]{}
		if err := yaml.Unmarshal(data, &dump); err != nil {
			return err
		}
		list := []service.StorageSetTemplate{}
		if err := db.List(ctx, &list); err != nil {
			return err
		}
		listmap := make(map[string]service.StorageSetTemplate, len(list))
		for _, item := range list {
			listmap[item.Name] = item
		}
		for _, item := range dump.Items {
			if _, ok := listmap[item.Name]; ok {
				continue
			}
			log.Info("create storage set template", "name", item.Name)
			if err := db.Create(ctx, &item); err != nil {
				return err
			}
		}
	}
	return nil
}
