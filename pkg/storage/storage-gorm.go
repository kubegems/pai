package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/go-logr/logr"
	gomysql "github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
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
	return &GormStorage{db: db.Debug()}, nil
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

func (s *GormStorage) ListWithTotal(ctx context.Context, list any, total *int64, options ...ListOption) error {
	var opts ListOptions
	for _, opt := range options {
		opt(&opts)
	}
	if err := s.fromCondition(ctx, list).Scopes(opts.ScopesNoPager()...).Count(total).Error; err != nil {
		return mapGormError(err)
	}
	return mapGormError(s.fromCondition(ctx, list).Scopes(opts.Scopes()...).Find(list).Error)
}

func (s *GormStorage) Delete(ctx context.Context, name string, into any) error {
	return mapGormError(s.fromCondition(ctx, into).Where("name = ?", name).Delete(into).Error)
}

func (s *GormStorage) fromCondition(ctx context.Context, example any) *gorm.DB {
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
	return s.db.Table(tablename)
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
