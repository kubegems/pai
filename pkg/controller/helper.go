package controller

import (
	"math/rand"

	"k8s.io/apimachinery/pkg/api/resource"
)

// chars: 0-9a-z
const letters = "0123456789abcdefghijklmnopqrstuvwxyz"

func IngressHost(kind IngressKind, name string, host string) string {
	name = randString(6)
	return string(kind) + "-" + name + "." + host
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

func setPathIfEmpty(into map[string]any, val string, path ...string) string {
	for i, k := range path {
		// last key
		if i == len(path)-1 {
			if exists, ok := into[k]; !ok || exists == "" {
				into[k] = val
				return val
			} else {
				str, _ := exists.(string)
				return str
			}
		}
		if _, ok := into[k]; !ok {
			into[k] = map[string]any{}
		}
		exists, ok := into[k].(map[string]any)
		if !ok {
			return ""
		}
		into = exists
	}
	return ""
}
