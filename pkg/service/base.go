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
	"fmt"
	"reflect"
	"time"

	"golang.org/x/exp/slices"
	"kubegems.io/pai/pkg/apis/pai"
	"kubegems.io/pai/pkg/controller"
	"kubegems.io/pai/pkg/storage"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"xiaoshiai.cn/common/rest/api"
)

type Base struct {
	Name        string            `json:"name"`
	DisplayName string            `json:"displayName,omitempty"`
	Creator     string            `json:"creator"`
	Description string            `json:"description"`
	CreatedAt   time.Time         `json:"createdAt"`
	UpdatedAt   time.Time         `json:"updatedAt"`
	DeletedAt   *time.Time        `json:"deletedAt"`
	Labels      map[string]string `json:"labels,omitempty"`
	Annotations map[string]string `json:"annotations,omitempty"`
}

var _ storage.Object = &Base{}

func (b Base) GetDeletedAt() *time.Time {
	return b.DeletedAt
}

// SetDeletedAt implements StorageObject.
func (b *Base) SetDeletedAt(time *time.Time) {
	b.DeletedAt = time
}

func (b Base) GetName() string {
	return b.Name
}

func (b *Base) SetName(n string) {
	b.Name = n
}

func (b Base) GetCreatedAt() time.Time {
	return b.CreatedAt
}

func (b *Base) SetCreatedAt(t time.Time) {
	b.CreatedAt = t
}

func (b *Base) GetCreator() string {
	return b.Creator
}

func (b *Base) SetCreator(username string) {
	b.Creator = username
}

func (b *Base) SetUpdatedAt(time time.Time) {
	b.UpdatedAt = time
}

func (b Base) GetUpdatedAt() time.Time {
	return b.UpdatedAt
}

var _ storage.Object = &Base{}

// nolint interfacebloat

func (b *Base) From(metadata client.Object) {
	b.Name = DecodeNameFromK8s(metadata)
	b.CreatedAt = metadata.GetCreationTimestamp().Time
	b.UpdatedAt = metadata.GetCreationTimestamp().Time
	if deletion := metadata.GetDeletionTimestamp(); deletion != nil {
		b.DeletedAt = &deletion.Time
	}
	b.Labels = metadata.GetLabels()
	b.Annotations = metadata.GetAnnotations()
	if annotations := metadata.GetAnnotations(); annotations != nil {
		b.Description = annotations[pai.AnnotationDescription]
		b.Creator = annotations[pai.AnnotationCreator]
		if updatetime := annotations[pai.AnnotationUpdateTime]; updatetime != "" {
			uptim, err := time.Parse(time.RFC3339, updatetime)
			if err == nil {
				b.UpdatedAt = uptim
			}
		}
		if displayName := annotations[pai.AnnotationDisplayName]; displayName != "" {
			b.DisplayName = displayName
		} else {
			b.DisplayName = b.Name
		}
	}
}

type NameTimed interface {
	GetName() string
	GetCreatedAt() time.Time
}

func SortBase[T NameTimed](list []T) {
	slices.SortFunc(list, api.SortByFunc("time-",
		func(t T) string { return t.GetName() },
		func(t T) time.Time { return t.GetCreatedAt() }))
}

var EncodeToK8sName = controller.EncodeToK8sName

func DecodeNameFromK8s(obj client.Object) string {
	if annotations := obj.GetAnnotations(); annotations != nil {
		if originalname := annotations[pai.AnnotationOriginalName]; originalname != "" {
			return originalname
		}
	}
	return obj.GetName()
}

func (b Base) ObjectName() string {
	return EncodeToK8sName(b.Name)
}

func (b *Base) To(obj client.Object) {
	pai.MergeLabelsAnnotations(obj, b.Labels, b.Annotations)
	annotations := obj.GetAnnotations()
	if annotations == nil {
		annotations = map[string]string{}
	}
	encodename := b.ObjectName()
	if encodename != b.Name {
		annotations[pai.AnnotationOriginalName] = b.Name
	}
	obj.SetName(encodename)
	annotations[pai.AnnotationDescription] = b.Description
	if b.Creator != "" {
		annotations[pai.AnnotationCreator] = b.Creator
	}
	annotations[pai.AnnotationUpdateTime] = time.Now().Format(time.RFC3339)

	// displayName to annotations
	if b.DisplayName != "" {
		annotations[pai.AnnotationDisplayName] = b.DisplayName
	} else {
		delete(annotations, pai.AnnotationDisplayName)
	}
	obj.SetAnnotations(annotations)
}

type Options struct {
	Namespace       string
	StoragNamespace string // storage namespace
	RegionsAddr     string // region clients address
}

type CoreService struct {
	s                  storage.Storage
	c                  RegionClients
	options            *Options
	someCache          *SomeCaches
	hamiConfigAccessor *HAMIConfigAccessor
}

func NewService(s storage.Storage, options *Options) *CoreService {
	regionscli := NewKubegemsClients(options.RegionsAddr, s)
	s = NewSetCreatorStorage(s)

	return &CoreService{
		s:                  s,
		c:                  regionscli,
		options:            options,
		someCache:          &SomeCaches{},
		hamiConfigAccessor: NewHamiConfigAccessor(),
	}
}

func (m *CoreService) Storage() storage.Storage {
	return m.s
}

func (m *CoreService) ClientOf(region string) (client.Client, error) {
	return m.c.ClientOf(region)
}

func UsernameFromContext(ctx context.Context) string {
	return api.AuthenticateFromContext(ctx).User.Name
}

var (
	CondEqual = storage.CondEqual
	CondIn    = storage.CondIn
)

func applyStorage(ctx context.Context, s storage.Storage, data storage.Object) error {
	exists := reflect.New(reflect.Indirect(reflect.ValueOf(data)).Type()).Interface()
	ext, ok := exists.(storage.Object)
	if !ok {
		return fmt.Errorf("invalid object type %T", data)
	}
	if err := s.Get(ctx, data.GetName(), ext); err != nil {
		if !storage.IsNotFound(err) {
			return err
		}
		return s.Create(ctx, data)
	}
	return s.Update(ctx, data)
}

type SetCreatorStorage struct {
	storage.Storage
}

func NewSetCreatorStorage(s storage.Storage) storage.Storage {
	return &SetCreatorStorage{s}
}

func (s *SetCreatorStorage) Create(ctx context.Context, data storage.Object) error {
	if data.GetCreator() == "" {
		data.SetCreator(UsernameFromContext(ctx))
	}
	return s.Storage.Create(ctx, data)
}

func (s *SetCreatorStorage) On(conds ...storage.Condition) storage.Storage {
	return &SetCreatorStorage{s.Storage.On(conds...)}
}
