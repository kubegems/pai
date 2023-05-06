package storage

import (
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/jmoiron/sqlx/reflectx"
	"gorm.io/gorm/schema"
)

const (
	FieldUpdatedAt = "updated_at"
	FieldCreatedAt = "created_at"
)

type StructHelper struct {
	mapper *reflectx.Mapper
}

func NewStructHelper() *StructHelper {
	mapper := reflectx.NewMapperTagFunc("json", strings.ToLower, func(value string) string {
		if val := strings.Split(value, ",")[0]; val == "-" {
			return ""
		} else {
			return schema.NamingStrategy{}.ColumnName("", val)
		}
	})
	return &StructHelper{mapper: mapper}
}

func (h *StructHelper) ToDriverValueMap(target any, isupdate bool) map[string]any {
	nowv := time.Now()
	result := map[string]any{}
	for name, value := range h.mapper.FieldMap(reflect.ValueOf(target)) {
		if strings.Contains(name, ".") {
			continue
		}
		if isupdate && name == FieldCreatedAt {
			continue
		}
		if (isupdate && name == FieldUpdatedAt) || (!isupdate && (name == FieldCreatedAt || name == FieldUpdatedAt)) {
			h.TrySetTime(value, nowv)
		}
		result[name] = h.ToDriverValue(value.Interface())
	}
	return result
}

func (h *StructHelper) ToDriverValue(in any) any {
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
	// implement driver.Valuer interface
	return &WrapStruct{Dest: in}
}

func (h *StructHelper) ScanAll(rows *sql.Rows, dest any) error {
	value := reflect.ValueOf(dest)
	if value.Kind() != reflect.Ptr || value.IsNil() || reflect.Indirect(value).Kind() != reflect.Slice {
		return errors.New("must pass a pointer to slice")
	}
	directslice := reflect.Indirect(value)
	directslice.SetLen(0)
	itemtp := directslice.Type().Elem()
	for rows.Next() {
		itemptr := reflect.New(itemtp)
		if err := h.ScanOne(rows, itemptr.Interface()); err != nil {
			return err
		}
		directslice = reflect.Append(directslice, itemptr.Elem())
	}
	value.Elem().Set(directslice)
	return nil
}

func (h *StructHelper) ScanOne(rows *sql.Rows, intov any) error {
	columns, err := rows.Columns()
	if err != nil {
		return err
	}
	if len(columns) == 0 {
		return nil
	}
	destmap := h.ToDriverScannerMap(intov)
	values := make([]any, 0, len(columns))
	for _, column := range columns {
		if dest, ok := destmap[column]; ok {
			values = append(values, dest)
		} else {
			values = append(values, new(any))
		}
	}
	return rows.Scan(values...)
}

func (h *StructHelper) ToDriverScannerMap(target any) map[string]any {
	ret := map[string]any{}
	for name, value := range h.mapper.FieldMap(reflect.Indirect(reflect.ValueOf(target))) {
		if strings.Contains(name, ".") {
			continue
		}
		ret[name] = h.ToDriverScanner(value)
	}
	return ret
}

func (h *StructHelper) TrySetTime(v reflect.Value, tim time.Time) {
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

// WrapStruct wraps a struct pointer to implement sql.Scanner
type WrapStruct struct {
	Dest any
}

func (a *WrapStruct) Scan(src any) error {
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

func (a *WrapStruct) Value() (driver.Value, error) {
	return json.Marshal(a.Dest)
}

// ToDriverScanner converts a struct pointer to a sql.Valuer
func (h *StructHelper) ToDriverScanner(into reflect.Value) any {
	kind := reflect.Indirect(into).Kind()
	if kind == reflect.Struct {
		switch into.Interface().(type) {
		case time.Time, *time.Time:
			return into.Addr().Interface()
		case sql.Scanner:
			return into.Interface()
		default:
			return &WrapStruct{Dest: into.Addr().Interface()}
		}
	}
	if kind == reflect.Map {
		// implement sql.Scanner interface
		return &WrapStruct{Dest: into.Addr().Interface()}
	}
	return into.Addr().Interface()
}
