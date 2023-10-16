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

package pai

import (
	"golang.org/x/exp/maps"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// GroupName is the group name used in this package
const GroupName = "pai.kubegems.io"

const (
	LabelFeatureCPUModelName         = "feature.node.pai.kubegems.io/cpu-model.name"
	AnnotationFeatureCPUModelNameRaw = "feature.node.pai.kubegems.io/cpu-model.raw-name"

	LabelStorageSetKind          = "pai.kubegems.io/storageset-kind"
	LabelStorageSetKindDataSet   = "dataset"
	LabelStorageSetKindModelSet  = "modelset"
	LabelStorageSetKindOutput    = "output"
	LabelStorageSetKindWorkspace = "workspace"
	LabelStorageSetKindCodeSet   = "codeset"

	LabelTenant           = "pai.kubegems.io/tenant"
	LabelStorageSetsource = "pai.kubegems.io/storageset-source"
	LabelJobName          = "pai.kubegems.io/job-name"
	LabelRoleName         = "pai.kubegems.io/role-name"
	LabelGeneration       = "pai.kubegems.io/generation"
	LabelShared           = "pai.kubegems.io/shared"
	LabelNodeRole         = "pai.kubegems.io/node-role"
	LabelJobKind          = "pai.kubegems.io/job-kind"
	LabelMountSource      = "pai.kubegems.io/mount-source"
	LabelEnabled          = "pai.kubegems.io/enabled"

	LabelNodeRoleCompute = "pai.kubegems.io/node-role.compute"
	LabelNodeRoleStorage = "pai.kubegems.io/node-role.storage"
	LabelNodeRoleManager = "pai.kubegems.io/node-role.manager"
	LabelNodeRoleApp     = "pai.kubegems.io/node-role.app"

	NodeRoleCompute    = "compute"
	NodeRoleController = "controller"

	AnnotationCreator      = "pai.kubegems.io/creator"
	AnnotationSKUName      = "pai.kubegems.io/sku-name" // sku name
	AnnotationDescription  = "pai.kubegems.io/description"
	AnnotationOriginalName = "pai.kubegems.io/original-name"
	AnnotationUpdateTime   = "pai.kubegems.io/update-time" // last update time
	AnnotationProductName  = "pai.kubegems.io/product-name"
	AnnotationSkuConfig    = "pai.kubegems.io/sku-config"

	AnnotationNetworkAttachmentName = "k8s.v1.cni.cncf.io/networks"

	// is virtual tenant which is not create related resources
	AnnotationTenanIsVirtual = "tenant.pai.kubegems.io/is-virtual"

	// image auth annotation is used to store image auth info
	// the value is a base64 encoded basic auth string
	// eg.  echo -n "username:password" | base64
	AnnotationImageAuth = "pai.kubegems.io/image-auth"

	JobKindModeling  = "modeling" // modeling
	JobKindTraining  = "training" // job
	JobKindInference = "inference"
)

func MergeLabelsAnnotations(obj client.Object, labels, annotations map[string]string) {
	obj.SetLabels(MergeMap(obj.GetLabels(), labels))
	obj.SetAnnotations(MergeMap(obj.GetAnnotations(), annotations))
}

func MergeMap[M ~map[K]V, K comparable, V any](dest, src M) M {
	if len(src) == 0 {
		return dest
	}
	if dest == nil {
		dest = make(M)
	}
	maps.Copy(dest, src)
	return dest
}

func InjectArray[T any](dest *[]T, v T, keyFunc func(any) string) {
	for _, d := range *dest {
		if keyFunc(d) == keyFunc(v) {
			return
		}
	}
	*dest = append(*dest, v)
}

func MergeArray[T any](dest, src *[]T, keyFunc func(any) string) {
	for _, v := range *src {
		InjectArray(dest, v, keyFunc)
	}
}
