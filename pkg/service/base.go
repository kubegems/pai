package service

import (
	"context"
	"time"

	"kubegems.io/pai/pkg/regions"
	"kubegems.io/pai/pkg/storage"
)

type Base struct {
	Name        string    `json:"name" validate:"required,gt=3,lt=20"`
	Creator     string    `json:"creator,omitempty"`
	Description string    `json:"description,omitempty" validate:"required,gt=6"`
	CreatedAt   time.Time `json:"createdAt,omitempty"`
	UpdatedAt   time.Time `json:"updatedAt,omitempty"`
}

func (b *Base) SetCreator(username string) {
	b.Creator = username
}

type CoreService struct {
	s storage.Storage
	c regions.Clients
}

func NewService(s storage.Storage, c regions.Clients) *CoreService {
	return &CoreService{s: s, c: c}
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
	if err := s.Get(ctx, name, data); err != nil {
		if !storage.IsNotFound(err) {
			return err
		}
		return s.Create(ctx, name, data)
	}
	return s.Update(ctx, name, data)
}
