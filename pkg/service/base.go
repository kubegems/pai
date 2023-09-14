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
	"reflect"
	"strings"
	"time"
	"unicode"

	"golang.org/x/exp/slices"
	"kubegems.io/library/rest/response"
	"kubegems.io/pai/pkg/apis/pai"
	"kubegems.io/pai/pkg/controller"
	"kubegems.io/pai/pkg/storage"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var _ NameTimed = Base{}

type Base struct {
	Name        string            `json:"name"`
	Creator     string            `json:"creator"`
	Description string            `json:"description"`
	CreatedAt   time.Time         `json:"createdAt"`
	UpdatedAt   time.Time         `json:"updatedAt"`
	DeletedAt   *time.Time        `json:"deletedAt"`
	Labels      map[string]string `json:"labels,omitempty"`
	Annotations map[string]string `json:"annotations,omitempty"`
}

func (b Base) GetName() string {
	return b.Name
}

func (b Base) GetTime() time.Time {
	return b.CreatedAt
}

func (b *Base) SetCreator(username string) {
	b.Creator = username
}

func (b *Base) GetCreator() string {
	return b.Creator
}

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
	}
}

type NameTimed interface {
	GetName() string
	GetTime() time.Time
}

func SortBase[T NameTimed](list []T) {
	slices.SortFunc(list, response.SortByFunc("time-",
		func(t T) string { return t.GetName() },
		func(t T) time.Time { return t.GetTime() }))
}

// EncodeToK8sName encode a raw name to a k8s name, it escapes all illegal characters and limit the length to 63
// k8s name rule: https://kubernetes.io/docs/concepts/overview/working-with-objects/names/#names
func EncodeToK8sName(in string) string {
	return controller.LimitNameLen(ToRFC1123(in))
}

func EncodeNameToObj(b client.Object, name string) {
	if name == "" {
		name = b.GetName()
	}
	annotations := b.GetAnnotations()
	if annotations == nil {
		annotations = map[string]string{}
	}
	encodename := EncodeToK8sName(name)
	if encodename != name {
		annotations[pai.AnnotationOriginalName] = encodename
	}
	b.SetName(encodename)
}

func DecodeNameFromK8s(obj client.Object) string {
	if annotations := obj.GetAnnotations(); annotations != nil {
		if originalname := annotations[pai.AnnotationOriginalName]; originalname != "" {
			return originalname
		}
	}
	return obj.GetName()
}

// Most resource types require a name that can be used as a DNS subdomain name as defined in RFC 1123.
// This means the name must:
// - contain no more than 253 characters
// - contain only lowercase alphanumeric characters, '-' or '.'
// - start with an alphanumeric character
// - end with an alphanumeric character
func ToRFC1123(s string) string {
	// replace all non-alphanumeric characters with '-'
	s = strings.Map(func(r rune) rune {
		if unicode.IsLower(r) || unicode.IsDigit(r) || r == '-' || r == '.' {
			return r
		}
		if unicode.IsUpper(r) {
			return unicode.ToLower(r)
		}
		return '-'
	}, s)
	// remove leading and trailing non-alphanumeric characters
	s = strings.TrimFunc(s, func(r rune) bool {
		return !unicode.IsLower(r) && !unicode.IsDigit(r)
	})
	return s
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
	obj.SetAnnotations(annotations)
}

type Options struct {
	Namespace       string
	StoragNamespace string // storage namespace
	RegionsAddr     string // region clients address
}

type CoreService struct {
	s         storage.Storage
	c         RegionClients
	options   *Options
	someCache *SomeCaches
}

func NewService(s storage.Storage, options *Options) *CoreService {
	regionscli := NewKubegemsClients(options.RegionsAddr, s)
	return &CoreService{
		s:         s,
		c:         regionscli,
		options:   options,
		someCache: &SomeCaches{},
	}
}

var usernamectxkey struct{}

func UsernameFromContext(ctx context.Context) string {
	username, _ := ctx.Value(usernamectxkey).(string)
	return username
}

func NewUsernameContext(ctx context.Context, username string) context.Context {
	return context.WithValue(ctx, usernamectxkey, username)
}

func CondEqual(key string, value any) storage.Condition {
	return storage.Condition{Key: key, Op: storage.ConditionOperatorEqual, Value: value}
}

func CondIn(key string, list ...any) storage.Condition {
	return storage.Condition{Key: key, Op: storage.ConditionOperatorIn, Value: list}
}

func createStorage(ctx context.Context, s storage.Storage, name string, data any) error {
	if val, ok := data.(interface{ SetCreator(string) }); ok {
		val.SetCreator(UsernameFromContext(ctx))
	}
	return s.Create(ctx, name, data)
}

func applyStorage(ctx context.Context, s storage.Storage, name string, data any) error {
	if val, ok := data.(interface{ SetCreator(string) }); ok {
		val.SetCreator(UsernameFromContext(ctx))
	}
	exists := reflect.New(reflect.Indirect(reflect.ValueOf(data)).Type()).Interface()
	if err := s.Get(ctx, name, exists); err != nil {
		if !storage.IsNotFound(err) {
			return err
		}
		return s.Create(ctx, name, data)
	}
	return s.Update(ctx, name, data)
}
