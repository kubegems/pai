package controller

import (
	"math/rand"
	"strings"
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
