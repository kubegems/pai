package api

import metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

type Base struct {
	Name       string      `json:"name"`
	Creator    string      `json:"creator"`
	CreateTime metav1.Time `json:"createTime"`
	UpdateTime metav1.Time `json:"updateTime"`
}
