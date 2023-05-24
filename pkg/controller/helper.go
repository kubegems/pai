package controller

import (
	"math/rand"
	"strings"

	"k8s.io/apimachinery/pkg/api/resource"
)

// chars: 0-9a-z
const letters = "0123456789abcdefghijklmnopqrstuvwxyz"

// RandString returns a random host from the given size.
func RandString(size int) string {
	b := make([]byte, size)
	for i := range b {
		b[i] = letters[rand.Intn(len(letters))]
	}
	return string(b)
}

func IngressHost(kind IngressKind, name string, host string) string {
	name = RandString(6)
	return string(kind) + "-" + name + "." + host
}

func SplitHostPort(host string) (string, string) {
	if i := strings.LastIndex(host, ":"); i != -1 {
		return host[:i], host[i+1:]
	}
	return host, ""
}

func JoinHostPort(host, port string) string {
	if port != "" {
		host += ":" + port
	}
	return host
}

func tryKeysDef(def string, m map[string]string, keys ...string) string {
	for _, key := range keys {
		if val, ok := m[key]; ok {
			return val
		}
	}
	return def
}

func tryKeys(m map[string]string, keys ...string) string {
	for _, key := range keys {
		if val, ok := m[key]; ok {
			return val
		}
	}
	return ""
}

func randString(n int) string {
	letters := []rune("abcdefghijklmnopqrstuvwxyz0123456789")
	b := make([]rune, n)
	for i := range b {
		b[i] = letters[rand.Intn(len(letters))] //nolint:gosec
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

func getMapString(m map[string]string, key string) string {
	if m == nil {
		return ""
	}
	return m[key]
}

func getkey(kvs any, keys ...string) string {
	ret := kvs
	for _, k := range keys {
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

func setKeyIfEmpty(into map[string]any, val string, path ...string) string {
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
