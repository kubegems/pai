package storage

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/go-logr/logr"
	"github.com/jinzhu/inflection"
	"github.com/jmoiron/sqlx"
	"github.com/jmoiron/sqlx/reflectx"
	"gorm.io/gorm/schema"
)

const (
	FieldUpdatedAt = "updated_at"
	FieldCreatedAt = "created_at"
)

type SqlxStorage struct {
	db         *sqlx.DB
	conditions []Condition
}

var mapperjsontagfunc = reflectx.NewMapperTagFunc("json", strings.ToLower, func(value string) string {
	if val := strings.Split(value, ",")[0]; val == "-" {
		return ""
	} else {
		return schema.NamingStrategy{}.ColumnName("", val)
	}
})

func NewSqlxStorageFromDB(db *sql.DB, options *Options) (*SqlxStorage, error) {
	sqlxdb := sqlx.NewDb(db, options.Driver)
	sqlxdb.Mapper = mapperjsontagfunc
	sqlxdb = sqlxdb.Unsafe() // use unsafe to avoid sqlx's type check
	return &SqlxStorage{db: sqlxdb}, nil
}

func NewSqlxStorage(ctx context.Context, options *Options) (*SqlxStorage, error) {
	dsn := options.ConnectionString()
	if options.Driver == DBDriverMySQL {
		dsn = strings.TrimPrefix(dsn, "mysql://")
	}
	db, err := sqlx.ConnectContext(ctx, options.Driver, dsn)
	if err != nil {
		return nil, err
	}
	db.Mapper = mapperjsontagfunc
	db = db.Unsafe() // use unsafe to avoid sqlx's type check
	return &SqlxStorage{db: db}, nil
}

func (s *SqlxStorage) Create(ctx context.Context, name string, in any) error {
	names, values := s.prepare(in, false)
	if len(names) == 0 {
		return NewStorageError(ErrInvalid, errors.New("empty fields"))
	}
	query := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)", TableName(in),
		strings.Join(names, ","), strings.Repeat(",?", len(names))[1:])
	_, err := s.db.ExecContext(ctx, query, values...)
	if err != nil {
		logr.FromContextOrDiscard(ctx).Error(err, "failed to create", "query", query, "values", values)
	}
	return mapSqlxErr(err)
}

func (s *SqlxStorage) Get(ctx context.Context, name string, out any) error {
	// fields, _ := s.parseExample(out, false, true)
	// selectfields := strings.Join(fields, ",")
	wherequery, whereargs := s.where(Condition{Key: "name", Op: ConditionOperatorEqual, Value: name})
	table := TableName(out)
	query := fmt.Sprintf("SELECT * FROM %s %s LIMIT 1", table, wherequery)
	rows, err := s.db.QueryContext(ctx, query, whereargs...)
	if err != nil {
		return mapSqlxErr(err)
	}
	defer rows.Close()
	if !rows.Next() {
		return NewStorageError(ErrNotFound, errors.New("not found"))
	}
	return mapSqlxErr(s.ScanOne(rows, reflect.ValueOf(out)))
}

func (s *SqlxStorage) Update(ctx context.Context, name string, in any) error {
	fields, args := s.prepare(in, true)
	wherecond, whereargs := s.where(Condition{Key: "name", Op: ConditionOperatorEqual, Value: name})
	query := fmt.Sprintf("UPDATE %s SET %s %s", TableName(in), strings.Join(fields, " = ?,"), wherecond)
	_, err := s.db.ExecContext(ctx, query, append(args, whereargs...)...)
	return mapSqlxErr(err)
}

func (s *SqlxStorage) List(ctx context.Context, list any, options ...ListOption) error {
	wherecond, whereargs := s.where()
	query := fmt.Sprintf("SELECT * FROM %s %s", TableName(list), wherecond)
	rows, err := s.db.QueryContext(ctx, query, whereargs...)
	if err != nil {
		return err
	}
	defer rows.Close()
	return mapSqlxErr(s.ScanAll(rows, list))
}

func (s *SqlxStorage) ListWithTotal(ctx context.Context, list any, total *int64, options ...ListOption) error {
	// TODO:
	return nil
}

func (s *SqlxStorage) Delete(ctx context.Context, name string, out any) error {
	wherequery, whereargs := s.where(Condition{Key: "name", Op: ConditionOperatorEqual, Value: name})
	table := TableName(out)
	query := fmt.Sprintf("DELETE FROM %s %s", table, wherequery)
	_, err := s.db.ExecContext(ctx, query, whereargs...)
	return mapSqlxErr(err)
}

func (s *SqlxStorage) On(conds ...Condition) Storage {
	return &SqlxStorage{db: s.db, conditions: append(s.conditions, conds...)}
}

