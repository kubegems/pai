package api

import (
	"github.com/emicklei/go-restful/v3"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
)

// SKU 为平台预设的资源单元
type SKU struct {
	Base        `json:",inline"`
	Resources   corev1.ResourceList `json:"resources" validate:"required"`
	FLOPS       resource.Quantity   `json:"flops"`
	Price       float32             `json:"price" validate:"required,gt=0"` // unit price per hour
	Accelerator string              `json:"accelerator"`
}

func (a *API) ListRegionSKUs(req *restful.Request, resp *restful.Response) {
	region := req.PathParameter("region")
	_ = region
}

func (a *API) CreateRegionSKU(req *restful.Request, resp *restful.Response) {
	region := req.PathParameter("region")
	_ = region
}

func (a *API) GetRegionSKU(req *restful.Request, resp *restful.Response) {
	region, sku := req.PathParameter("region"), req.PathParameter("sku")
	_, _ = region, sku
}

func (a *API) DeleteRegionSKU(req *restful.Request, resp *restful.Response) {
	region, sku := req.PathParameter("region"), req.PathParameter("sku")
	_, _ = region, sku
}

func (a *API) UpdateRegionSKU(req *restful.Request, resp *restful.Response) {
	region, sku := req.PathParameter("region"), req.PathParameter("sku")
	_, _ = region, sku
}
