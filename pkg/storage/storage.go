package storage

import (
	"context"
	"errors"
	"fmt"
)

type Storage interface {
	Create(ctx context.Context, name string, in any) error
	Get(ctx context.Context, name string, out any) error
	Update(ctx context.Context, name string, in any) error
	List(ctx context.Context, list any, options ...ListOption) error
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

type ListOption func(*ListOptions)

func WithPage(page int) ListOption {
	return func(o *ListOptions) {
		o.Page = page
	}
}

func WithSize(size int) ListOption {
	return func(o *ListOptions) {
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

type StorageErrorReason string

const (
	ErrNotFound      StorageErrorReason = "not found"
	ErrAlreadyExists StorageErrorReason = "already exists"
	ErrInvalid       StorageErrorReason = "invalid"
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
