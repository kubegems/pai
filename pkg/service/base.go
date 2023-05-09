package service

import (
	"context"
	"reflect"
	"time"

	"kubegems.io/pai/pkg/storage"
)

type Base struct {
	Name        string    `json:"name" validate:"required,gt=1,lt=20"`
	Creator     string    `json:"creator"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

func (b *Base) SetCreator(username string) {
	b.Creator = username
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
