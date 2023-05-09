package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/go-logr/logr"
	gomysql "github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jinzhu/inflection"
	"github.com/lib/pq"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"kubegems.io/pai/pkg/storage/migrations"
)

var _ Storage = &GormStorage{}

type GormStorage struct {
	db         *gorm.DB
	conditions []Condition
	helper     *StructHelper
}

func (s *GormStorage) InnerDB() *gorm.DB {
	return s.db
}

func NewGormStorage(ctx context.Context, options *Options) (*GormStorage, error) {
	log := logr.FromContextOrDiscard(ctx)
	dburl := options.ConnectionString()
	log.Info("database check", "database", options.Database)
	if err := createDatabaseIfNotExists(ctx, options); err != nil {
		return nil, fmt.Errorf("failed to create database: %w", err)
	}
	log.Info("schema migration", "database", options.Database)
	if err := migrations.RunMigrations(ctx, dburl); err != nil {
		return nil, fmt.Errorf("failed to run migrations: %w", err)
	}
	var driver gorm.Dialector
	switch options.Driver {
	case DBDriverMySQL:
		driver = mysql.Open(strings.TrimPrefix(dburl, "mysql://"))
	case DBDriverPostgres:
		driver = postgres.Open(dburl)
	default:
		return nil, fmt.Errorf("empty or unsupported database driver: [%s]", options.Driver)
	}
	db, err := gorm.Open(driver, &gorm.Config{})
	if err != nil {
		return nil, fmt.Errorf("failed to open database connection: %w", err)
	}
	return &GormStorage{db: db.Debug(), helper: NewStructHelper()}, nil
}

func createDatabaseIfNotExists(ctx context.Context, options *Options) error {
	nodboptions := *options
	nodboptions.Database = ""
	driver, dsn, dbname := nodboptions.Driver, nodboptions.ConnectionString(), options.Database

	switch driver {
	case DBDriverMySQL:
		db, err := sql.Open(options.Driver, strings.TrimPrefix(dsn, "mysql://"))
		if err != nil {
			return fmt.Errorf("failed to open database connection: %w", err)
		}
		defer db.Close()
		_, err = db.ExecContext(ctx, "CREATE DATABASE IF NOT EXISTS `"+dbname+"`")
		return err
	case DBDriverPostgres:
		db, err := sql.Open("pgx/v5", dsn) // gorm use the pgx driver
		if err != nil {
			return fmt.Errorf("failed to open database connection: %w", err)
		}
		defer db.Close()
		_, err = db.ExecContext(ctx, `CREATE DATABASE "`+dbname+`"`)
		// https://www.postgresql.org/docs/8.2/errcodes-appendix.html
		// 42P04	DUPLICATE DATABASE	duplicate_database
		pge := &pgconn.PgError{} // pgx driver
		if errors.As(err, &pge) && pge.Code == "42P04" {
			return nil
		}
		pqe := &pq.Error{} // lib/pq driver
		if errors.As(err, &pqe) && pqe.Code == "42P04" {
			return nil
		}
		return err
	default:
		return nil
	}
}

func (s *GormStorage) On(conds ...Condition) Storage {
	return &GormStorage{
		db:         s.db,
		conditions: conds,
		helper:     s.helper,
	}
}

func (s *GormStorage) Create(ctx context.Context, name string, in any) error {
	if name == "" {
		return NewStorageError(ErrInvalid, fmt.Errorf("name is empty"))
	}
	save := s.helper.ToDriverValueMap(in, false)
	return mapGormError(s.prepare(ctx, in).Create(save).Error)
}

func (s *GormStorage) Get(ctx context.Context, name string, into any) error {
	if name == "" {
		return NewStorageError(ErrInvalid, fmt.Errorf("name is empty"))
	}
	rows, err := s.prepare(ctx, into).Where("name = ?", name).Limit(1).Rows()
	if err != nil {
		return mapGormError(err)
	}
	defer rows.Close()
	if !rows.Next() {
		return NewStorageError(ErrNotFound, fmt.Errorf("not found"))
	}
	if err := s.helper.ScanOne(rows, into); err != nil {
		return mapGormError(err)
	}
	return nil
}

