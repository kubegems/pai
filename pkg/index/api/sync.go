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

package api

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/exp/slices"
	"kubegems.io/library/log"
	"kubegems.io/library/rest/request"
	"kubegems.io/library/rest/response"
	"kubegems.io/modelx/cmd/modelx/model"
	"kubegems.io/modelx/pkg/client"
	"kubegems.io/modelx/pkg/types"
	"kubegems.io/pai/pkg/index/repository"
	"sigs.k8s.io/yaml"
)

const (
	SyncStatusRunning SyncStatusPhase = "PROGRESS"
	SyncStatusStopped SyncStatusPhase = "STOP"
	SyncStatusSuccess SyncStatusPhase = "SUCCESS"
	SyncStatusFailed  SyncStatusPhase = "FAILURE"
)

type SyncStatusPhase string

type SyncStatus struct {
	Status     SyncStatusPhase `json:"status"`
	Progress   string          `json:"progress"` // eg. 5/34
	StartedAt  *time.Time      `json:"startedAt"`
	FinishedAt *time.Time      `json:"finishedAt"`
	Message    string          `json:"message"`
}

func (m *ModelsAPI) SyncModel(resp http.ResponseWriter, req *http.Request) {
	sourcename, kind, repo, err := DecodeSourceModelName(req)
	if err != nil {
		response.Error(resp, err)
		return
	}
	if err != nil {
		response.Error(resp, err)
		return
	}
	ctx := req.Context()
	source, err := m.SourcesRepository.Get(ctx, sourcename,
		repository.GetSourceOptions{
			WithAuth: true,
		})
	if err != nil {
		response.Error(resp, err)
		return
	}
	if msg, err := m.SyncService.SyncOne(ctx, source.Source, kind, repo); err != nil {
		response.Error(resp, err)
	} else {
		response.OK(resp, msg)
	}
}

func (m *ModelsAPI) SyncStatus(resp http.ResponseWriter, req *http.Request) {
	sourcename, kind := request.Path(req, "source", ""), request.Query(req, "kind", "models")

	ctx := req.Context()
	source, err := m.SourcesRepository.Get(ctx, sourcename, repository.GetSourceOptions{})
	if err != nil {
		response.Error(resp, err)
		return
	}
	syncstatus, err := m.SyncService.SyncStatus(req.Context(), source.Source, kind)
	if err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, syncstatus)
}

func (m *ModelsAPI) StartSync(resp http.ResponseWriter, req *http.Request) {
	sourcename, kind := request.Path(req, "source", ""), request.Query(req, "kind", "models")

	ctx := req.Context()
	source, err := m.SourcesRepository.Get(ctx, sourcename, repository.GetSourceOptions{
		WithAuth: true,
	})
	if err != nil {
		response.Error(resp, err)
		return
	}
	if err := m.SyncService.Sync(ctx, source.Source, kind); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, nil)
}

func (m *ModelsAPI) StopSync(resp http.ResponseWriter, req *http.Request) {
	sourcename, kind := request.Path(req, "source", ""), request.Query(req, "kind", "models")

	ctx := req.Context()
	source, err := m.SourcesRepository.Get(ctx, sourcename, repository.GetSourceOptions{})
	if err != nil {
		response.Error(resp, err)
		return
	}
	if err := m.SyncService.Stop(ctx, source.Source, kind); err != nil {
		response.Error(resp, err)
		return
	}
	response.OK(resp, nil)
}

func NewSyncService(sources *repository.SourcesRepository, models *repository.ModelsRepository) *SyncService {
	return &SyncService{
		sources: sources,
		modelx: &ModelxSync{
			jobs:   map[string]*syncjob{},
			models: models,
		},
	}
}

type SyncService struct {
	sources *repository.SourcesRepository
	modelx  *ModelxSync
}

type SyncServiceSyncStatus struct {
	Started  int64 // unix timestamp
	End      int64 // unix timestamp
	State    string
	Progress string
}

func (s *SyncService) SyncStatus(ctx context.Context, source repository.Source, kind string) (*SyncStatus, error) {
	switch source.Kind {
	case repository.SourceKindModelx:
		return s.modelx.SyncStatus(ctx, source, kind)
	default:
		return nil, fmt.Errorf("unsupported source kind: %s", source.Kind)
	}
}

func (s *SyncService) Sync(ctx context.Context, source repository.Source, kind string) error {
	switch source.Kind {
	case repository.SourceKindModelx:
		return s.modelx.Sync(ctx, source, kind)
	default:
		return fmt.Errorf("unsupported source kind: %s", source.Kind)
	}
}

func (s *SyncService) SyncOne(ctx context.Context, source repository.Source, kind, name string) (any, error) {
	switch source.Kind {
	case repository.SourceKindModelx:
		return s.modelx.SyncOne(ctx, source, kind, name)
	default:
		return nil, fmt.Errorf("unsupported source kind: %s", source.Kind)
	}
}

func (s *SyncService) Stop(ctx context.Context, source repository.Source, kind string) error {
	switch source.Kind {
	case repository.SourceKindModelx:
		return s.modelx.Stop(ctx, source, kind)
	default:
		return fmt.Errorf("unsupported source kind: %s", source.Kind)
	}
}

type ModelxSync struct {
	jobs   map[string]*syncjob // sourcename + kind + reponame -> job
	mu     sync.Mutex
	models *repository.ModelsRepository
}

