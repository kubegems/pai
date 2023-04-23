package storage

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	gomysql "github.com/go-sql-driver/mysql"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/jinzhu/inflection"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"kubegems.io/pai/pkg/storage/migrations"
)

type Options struct {
	Addr     string `json:"addr" description:"mysql host addr"`
	Username string `json:"username" description:"mysql username"`
	Password string `json:"password" description:"mysql password"`
	Database string `json:"database" description:"database to use"`
}

func NewDefaultOptions() *Options {
	return &Options{
		Addr:     "kubegems-mysql:3306",
		Username: "root",
		Password: "",
		Database: "kubegems-pai",
	}
}

var _ Storage = &GormStorage{}

type GormStorage struct {
	db         *gorm.DB
	conditions []Condition
}

func NewGormStorage(options *Options) (*GormStorage, error) {
	mysqlconfig := &gomysql.Config{
		User:      options.Username,
		Passwd:    options.Password,
		Net:       "tcp",
		Addr:      options.Addr,
		DBName:    options.Database,
		Collation: "utf8mb4_general_ci",
		ParseTime: true,
		Loc:       time.UTC, // for timestamp
	}
	db, err := gorm.Open(mysql.New(mysql.Config{DSNConfig: mysqlconfig}), &gorm.Config{})
	if err != nil {
		return nil, fmt.Errorf("failed to open database connection: %w", err)
	}
	if err := createDatabaseIfNotExists(db, options.Database); err != nil {
		return nil, fmt.Errorf("failed to create database: %w", err)
	}
	if err := migrations.RunMigrations("mysql", mysqlconfig.FormatDSN()); err != nil {
		return nil, fmt.Errorf("failed to run migrations: %w", err)
	}
	return &GormStorage{db: db}, nil
}

func createDatabaseIfNotExists(db *gorm.DB, dbname string) error {
	return db.Exec("CREATE DATABASE IF NOT EXISTS `" + dbname + "`").Error
}

func (s *GormStorage) On(conds ...Condition) Storage {
	return &GormStorage{db: s.db, conditions: conds}
}

func (s *GormStorage) Create(ctx context.Context, name string, in any) error {
	return mapGormError(s.fromCondition(ctx, in).Create(in).Error)
}

func (s *GormStorage) Get(ctx context.Context, name string, into any) error {
	return mapGormError(s.fromCondition(ctx, into).Where("name = ?", name).First(into).Error)
}

func (s *GormStorage) Update(ctx context.Context, name string, into any) error {
	return mapGormError(s.fromCondition(ctx, into).Where("name = ?", name).Updates(into).Error)
}

func (s *GormStorage) List(ctx context.Context, list any, options ...ListOption) error {
	return mapGormError(s.fromCondition(ctx, list).Find(list).Error)
}

func (s *GormStorage) Delete(ctx context.Context, name string, into any) error {
	return mapGormError(s.fromCondition(ctx, into).Where("name = ?", name).Delete(into).Error)
}

func (s *GormStorage) fromCondition(ctx context.Context, example any) *gorm.DB {
	db := s.db
	tablename, err := tableNameOf(example)
	if err != nil {
		db.AddError(err)
		return db
	}
	for _, cond := range s.conditions {
		switch cond.Op {
		case ConditionOperatorEqual:
			db = db.Where(cond.Key+" = ?", cond.Value)
		case ConditionOperatorNotEqual:
			db = db.Where(cond.Key+" != ?", cond.Value)
		case ConditionOperatorExists:
			db = db.Where(cond.Key + " IS NOT NULL")
		case ConditionOperatorIn:
			db = db.Where(cond.Key+" IN ?", cond.Value)
		case ConditionOperatorNotIn:
			db = db.Where(cond.Key+" NOT IN ?", cond.Value)
		}
	}
	return s.db.Table(tablename)
}

func tableNameOf(example any) (string, error) {
	t := reflect.Indirect(reflect.ValueOf(example)).Type()
	for t.Kind() == reflect.Ptr || t.Kind() == reflect.Slice {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return "", fmt.Errorf("unsupported type %s.%s", t.PkgPath(), t.Name())
	}
	if t.Name() == "" {
		return "", fmt.Errorf("unsupported type %s.%s", t.PkgPath(), t.Name())
	}
	return inflection.Plural(strings.ToLower(t.Name())), nil
}

func mapGormError(err error) error {
	if err == nil {
		return nil
	}
	mysqle := &gomysql.MySQLError{}
	if errors.As(err, &mysqle) {
		switch mysqle.Number {
		case 1062: // duplicate key
			return NewStorageError(ErrAlreadyExists, err)
		case 1452: // foreign key constraint fails
			return NewStorageError(ErrNotFound, err)
		default:
			return NewStorageError(ErrInvalid, err)
		}
	}
	switch err {
	case gorm.ErrRecordNotFound:
		return NewStorageError(ErrNotFound, err)
	case gorm.ErrDuplicatedKey:
		return NewStorageError(ErrAlreadyExists, err)
	}
	return err
}
