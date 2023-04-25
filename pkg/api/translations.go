package api

import (
	ut "github.com/go-playground/universal-translator"
	"github.com/go-playground/validator/v10"
)

const (
	customValidateTagDiskSize = "disksize"

	placeHolderNoPermAccessTenant = "You do not have permission to access this tenant"
	placeHolderName               = "name"
	placeHolderCapacity           = "capacity"
)

var translationTable = map[string]string{
	placeHolderNoPermAccessTenant: "你没有权限访问这个租户",
	placeHolderName:               "名字",
	placeHolderCapacity:           "容量",
}

func RegisterCustomTranslations(zhtranslator, entranslator ut.Translator) {
	for key, value := range translationTable {
		entranslator.Add(key, key, false)
		zhtranslator.Add(key, value, false)
	}
}

func RegisterCustomTags(zhtranslator, entranslator ut.Translator) {

	// 字段的翻译方法
	fieldtranslationFn := func(ut ut.Translator, fe validator.FieldError) string {
		fld, _ := ut.T(fe.Field())
		t, err := ut.T(fe.Tag(), fld)
		if err != nil {
			return fe.(error).Error()
		}
		return t
	}

	validateIns.RegisterTranslation(customValidateTagDiskSize, entranslator,
		func(ut ut.Translator) error {
			return ut.Add(customValidateTagDiskSize, "{0} format is invalid, only formats starting with 1-9999 and ending with Mi, Gi, Ti are supported", false)
		},
		fieldtranslationFn,
	)
	validateIns.RegisterTranslation(customValidateTagDiskSize, zhtranslator,
		func(ut ut.Translator) error {
			return ut.Add(customValidateTagDiskSize, "{0} 格式错误, 仅支持 1-9999 开头 以 Mi,Gi,Ti结尾的格式", false)
		},
		fieldtranslationFn,
	)

}
