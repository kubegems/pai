package api

import (
	"context"
	"encoding/json"
	"reflect"
	"regexp"
	"strings"

	"github.com/emicklei/go-restful/v3"
	"github.com/go-playground/locales/en"
	"github.com/go-playground/locales/zh"
	httpext "github.com/go-playground/pkg/v5/net/http"
	ut "github.com/go-playground/universal-translator"
	"github.com/go-playground/validator/v10"
	transzh "github.com/go-playground/validator/v10/translations/zh"
)

var (
	validateIns *validator.Validate
	utrans      *ut.UniversalTranslator
	// 验证是否是合法的磁盘空间大小格式 仅支持 1-9999 开头 以 Mi,Gi,Ti结尾的格式
	disksizeReg = regexp.MustCompile(`^[1-9]{1}[0-9]{0,3}Mi|Gi|Ti$`)
)

func init() {
	validateIns = validator.New()
	entrans := en.New()
	zhtrans := zh.New()
	utrans = ut.New(zhtrans, entrans)
	validateIns.RegisterTagNameFunc(func(fld reflect.StructField) string {
		name := strings.SplitN(fld.Tag.Get("json"), ",", 2)[0]
		if name == "-" {
			return ""
		}
		return name
	})

	zhtranslator, _ := utrans.GetTranslator("zh")
	transzh.RegisterDefaultTranslations(validateIns, zhtranslator)

	entranslator, _ := utrans.GetTranslator("en")
	transzh.RegisterDefaultTranslations(validateIns, entranslator)

	// cunstom validate and cunstom translations here
	validateIns.RegisterValidation("disksize", ValidateDiskSize)
	validateIns.RegisterTranslation("disksize", entranslator,
		func(ut ut.Translator) error {
			return ut.Add("disksize", "{0} format is invalid", false)
		},
		func(ut ut.Translator, fe validator.FieldError) string {
			fld, _ := ut.T(fe.Field())
			t, err := ut.T(fe.Tag(), fld)
			if err != nil {
				return fe.(error).Error()
			}
			return t
		},
	)
	validateIns.RegisterTranslation("disksize", zhtranslator,
		func(ut ut.Translator) error {
			return ut.Add("disksize", "{0} 格式错误, 仅支持 1-9999 开头 以 Mi,Gi,Ti结尾的格式", false)
		},
		func(ut ut.Translator, fe validator.FieldError) string {
			fld, _ := ut.T(fe.Field())
			t, err := ut.T(fe.Tag(), fld)
			if err != nil {
				return fe.(error).Error()
			}
			return t
		},
	)
}

func validateCtx(ctx context.Context, v any) error {
	return validateIns.StructCtx(ctx, v)
}

func validate(v any) error {
	return validateIns.Struct(v)
}

func ReadEntityWithValidate(req *restful.Request, v any) error {
	if e := req.ReadEntity(v); e != nil {
		return e
	}
	if e := validate(v); e != nil {
		return TranslateErrors(req, e)
	}
	return nil
}

func ReadEntityWithValidateCtx(req *restful.Request, v any) error {
	if e := req.ReadEntity(v); e != nil {
		return e
	}
	if e := validateCtx(req.Request.Context(), v); e != nil {
		return TranslateErrors(req, e)
	}
	return nil
}

type FieldsError map[string]string

func (fe FieldsError) Error() string {
	dt, _ := json.Marshal(fe)
	return string(dt)
}

func TranslateErrors(req *restful.Request, err error) error {
	if err == nil {
		return nil
	}
	errs, ok := err.(validator.ValidationErrors)
	if !ok {
		return nil
	}
	if len(errs) == 0 {
		return nil
	}
	ret := FieldsError{}
	translator, _ := utrans.FindTranslator(httpext.AcceptedLanguages(req.Request)...)
	for _, e := range errs {
		ret[e.Field()] = e.Translate(translator)
	}
	return ret
}

func ValidateDiskSize(fl validator.FieldLevel) bool {
	return disksizeReg.MatchString(fl.Field().String())
}
