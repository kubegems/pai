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

package api

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"regexp"
	"strings"

	"github.com/go-playground/locales/en"
	"github.com/go-playground/locales/zh"
	httpext "github.com/go-playground/pkg/v5/net/http"
	ut "github.com/go-playground/universal-translator"
	"github.com/go-playground/validator/v10"
	transzh "github.com/go-playground/validator/v10/translations/zh"
	"kubegems.io/library/rest/request"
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

	// 注册自定义的validate tag
	RegisterCustomValidation(validateIns)

	// 注册自定义过的tag翻译
	RegisterCustomTags(zhtranslator, entranslator)

	// 注册的翻译
	RegisterCustomTranslations(zhtranslator, entranslator)
}

func Validate(ctx context.Context, v any) error {
	return validateIns.StructCtx(ctx, v)
}

func ReadEntityWithValidateCtx(req *http.Request, v any) error {
	if e := request.Body(req, v); e != nil {
		return e
	}
	if e := validateIns.StructCtx(req.Context(), v); e != nil {
		return TranslateErrors(req, e)
	}
	return nil
}

type FieldsError map[string]string

func (fe FieldsError) Error() string {
	dt, _ := json.Marshal(fe)
	return string(dt)
}

func TranslateErrors(req *http.Request, err error) error {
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
	translator, _ := utrans.FindTranslator(httpext.AcceptedLanguages(req)...)
	for _, e := range errs {
		ret[e.Field()] = e.Translate(translator)
	}
	return ret
}

func RegisterCustomValidation(v *validator.Validate) {
	v.RegisterValidation("disksize", func(fl validator.FieldLevel) bool {
		return disksizeReg.MatchString(fl.Field().String())
	})
}
