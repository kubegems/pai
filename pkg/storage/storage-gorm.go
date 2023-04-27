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
	return &GormStorage{db: db}, nil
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
	if tablenamed, ok := example.(interface{ TableName() string }); ok {
		return tablenamed.TableName(), nil
	}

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
