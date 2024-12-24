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

package storage

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"

	"k8s.io/apimachinery/pkg/labels"
	"kubegems.io/library/rest/request"
)

// nolint interfacebloat
type Object interface {
	GetName() string
	SetName(name string)

	GetUpdatedAt() time.Time
	SetUpdatedAt(t time.Time)

	GetDeletedAt() *time.Time
	SetDeletedAt(time *time.Time)

	GetCreatedAt() time.Time
	SetCreatedAt(t time.Time)

	GetCreator() string
	SetCreator(name string)
}

type Storage interface {
	Create(ctx context.Context, in Object) error
	Get(ctx context.Context, name string, out Object) error
	Update(ctx context.Context, in Object) error
	List(ctx context.Context, list any, options ...ListOption) error
	Delete(ctx context.Context, out Object) error
	On(conds ...Condition) Storage
}

type ConditionOperator string

const (
	ConditionOperatorEqual    ConditionOperator = "eq"
	ConditionOperatorNotEqual ConditionOperator = "ne"
	ConditionOperatorIn       ConditionOperator = "in"
	ConditionOperatorNotIn    ConditionOperator = "nin"
	ConditionOperatorExists   ConditionOperator = "exists"
)

type Condition struct {
	Key   string
	Op    ConditionOperator
	Value any
}

func CondEqual(key string, value any) Condition {
	return Condition{Key: key, Op: ConditionOperatorEqual, Value: value}
}

func CondIn(key string, list ...any) Condition {
	return Condition{Key: key, Op: ConditionOperatorIn, Value: list}
}

type ListOptions struct {
	Page          int
	Size          int
	Order         string
	Total         *int64
	Search        string
	LabelSelector labels.Selector
	Fields        []string // fields to select
}

type ListOption func(*ListOptions)

// WithTotal query total items
func WithTotal(total *int64) ListOption {
	return func(o *ListOptions) {
		o.Total = total
	}
}

func WithPageSize(page, size int) ListOption {
	return func(o *ListOptions) {
		o.Page = page
		o.Size = size
	}
}

func WithOrder(order string) ListOption {
	return func(o *ListOptions) {
		o.Order = order
	}
}

func WithSearch(search string) ListOption {
	return func(o *ListOptions) {
		o.Search = search
	}
}

func RawListOptions(opt request.ListOptions) ListOption {
	return func(o *ListOptions) {
		o.Page = opt.Page
		o.Size = opt.Size
		o.Order = opt.Sort
		o.Search = opt.Search
	}
}

func WithLabelSelector(selector labels.Selector) ListOption {
	return func(o *ListOptions) {
		o.LabelSelector = selector
	}
}

func WithFields(fields ...string) ListOption {
	return func(o *ListOptions) {
		o.Fields = append(o.Fields, fields...)
	}
}

func WithListOptions(opt request.ListOptions) []ListOption {
	var ret []ListOption
	if opt.Page > 0 && opt.Size > 0 {
		ret = append(ret, WithPageSize(opt.Page, opt.Size))
	}
	if opt.Search != "" {
		ret = append(ret, WithSearch(opt.Search))
	}
	if opt.Sort != "" {
		ret = append(ret, WithOrder(opt.Sort))
	}
	return ret
}

type StorageErrorReason string

const (
	ErrNotFound      StorageErrorReason = "NotFound"
	ErrAlreadyExists StorageErrorReason = "AlreadyExists"
	ErrInvalid       StorageErrorReason = "Invalid"
	ErrInternal      StorageErrorReason = "Internal"
)

type StorageError struct {
	Resource string             `json:"resource,omitempty"`
	Name     string             `json:"name,omitempty"`
	Reason   StorageErrorReason `json:"reason,omitempty"`
	Message  string             `json:"message,omitempty"`
}

