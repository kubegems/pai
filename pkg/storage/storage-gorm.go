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
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/go-logr/logr"
	gomysql "github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jinzhu/inflection"
	"github.com/lib/pq"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/selection"
	"kubegems.io/pai/pkg/storage/migrations"
)

var _ Storage = &GormStorage{}

type GormStorage struct {
	db         *gorm.DB
	conditions []Condition
	helper     *StructHelper
	options    *Options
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
	if !options.SkipMigration {
		log.Info("schema migration", "database", options.Database)
		if err := migrations.RunMigrations(ctx, dburl); err != nil {
			return nil, fmt.Errorf("failed to run migrations: %w", err)
		}
	}
	var driver gorm.Dialector
	switch options.Driver {
	case DBDriverMySQL, DBDriverTiDB:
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
	return &GormStorage{db: db.Debug(), helper: NewStructHelper(), options: options}, nil
}

func createDatabaseIfNotExists(ctx context.Context, options *Options) error {
	nodboptions := *options
	nodboptions.Database = ""
	driver, dsn, dbname := nodboptions.Driver, nodboptions.ConnectionString(), options.Database

	switch driver {
	case DBDriverMySQL, DBDriverTiDB:
		db, err := sql.Open("mysql", strings.TrimPrefix(dsn, "mysql://"))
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
		conditions: append(s.conditions, conds...),
		helper:     s.helper,
		options:    s.options,
	}
}

func (s *GormStorage) Create(ctx context.Context, in Object) error {
	resource := TableName(in)
	name := in.GetName()
	if name == "" {
		return NewEmptyNameStorageError(resource)
	}
	if in.GetCreatedAt().IsZero() {
		now := time.Now()
		in.SetCreatedAt(now)
		in.SetUpdatedAt(now)
	}
	save := s.helper.ToDriverValueMap(in)
	s.updateCondOnSave(save, s.conditions)
	if err := s.prepare(ctx, resource).Create(save).Error; err != nil {
		return mapGormError(err, resource, name)
	}
	return nil
}

// updateCondOnSave insert cond to save
// incase of s.On("kind"="abc").Create(obj) will insert a field "kind"="abc" to obj on save.
func (s *GormStorage) updateCondOnSave(values map[string]any, cond []Condition) {
	for _, cond := range cond {
		if cond.Op == ConditionOperatorEqual {
			values[cond.Key] = cond.Value
		}
	}
}

func (s *GormStorage) Get(ctx context.Context, name string, into Object) error {
	resource := TableName(into)
	if name == "" {
		return NewEmptyNameStorageError(resource)
	}
	rows, err := s.prepare(ctx, resource).Where("name = ?", name).Limit(1).Rows()
	if err != nil {
		return mapGormError(err, resource, name)
	}
	defer rows.Close()
	if !rows.Next() {
		return NewNotFoundStorageError(resource, name, fmt.Errorf("not found"))
	}
	if err := s.helper.ScanOne(rows, into); err != nil {
		return mapGormError(err, resource, name)
	}
	return nil
}

func (s *GormStorage) Update(ctx context.Context, into Object) error {
	resource := TableName(into)
	name := into.GetName()
	if name == "" {
		return NewEmptyNameStorageError(resource)
	}
	into.SetUpdatedAt(time.Now())
	if into.GetCreatedAt().IsZero() {
		into.SetCreatedAt(into.GetUpdatedAt())
	}
	save := s.helper.ToDriverValueMap(into)
	s.updateCondOnSave(save, s.conditions)
	if err := s.prepare(ctx, resource).Where("name = ?", name).Updates(save).Error; err != nil {
		return mapGormError(err, resource, name)
	}
	return nil
}

func (s *GormStorage) List(ctx context.Context, list any, options ...ListOption) error {
	opts := &ListOptions{}
	for _, opt := range options {
		opt(opts)
	}
	return s.list(ctx, list, opts.Total, opts)
}

func (s *GormStorage) Delete(ctx context.Context, into Object) error {
	resource := TableName(into)
	name := into.GetName()
	if name == "" {
		return NewEmptyNameStorageError(resource)
	}
	intoV := s.helper.ToDriverValueMap(into)
	del := s.prepare(ctx, resource).Where("name = ?", name).Delete(intoV)
	if err := del.Error; err != nil {
		return mapGormError(err, resource, name)
	}
	if del.RowsAffected == 0 {
		return NewNotFoundStorageError(resource, name, fmt.Errorf("not found"))
	}
	return nil
}

func (s *GormStorage) list(ctx context.Context, list any, total *int64, opts *ListOptions) error {
	resource, err := TableNameFromList(list)
	if err != nil {
		return err
	}
	db := s.prepare(ctx, resource)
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
	if opts.LabelSelector != nil {
		db = s.applyLabelsSelector(db, opts.LabelSelector)
	}
	if opts.Page > 0 && opts.Size > 0 {
		if total != nil {
			if err := db.Count(total).Error; err != nil {
				return mapGormError(err, resource, "")
			}
		}
		db = db.Offset((opts.Page - 1) * opts.Size).Limit(opts.Size)
	}
	// fields filter
	if len(opts.Fields) > 0 {
		db = db.Select(s.quoteKeys(opts.Fields))
	} else {
		db = db.Select(s.quoteKeys(s.helper.Fields(list)))
	}
	rows, err := db.Rows()
	if err != nil {
		return mapGormError(err, resource, "")
	}
	defer rows.Close()
	if err := s.helper.ScanAll(rows, list); err != nil {
		return mapGormError(err, resource, "")
	}
	return nil
}

func (s *GormStorage) applyLabelsSelector(db *gorm.DB, sel labels.Selector) *gorm.DB {
	if sel == nil {
		return db
	}
	reqs, selectable := sel.Requirements()
	if !selectable {
		return db
	}
	for _, req := range reqs {
		key := fmt.Sprintf(`%s -> '$."%s"'`, s.quoteKey("labels"), req.Key())
		val, _ := req.Values().PopAny()
		listval := req.Values().List()
		switch req.Operator() {
		case selection.Equals, selection.DoubleEquals:
			db = db.Where(key+" = ?", val)
		case selection.NotEquals:
			db = db.Where(key+" != ?", val)
		case selection.In:
			db = db.Where(key+" IN ?", listval)
		case selection.NotIn:
			db = db.Where(key+" NOT IN ?", listval)
		case selection.DoesNotExist:
			db = db.Where(key + " IS NULL")
		case selection.Exists:
			db = db.Where(key + " IS NOT NULL")
		case selection.GreaterThan:
			db = db.Where(key+" > ?", val)
		case selection.LessThan:
			db = db.Where(key+" < ?", val)
		}
	}
	return db
}

func (s *GormStorage) prepare(_ context.Context, tablename string) *gorm.DB {
	db := s.db
	for _, cond := range s.conditions {
		key, val := s.quoteKey(cond.Key), cond.Value
		switch cond.Op {
		case ConditionOperatorEqual:
			db = db.Where(key+" = ?", val)
		case ConditionOperatorNotEqual:
			db = db.Where(key+" != ?", val)
		case ConditionOperatorExists:
			db = db.Where(key + " IS NOT NULL")
		case ConditionOperatorIn:
			db = db.Where(key+" IN ?", val)
		case ConditionOperatorNotIn:
			db = db.Where(key+" NOT IN ?", val)
		}
	}
	return db.Table(tablename)
}

func (s *GormStorage) quoteKeys(key []string) []string {
	for i, k := range key {
		key[i] = s.quoteKey(k)
	}
	return key
}

func (s *GormStorage) quoteKey(key string) string {
	switch s.options.Driver {
	case DBDriverMySQL, DBDriverTiDB, "":
		return fmt.Sprintf("`%s`", key)
	case DBDriverPostgres:
		return fmt.Sprintf(`"%s"`, key)
	default:
		return key
	}
}

func mapGormError(err error, resource string, name string) error {
	if err == nil {
		return nil
	}
	switch err {
	case gorm.ErrRecordNotFound:
		return NewNotFoundStorageError(resource, name, err)
	case gorm.ErrDuplicatedKey:
		return NewAlreadyExistsStorageError(resource, name, err)
	}
	mysqle := &gomysql.MySQLError{}
	if errors.As(err, &mysqle) {
		switch mysqle.Number {
		case 1062: // duplicate key
			return NewAlreadyExistsStorageError(resource, name, err)
		case 1452: // foreign key constraint fails
			return NewNotFoundStorageError(resource, name, err)
		default:
			return NewStorageError(ErrInvalid, resource, name, err)
		}
	}
	return err
}

func TableNameFromList(example any) (string, error) {
	v := reflect.ValueOf(example)
	v = reflect.Indirect(v)
	if v.Kind() != reflect.Slice {
		return "", NewStorageError(ErrInvalid, "list", "", errors.New("list items must be a slice"))
	}
	t := v.Type().Elem()
	val := reflect.New(t).Interface()
	return TableName(val), nil
}

func TableName(example any) string {
	if tablenamed, ok := example.(interface{ TableName() string }); ok {
		return tablenamed.TableName()
	}
	t := reflect.ValueOf(example).Type()
	for t.Kind() == reflect.Ptr || t.Kind() == reflect.Slice {
		t = t.Elem()
	}
	name := t.Name()
	// remove [] from name (generic type)
	if i := strings.Index(name, "["); i != -1 {
		name = name[:i]
	}
	return inflection.Plural(strings.ToLower(name))
}
