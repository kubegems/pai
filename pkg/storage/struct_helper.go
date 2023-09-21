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
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	"golang.org/x/exp/maps"
	"gorm.io/gorm/schema"
)

const (
	FieldUpdatedAt = "updated_at"
	FieldCreatedAt = "created_at"
)

type StructHelper struct {
	NameFunc func(string) string
}

func NewStructHelper() *StructHelper {
	return &StructHelper{NameFunc: func(name string) string {
		return schema.NamingStrategy{}.ColumnName("", name)
	}}
}

func (h *StructHelper) Fields(target any) []string {
	return maps.Keys(h.fields(reflect.TypeOf(target)))
}

func (h *StructHelper) fields(t reflect.Type) map[string]struct{} {
	for t.Kind() == reflect.Ptr ||
		t.Kind() == reflect.Slice ||
		t.Kind() == reflect.Array {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return nil
	}
	fields := map[string]struct{}{}
	for i := 0; i < t.NumField(); i++ {
		structfield := t.Field(i)
		isEmbedded, isIgnore, filedName := structFieldInfo(structfield, reflect.Value{})
		if isIgnore {
			continue
		}
		if isEmbedded {
			maps.Copy(fields, h.fields(structfield.Type))
			continue
		}
		if h.NameFunc != nil {
			filedName = h.NameFunc(filedName)
		}
		if filedName == "" {
			continue
		}
		fields[filedName] = struct{}{}
	}
	return fields
}

func (h *StructHelper) ToDriverValueMap(target any, isupdate bool) map[string]any {
	nowv := time.Now()
	result := map[string]any{}
	kvs := h.FieldMap(reflect.ValueOf(target), false)
	for name, value := range kvs {
		if isupdate && name == FieldCreatedAt {
			continue
		}
		if (isupdate && name == FieldUpdatedAt) || (!isupdate && (name == FieldCreatedAt || name == FieldUpdatedAt)) {
			h.TrySetTime(value, nowv)
		}
		result[name] = ToDriverValue(value)
	}
	return result
}

func ToDriverValue(v reflect.Value) any {
	if driver.IsValue(v.Interface()) {
		return v.Interface()
	}
	if valuer, ok := v.Interface().(driver.Valuer); ok {
		return valuer
	}
	switch v.Kind() {
	case reflect.String:
		return v.String()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return v.Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return int64(v.Uint())
	case reflect.Float32, reflect.Float64:
		return v.Float()
	case reflect.Slice:
		if v.Type().Elem().Kind() == reflect.Uint8 {
			return v.Bytes()
		}
	case reflect.Bool:
		return v.Bool()
	}
	// is nil pointer
	if v.Kind() == reflect.Ptr && v.IsNil() {
		return nil
	}
	return &AnyValuer{Source: v.Interface()}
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
	for name, value := range h.FieldMap(reflect.ValueOf(target), true) {
		ret[name] = ToDriverScanner(value)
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

type NullTimeScanner struct {
	inner *sql.NullTime
	val   reflect.Value
}

func (n *NullTimeScanner) Scan(value any) error {
	if err := n.inner.Scan(value); err != nil {
		return err
	}
	if n.inner.Valid {
		n.val.Set(reflect.ValueOf(&n.inner.Time))
	} else {
		n.val.SetZero() // set null
	}
	return nil
}

type BoolScanner struct {
	Dest reflect.Value
}

func (b BoolScanner) Scan(src any) error {
	// handler bitmap(0,1) to bool
	if data, ok := src.([]byte); ok {
		if len(data) == 0 {
			return nil
		}
		switch data[0] {
		case 0:
			src = false
		case 1:
			src = true
		}
	}
	val, err := driver.Bool.ConvertValue(src)
	if err != nil {
		return err
	}
	bv, _ := val.(bool)
	b.Dest.SetBool(bv)
	return nil
}

type StringScanner struct {
	Dest reflect.Value
}

func (s StringScanner) Scan(src any) error {
	nulstr := sql.NullString{}
	if err := nulstr.Scan(src); err != nil {
		return err
	}
	s.Dest.SetString(nulstr.String)
	return nil
}

type ValueScanner struct {
	Dest reflect.Value
}

func (v ValueScanner) Scan(src any) error {
	var data []byte
	switch val := src.(type) {
	case []byte:
		data = val
	case string:
		data = []byte(val)
	case nil:
	default:
		return fmt.Errorf("unsupported type: %T", src)
	}
	if len(data) == 0 || string(data) == "null" {
		if v.Dest.CanSet() {
			v.Dest.SetZero()
		}
		return nil
	}
	switch v.Dest.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Map, reflect.Slice:
		if v.Dest.IsNil() {
			v.Dest.Set(reflect.New(v.Dest.Type()).Elem())
		}
	}
	return json.Unmarshal(data, v.Dest.Addr().Interface())
}

type AnyValuer struct {
	Source any
}

func (a AnyValuer) Value() (driver.Value, error) {
	if a.Source == nil {
		return nil, nil
	}
	return json.Marshal(a.Source)
}

// ToDriverScanner converts a struct fields to pointers to a sql.Valuer
func ToDriverScanner(into reflect.Value) any {
	if scanner, ok := into.Interface().(sql.Scanner); ok {
		return scanner
	}
	switch into.Interface().(type) {
	case time.Time:
		return into.Addr().Interface()
	case *time.Time:
		return &NullTimeScanner{inner: &sql.NullTime{}, val: into}
	}
	switch into.Kind() {
	case reflect.Struct, reflect.Map, reflect.Slice, reflect.Array, reflect.Interface, reflect.Pointer:
		return &ValueScanner{Dest: into}
	case reflect.Bool:
		return &BoolScanner{Dest: into}
	case reflect.String:
		return &StringScanner{Dest: into}
	default:
		return into.Addr().Interface()
	}
}

func (h *StructHelper) FieldMap(v reflect.Value, withinit bool) map[string]reflect.Value {
	for v.Kind() == reflect.Pointer {
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return nil
	}
	t := v.Type()
	ret := map[string]reflect.Value{}
	for i := 0; i < v.NumField(); i++ {
		structfield, fieldvalues := t.Field(i), v.Field(i)
		if fieldvalues.Kind() == reflect.Pointer && fieldvalues.IsNil() && withinit {
			fieldvalues.Set(reflect.New(structfield.Type).Elem())
		}
		isEmbedded, isIgnore, filedName := structFieldInfo(structfield, fieldvalues)
		if !withinit && isIgnore {
			continue
		}
		if isEmbedded {
			maps.Copy(ret, h.FieldMap(fieldvalues, withinit))
			continue
		}
		if h.NameFunc != nil {
			filedName = h.NameFunc(filedName)
		}
		if filedName == "" {
			continue
		}
		ret[filedName] = fieldvalues
	}
	return ret
}

func structFieldInfo(structField reflect.StructField, value reflect.Value) (bool, bool, string) {
	isEmbedded, isIgnored, fieldName := structField.Anonymous, false, structField.Name
	// json
	if jsonTag := structField.Tag.Get("json"); jsonTag != "" {
		opts := strings.Split(jsonTag, ",")
		switch val := opts[0]; val {
		case "-":
			isIgnored = true
		case "":
		default:
			fieldName = val
			isEmbedded = false // if field is embedded,but json tag has name,then it is not embedded
		}
		for _, opt := range opts[1:] {
			switch opt {
			case "omitempty":
				if value.IsValid() && value.IsZero() {
					isIgnored = true
				}
			case "inline":
				isEmbedded = true
			}
		}
	}
	return isEmbedded, isIgnored, fieldName
}