func (m *ModelxSync) Sync(ctx context.Context, source repository.Source, kind string) error {
	go m.getjob(kind, source.Name).syncAll(source, kind)
	return nil
}

func (m *ModelxSync) SyncOne(ctx context.Context, source repository.Source, kind string, repo string) (any, error) {
	return "ok", syncone(ctx, source, kind, repo, m.models)
}

func (m *ModelxSync) SyncStatus(ctx context.Context, source repository.Source, kind string) (*SyncStatus, error) {
	return m.getjob(kind, source.Name).status(), nil
}

func (m *ModelxSync) Stop(ctx context.Context, source repository.Source, kind string) error {
	return m.getjob(kind, source.Name).stop()
}

func (m *ModelxSync) getjob(kind, repo string) *syncjob {
	m.mu.Lock()
	defer m.mu.Unlock()
	job, ok := m.jobs[repo]
	if ok {
		return job
	}
	job = &syncjob{
		stopch: make(chan struct{}),
		target: m.models,
	}
	m.jobs[repo] = job
	return job
}

type syncjob struct {
	stopch    chan struct{} // stop signal
	target    *repository.ModelsRepository
	startAt   time.Time
	finishAt  time.Time
	total     int
	processed int
	done      bool
	errors    map[string]error
}

func (j *syncjob) status() *SyncStatus {
	return &SyncStatus{
		Status: func() SyncStatusPhase {
			if j.startAt.IsZero() {
				return SyncStatusSuccess // not started
			}
			if j.done && j.processed != j.total {
				return SyncStatusStopped
			}
			if len(j.errors) > 0 {
				return SyncStatusFailed
			}
			if !j.done {
				return SyncStatusRunning
			}
			return SyncStatusSuccess
		}(),
		Progress:   fmt.Sprintf("%d/%d", j.processed, j.total),
		StartedAt:  &j.startAt,
		FinishedAt: &j.finishAt,
		Message: func() string {
			ret := ""
			for k, v := range j.errors {
				ret += fmt.Sprintf("%s: %v\n", k, v)
			}
			return ret
		}(),
	}
}

func (j *syncjob) stop() error {
	select {
	case <-j.stopch:
		return nil
	default:
		return nil
	}
}

func (j *syncjob) syncAll(source repository.Source, kind string) {
	log := log.Logger
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-j.stopch
		cancel()
	}()

	j.done = false
	j.startAt = time.Now()
	j.errors = map[string]error{}
	defer func() {
		j.finishAt = time.Now()
		j.done = true
	}()

	cli := client.NewRegistryClient(source.Address, source.Auth.Token)
	globalindex, err := cli.GetGlobalIndex(ctx, "")
	if err != nil {
		j.errors[""] = err
		return
	}
	j.total = len(globalindex.Manifests)
	j.processed = 0
	for _, repo := range globalindex.Manifests {
		log.Info("syncing model", "source", source.Name, "repo", repo.Name)
		if err := syncone(ctx, source, kind, repo.Name, j.target); err != nil {
			log.Error(err, "sync model failed", "source", source.Name, "repo", repo.Name)
			j.errors[repo.Name] = err
		}
		j.processed++
	}
}

func syncone(
	ctx context.Context, source repository.Source, kind, repo string, dest *repository.ModelsRepository,
) error {
	cli := client.NewClient(source.Address, source.Auth.Token)
	index, err := cli.GetIndex(ctx, repo, "")
	if err != nil {
		return err
	}
	lastmod := time.Time{}
	// sort by version creation time
	slices.SortFunc(index.Manifests, func(i, j types.Descriptor) bool { return i.Modified.After(j.Modified) })
	var mainConfig *model.ModelConfig
	modelversions := []repository.ModelVersion{}
	for _, version := range index.Manifests {
		manifest, err := cli.GetManifest(ctx, repo, version.Name)
		if err != nil {
			return err
		}
		if manifest.Config.Modified.After(lastmod) {
			lastmod = manifest.Config.Modified
		}
		if mainConfig == nil {
			content := bytes.NewBuffer(nil)
			if err := cli.PullBlob(ctx, repo, manifest.Config, content); err != nil {
				continue
			}
			thisconfig := &model.ModelConfig{}
			if err := yaml.Unmarshal(content.Bytes(), thisconfig); err != nil {
				continue
			}
			mainConfig = thisconfig
		}
		var files []repository.ModelFile
		readmecontent := bytes.NewBuffer(nil)
		for _, blob := range manifest.Blobs {
			if strings.ToLower(blob.Name) == "readme.md" {
				_ = cli.PullBlob(ctx, repo, blob, readmecontent)
			}
			files = append(files, repository.ModelFile{Filename: blob.Name, Size: blob.Size, ModTime: blob.Modified})
		}
		modelversions = append(modelversions, repository.ModelVersion{
			Name:         version.Name,
			Files:        files,
			Intro:        readmecontent.String(),
			CreationTime: manifest.Config.Modified,
			UpdationTime: manifest.Config.Modified,
		})
	}
	model := &repository.Model{
		Source:       source.Name,
		Name:         repo,
		Versions:     modelversions,
		LastModified: &lastmod,
	}
	if mainConfig != nil {
		model.Framework = mainConfig.FrameWork
		model.Task = mainConfig.Task
		model.Tags = mainConfig.Tags
		model.Author = strings.Join(mainConfig.Mantainers, ",")
	}
	return dest.CreateOrUpdateFromSync(ctx, kind, model)
}
