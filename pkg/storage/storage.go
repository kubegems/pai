package storage

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"
	"kubegems.io/kubegems/pkg/utils/httputil/request"
)

type Storage interface {
	Create(ctx context.Context, name string, in any) error
	Get(ctx context.Context, name string, out any) error
	Update(ctx context.Context, name string, in any) error
	List(ctx context.Context, list any, options ...ListOption) error
	ListWithTotal(ctx context.Context, list any, total *int64, options ...ListOption) error
	Delete(ctx context.Context, name string, out any) error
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

type ListOptions struct {
	Page   int
	Size   int
	Order  string
	Search string
}

func (opts *ListOptions) Scopes() []func(db *gorm.DB) *gorm.DB {
	scopes := opts.ScopesNoPager()
	if pageSize := opts.scopePageSize(); pageSize != nil {
		scopes = append(scopes, pageSize)
	}
	return scopes
}

func (opts *ListOptions) ScopesNoPager() []func(db *gorm.DB) *gorm.DB {
	var ret []func(db *gorm.DB) *gorm.DB
	if order := opts.scopeOrder(); order != nil {
		ret = append(ret, order)
	}
	if search := opts.scopeSearch(); search != nil {
		ret = append(ret, search)
	}
	return ret
}

func (opts *ListOptions) scopePageSize() func(db *gorm.DB) *gorm.DB {
	if opts.Page > 0 && opts.Size > 0 {
		return func(db *gorm.DB) *gorm.DB {
			return db.Offset((opts.Page - 1) * opts.Size).Limit(opts.Size)
		}
	}
	return nil
}

func (opts *ListOptions) scopeOrder() func(db *gorm.DB) *gorm.DB {
	if opts.Order != "" {
		if strings.HasPrefix(opts.Order, "-") {
			return func(db *gorm.DB) *gorm.DB {
				field := strings.TrimPrefix(opts.Order, "-")
				return db.Order(field + " DESC")
			}
		} else {
			return func(db *gorm.DB) *gorm.DB {
				return db.Order(opts.Order + " ASC")
			}
		}
	}
	return nil
}

func (opts *ListOptions) scopeSearch() func(db *gorm.DB) *gorm.DB {
	if opts.Search != "" {
		return func(db *gorm.DB) *gorm.DB {
			return db.Where("name like ?", fmt.Sprintf("%%%s%%", opts.Search))
		}
	}
	return nil
}

type ListOption func(*ListOptions)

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
	ErrNotFound      StorageErrorReason = "not found"
	ErrAlreadyExists StorageErrorReason = "already exists"
	ErrInvalid       StorageErrorReason = "invalid"
	ErrInternal      StorageErrorReason = "internal"
)

type StorageError struct {
	Reason  StorageErrorReason `json:"reason,omitempty"`
	Message string             `json:"message,omitempty"`
}

func (e *StorageError) Error() string {
	return fmt.Sprintf("%s: %s", e.Reason, e.Message)
}

func NewStorageError(reason StorageErrorReason, err error) *StorageError {
	return &StorageError{Reason: reason, Message: err.Error()}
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
)

type Options struct {
	Addr     string `json:"addr" description:"database host addr"`
	Driver   string `json:"driver" description:"databse driver, mysql or postgres"`
	Username string `json:"username" description:"database username"`
	Password string `json:"password" description:"database password"`
	Database string `json:"database" description:"database to use"`
}

// ConnectionString returns the connection string for the database without the driver schema.
// for mysql, it returns "user:password@tcp(host:port)/database".
// for postgres, it returns "user:password@host:port/database".
func (o *Options) ConnectionString() string {
	switch o.Driver {
	case DBDriverMySQL:
		return fmt.Sprintf("mysql://%s:%s@tcp(%s)/%s?parseTime=True&loc=UTC", o.Username, o.Password, o.Addr, o.Database)
	case DBDriverPostgres:
		if o.Database == "" {
			return fmt.Sprintf("postgres://%s:%s@%s?timezone=UTC&sslmode=disable", o.Username, o.Password, o.Addr)
		}
		return fmt.Sprintf("postgres://%s:%s@%s/%s?timezone=UTC&sslmode=disable", o.Username, o.Password, o.Addr, o.Database)
	default:
		return ""
	}
}

func NewDefaultOptions() *Options {
	return &Options{
		Addr:     "postgres:5432",
		Username: "postgres",
		Password: "",
		Driver:   "postgres",
		Database: "kubegems-pai",
	}
}