func (s *SqlxStorage) where(additional ...Condition) (string, []any) {
	if len(s.conditions) == 0 {
		return "", nil
	}
	conds, values := []string{}, []any{}
	for _, cond := range append(s.conditions, additional...) {
		switch cond.Op {
		case ConditionOperatorEqual:
			conds = append(conds, fmt.Sprintf("%s = ?", cond.Key))
		case ConditionOperatorNotEqual:
			conds = append(conds, fmt.Sprintf("%s != ?", cond.Key))
		case ConditionOperatorIn:
			conds = append(conds, fmt.Sprintf("%s IN (?)", cond.Key))
		case ConditionOperatorNotIn:
			conds = append(conds, fmt.Sprintf("%s NOT IN (?)", cond.Key))
		case ConditionOperatorExists:
			conds = append(conds, fmt.Sprintf("%s IS NOT NULL", cond.Key))
			continue
		}
		values = append(values, ToDriverValue(cond.Value))
	}
	return "WHERE " + strings.Join(conds, " AND "), values
}

func (s *SqlxStorage) prepare(m any, isupdate bool) ([]string, []any) {
	nowv := time.Now()
	names, values := []string{}, []any{}
	for name, value := range s.db.Mapper.FieldMap(reflect.ValueOf(m)) {
		if strings.Contains(name, ".") {
			continue
		}
		if isupdate && name == FieldCreatedAt {
			continue
		}
		if (isupdate && name == FieldUpdatedAt) || (!isupdate && (name == FieldCreatedAt || name == FieldUpdatedAt)) {
			TrySetTime(value, nowv)
		}
		names = append(names, name)
		values = append(values, ToDriverValue(value.Interface()))
	}
	return names, values
}

func TrySetTime(v reflect.Value, tim time.Time) {
	if !v.IsZero() || !v.CanSet() {
		return
	}
	for v.Kind() == reflect.Ptr {
		v = v.Elem()
	}
	if v.Kind() == reflect.TypeOf(time.Time{}).Kind() {
		v.Set(reflect.ValueOf(tim))
	}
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

func mapSqlxErr(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return NewStorageError(ErrNotFound, err)
	}
	return mapMysqlErr(err)
}

func (s *SqlxStorage) ScanOne(rows *sql.Rows, intov reflect.Value) error {
	columns, err := rows.Columns()
	if err != nil {
		return err
	}
	if len(columns) == 0 {
		return nil
	}
	if intov.Kind() != reflect.Ptr {
		return fmt.Errorf("dest must be a pointer")
	}
	destmap := s.db.Mapper.FieldMap(intov)
	values := make([]any, 0, len(columns))
	for _, column := range columns {
		if dest, ok := destmap[column]; ok {
			values = append(values, ToDriverScanner(dest))
		} else {
			values = append(values, new(any))
		}
	}
	return rows.Scan(values...)
}

func (s *SqlxStorage) ScanAll(rows *sql.Rows, dest any) error {
	value := reflect.ValueOf(dest)
	if value.Kind() != reflect.Ptr || value.IsNil() || reflect.Indirect(value).Kind() != reflect.Slice {
		return errors.New("must pass a pointer to slice")
	}
	directslice := reflect.Indirect(value)
	directslice.SetLen(0)

	itemtp := directslice.Type().Elem()
	for rows.Next() {
		itemptr := reflect.New(itemtp)
		if err := s.ScanOne(rows, itemptr); err != nil {
			return err
		}
		directslice = reflect.Append(directslice, itemptr.Elem())
	}
	value.Elem().Set(directslice)
	return nil
}

// WrapScanner wraps a struct pointer to implement sql.Scanner
type WrapScanner struct {
	Dest any
}

func (a *WrapScanner) Scan(src any) error {
	switch v := src.(type) {
	case []byte:
		return json.Unmarshal(v, a.Dest)
	case string:
		return json.Unmarshal([]byte(v), a.Dest)
	case nil:
		return nil
	default:
		return fmt.Errorf("unsupported type: %T", src)
	}
}

// ToDriverScanner converts a struct pointer to a sql.Valuer
func ToDriverScanner(into reflect.Value) any {
	if reflect.Indirect(into).Kind() == reflect.Struct {
		switch into.Interface().(type) {
		case time.Time, *time.Time:
			return into.Addr().Interface()
		case sql.Scanner:
			return into.Interface()
		default:
			return &WrapScanner{Dest: into.Addr().Interface()}
		}
	}
	return into.Addr().Interface()
}

func ToDriverValue(in any) any {
	if driver.IsValue(in) {
		return in
	}
	switch in.(type) {
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		return reflect.ValueOf(in).Int()
	case float32:
		return reflect.ValueOf(in).Float()
	}
	if valuer, ok := in.(driver.Valuer); ok {
		return valuer
	}
	raw, _ := json.Marshal(in)
	return raw
}
