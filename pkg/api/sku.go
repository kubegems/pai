package api

import (
	"github.com/emicklei/go-restful/v3"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
)

// Stock keeping unit
type SKU struct {
	Base      `json:",inline"`
	Resources corev1.ResourceList `json:"resources"`
	FLOPS     resource.Quantity   `json:"flops"`
	Price     uint64              `json:"price"` // unit price per hour
}

func (a *API) ListRegionSKUs(req *restful.Request, resp *restful.Response) {}

func (a *API) CreateRegionSKU(req *restful.Request, resp *restful.Response) {}

func (a *API) GetRegionSKU(req *restful.Request, resp *restful.Response) {}

func (a *API) DeleteRegionSKU(req *restful.Request, resp *restful.Response) {}

func (a *API) UpdateRegionSKU(req *restful.Request, resp *restful.Response) {}