func (s *GormStorage) Update(ctx context.Context, name string, into any) error {
	if name == "" {
		return NewStorageError(ErrInvalid, fmt.Errorf("name is empty"))
	}
	save := s.helper.ToDriverValueMap(into, true)
	return mapGormError(s.prepare(ctx, into).Where("name = ?", name).Updates(save).Error)
}

func (s *GormStorage) List(ctx context.Context, list any, options ...ListOption) error {
	opts := &ListOptions{}
	for _, opt := range options {
		opt(opts)
	}
	return s.list(ctx, list, opts)
}

func (s *GormStorage) Count(ctx context.Context, list any, options ...ListOption) (int64, error) {
	opts := &ListOptions{}
	for _, opt := range options {
		opt(opts)
	}
	count := new(int64)
	err := s.count(ctx, list, count, opts)
	return *count, mapGormError(err)
}

func (s *GormStorage) ListWithTotal(ctx context.Context, list any, total *int64, options ...ListOption) error {
	opts := &ListOptions{}
	for _, opt := range options {
		opt(opts)
	}
	if err := s.count(ctx, list, total, opts); err != nil {
		return mapGormError(err)
	}
	if err := s.list(ctx, list, opts); err != nil {
		return mapGormError(err)
	}
	return nil
}

func (s *GormStorage) Delete(ctx context.Context, name string, into any) error {
	if name == "" {
		return NewStorageError(ErrInvalid, fmt.Errorf("name is empty"))
	}
	intoV := s.helper.ToDriverValueMap(into, true)
	return mapGormError(s.prepare(ctx, into).Where("name = ?", name).Delete(intoV).Error)
}

func (s *GormStorage) count(ctx context.Context, list any, count *int64, opts *ListOptions) error {
	err := s.applyListOptions(s.prepare(ctx, list), opts, false).Count(count).Error
	return mapGormError(err)
}

func (s *GormStorage) list(ctx context.Context, list any, opts *ListOptions) error {
	rows, err := s.applyListOptions(s.prepare(ctx, list), opts, true).Rows()
	if err != nil {
		return mapGormError(err)
	}
	defer rows.Close()
	return mapGormError(s.helper.ScanAll(rows, list))
}

func (s *GormStorage) applyListOptions(db *gorm.DB, opts *ListOptions, withpage bool) *gorm.DB {
	if opts.Order != "" {
		if strings.HasPrefix(opts.Order, "-") {
			db = db.Order(strings.TrimPrefix(opts.Order, "-") + " DESC")
		} else {
			db = db.Order(opts.Order + " ASC")
		}
	}
	if opts.Search != "" {
		db = db.Where("name like ?", fmt.Sprintf("%%%s%%", opts.Search))
	}
	if withpage && opts.Page > 0 && opts.Size > 0 {
		db = db.Offset((opts.Page - 1) * opts.Size).Limit(opts.Size)
	}
	return db
}

func (s *GormStorage) prepare(ctx context.Context, example any) *gorm.DB {
	db := s.db
	tablename := TableName(example)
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
	return db.Table(tablename)
}

func mapGormError(err error) error {
	if err == nil {
		return nil
	}
	switch err {
	case gorm.ErrRecordNotFound:
		return NewStorageError(ErrNotFound, err)
	case gorm.ErrDuplicatedKey:
		return NewStorageError(ErrAlreadyExists, err)
	}
	return mapMysqlErr(err)
}

func mapMysqlErr(err error) error {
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
	return err
}

func TableName(example any) string {
	if tablenamed, ok := example.(interface{ TableName() string }); ok {
		return tablenamed.TableName()
	}
	t := reflect.ValueOf(example).Type()
	for t.Kind() == reflect.Ptr || t.Kind() == reflect.Slice {
		t = t.Elem()
	}
	return inflection.Plural(strings.ToLower(t.Name()))
}
