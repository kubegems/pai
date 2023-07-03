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

package controller

import (
	"math/rand"

	"k8s.io/apimachinery/pkg/api/resource"
	"kubegems.io/pai/pkg/apis/pai"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const TRUE = "true"

func IsShared(obj client.Object) bool {
	labels := obj.GetLabels()
	return labels != nil && labels[pai.LabelShared] == TRUE
}

func SetShared(obj client.Object) {
	labels := obj.GetLabels()
	if labels == nil {
		labels = map[string]string{}
	}
	labels[pai.LabelShared] = TRUE
	obj.SetLabels(labels)
}

// chars: 0-9a-z
const letters = "0123456789abcdefghijklmnopqrstuvwxyz"

func IngressHost(prefix, _, host string) string {
	name := randString(6)
	if prefix == "" {
		return name + "." + host
	}
	return string(prefix) + "-" + name + "." + host
}

func tryKeysDef(def string, m map[string]string, keys ...string) string {
	if try := tryKeys(m, keys...); try == "" {
		return def
	} else {
		return try
	}
}

func tryKeys(m map[string]string, keys ...string) string {
	if m == nil {
		return ""
	}
	for _, key := range keys {
		if val, ok := m[key]; ok {
			return val
		}
	}
	return ""
}

func randString(n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = letters[rand.Intn(len(letters))]
	}
	return string(b)
}

func GetCapacityDef(m map[string]string, def resource.Quantity) resource.Quantity {
	if m == nil {
		return def
	}
	str, ok := m["capacity"]
	if !ok {
		return def
	}
	quantity, err := resource.ParseQuantity(str)
	if err != nil {
		return def
	}
	return quantity
}

func getJsonPath(kvs any, pathes ...string) string {
	ret := kvs
	for _, k := range pathes {
		kvs, ok := ret.(map[string]any)
		if !ok {
			return ""
		}
		if v, ok := kvs[k]; ok {
			ret = v
		}
	}
	if ret == nil {
		return ""
	}
	str, _ := ret.(string)
	return str
}

func setPath[T comparable](into map[string]any, val T, path ...string) T {
	return setPathOverride(into, val, true, path...)
}

func setPathOverride[T comparable](into map[string]any, val T, override bool, path ...string) T {
	emptyval := *new(T)
	for i, k := range path {
		// last key
		if i == len(path)-1 {
			if exists, ok := into[k]; !ok || exists == emptyval || override {
				into[k] = val
				return val
			} else {
				str, _ := exists.(T)
				return str
			}
		}
		if _, ok := into[k]; !ok {
			into[k] = map[string]any{}
		}
		exists, ok := into[k].(map[string]any)
		if !ok {
			return emptyval
		}
		into = exists
	}
	return emptyval
}

func setPathIfEmpty[T comparable](into map[string]any, val T, path ...string) T {
	return setPathOverride(into, val, false, path...)
}