func (e *StorageError) Error() string {
	if e.Name == "" {
		if e.Message == "" {
			return fmt.Sprintf("%s: %s", e.Reason, e.Resource)
		}
		return fmt.Sprintf("%s: %s %s", e.Reason, e.Resource, e.Message)
	}
	if e.Message == "" {
		return fmt.Sprintf("%s: %s/%s", e.Reason, e.Resource, e.Name)
	}
	return fmt.Sprintf("%s: %s/%s %s", e.Reason, e.Resource, e.Name, e.Message)
}

func NewEmptyNameStorageError(resource string) *StorageError {
	return &StorageError{Reason: ErrInvalid, Resource: resource, Message: "name is empty"}
}

func NewNotFoundStorageError(resource, name string, err error) *StorageError {
	if err != nil {
		return &StorageError{Reason: ErrNotFound, Resource: resource, Name: name, Message: err.Error()}
	}
	return &StorageError{Reason: ErrNotFound, Resource: resource, Name: name}
}

func NewAlreadyExistsStorageError(resource, name string, err error) *StorageError {
	return &StorageError{Reason: ErrAlreadyExists, Resource: resource, Name: name, Message: err.Error()}
}

func NewStorageError(reason StorageErrorReason, resource, name string, err error) *StorageError {
	if err != nil {
		return &StorageError{Reason: reason, Resource: resource, Name: name, Message: err.Error()}
	}
	return &StorageError{Reason: reason, Resource: resource, Name: name}
}

func IsNotFound(err error) bool {
	var e *StorageError
	if errors.As(err, &e) {
		return e.Reason == ErrNotFound
	}
	return false
}

const (
	DBDriverPostgres = "postgres"
	DBDriverMySQL    = "mysql"
	DBDriverTiDB     = "tidb"
)

// nolint: tagalign
type Options struct {
	Addr     string            `json:"addr" description:"database host addr"`
	Driver   string            `json:"driver" description:"databse driver, mysql or postgres"`
	Username string            `json:"username" description:"database username"`
	Password string            `json:"password" description:"database password"`
	Database string            `json:"database" description:"database to use"`
	Params   map[string]string `json:"params" description:"additional database connection parameters"`

	SkipMigration bool `json:"skipMigration" description:"skip database migration"`
}

// ConnectionString returns the connection string for the database without the driver schema.
// for mysql, it returns "user:password@tcp(host:port)/database".
// for postgres, it returns "user:password@host:port/database".
func (o *Options) ConnectionString() string {
	switch o.Driver {
	case DBDriverMySQL, DBDriverTiDB:
		return fmt.Sprintf("mysql://%s:%s@tcp(%s)/%s?%s", o.Username, o.Password, o.Addr, o.Database, o.QueryString())
	case DBDriverPostgres:
		if o.Database == "" {
			return fmt.Sprintf("postgres://%s:%s@%s?%s", o.Username, o.Password, o.Addr, o.QueryString())
		}
		return fmt.Sprintf("postgres://%s:%s@%s/%s?%s", o.Username, o.Password, o.Addr, o.Database, o.QueryString())
	default:
		return ""
	}
}

func (o *Options) QueryString() string {
	values := url.Values{}
	switch o.Driver {
	case DBDriverMySQL:
		values.Add("parseTime", "True")
		values.Add("loc", "UTC")
	case DBDriverTiDB:
		values.Add("parseTime", "True")
		values.Add("loc", "UTC")
		// https://docs.pingcap.com/tidb/stable/system-variables#tidb_skip_isolation_level_check
		values.Add("tidb_skip_isolation_level_check", "1")
	case DBDriverPostgres:
		values.Add("timezone", "UTC")
		values.Add("sslmode", "disable")
	}
	for k, v := range o.Params {
		values.Add(k, v)
	}
	return values.Encode()
}

func NewDefaultOptions() *Options {
	return &Options{
		Addr:     "postgres:5432",
		Username: "postgres",
		Password: "",
		Driver:   "postgres",
		Database: "kubegems-pai",
		Params:   map[string]string{},
	}
}
