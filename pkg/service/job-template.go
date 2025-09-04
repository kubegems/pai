// Copyright 2025 The Kubegems Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"text/template"

	"github.com/Masterminds/sprig/v3"
	"kubegems.io/pai/pkg/apis/pai"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	"kubegems.io/pai/pkg/controller"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/yaml"
	"xiaoshiai.cn/common/openapi"
)

type JobTemplate struct {
	Base   `json:",inline"`
	Kind   string `json:"kind"`
	Config Config `json:"config"`
}

type Config struct {
	Image              string         `json:"image"`
	Schema             openapi.Schema `json:"schema"`
	Template           string         `json:"template"`
	EvaluationTemplate string         `json:"evaluationTemplate"`
}

func (m *CoreService) UpdateJobTemplate(ctx context.Context, obj *JobTemplate) error {
	if obj.Kind == "" {
		return errors.New("kind is required")
	}
	return m.s.On(CondEqual("kind", obj.Kind)).Update(ctx, obj)
}

func (m *CoreService) CreateJobTemplate(ctx context.Context, obj *JobTemplate) error {
	if obj.Kind == "" {
		return errors.New("kind is required")
	}
	return m.s.On(CondEqual("kind", obj.Kind)).Create(ctx, obj)
}

func (m *CoreService) GetJobTemplate(ctx context.Context, kind, name string) (*JobTemplate, error) {
	obj := &JobTemplate{}
	if err := m.s.On(CondEqual("kind", kind)).Get(ctx, name, obj); err != nil {
		return nil, err
	}
	return obj, nil
}

type TemplateJob struct {
	Base         `json:",inline"`
	Kind         string          `json:"kind"`
	Tenant       string          `json:"tenant"`
	TemplateName string          `json:"templateName"`
	Values       map[string]any  `json:"values"`
	Raw          *paiv1beta1.Job `json:"raw"`
	Status       JobStatus       `json:"status"`
}

type TemplateJobValues struct {
	Release  TemplateRelease
	Template JobTemplate
	Values   map[string]any
	From     *Job
}

type TemplateRelease struct {
	Name        string
	DisplayName string
	Tenant      string
	Kind        string
	Region      string
}

func (m *CoreService) CreateTemplateJob(ctx context.Context, region string, obj *TemplateJob) error {
	job, err := m.completeTemplateJob(ctx, region, obj)
	if err != nil {
		return err
	}
	return m.CreateJob(ctx, region, obj.Tenant, job, CreateJobOptions{})
}

func (m *CoreService) UpdateTemplateJob(ctx context.Context, region string, obj *TemplateJob) error {
	job, err := m.completeTemplateJob(ctx, region, obj)
	if err != nil {
		return err
	}
	return m.UpdateJob(ctx, region, obj.Tenant, job, CreateJobOptions{})
}

func (m *CoreService) GetTemplateJob(ctx context.Context,
	region string, tenant string, name string,
) (*TemplateJob, error) {
	job, err := m.GetJob(ctx, region, tenant, name)
	if err != nil {
		return nil, err
	}
	return m.TemplateJobFromJob(job), nil
}

// templateJobFromJob
func (m *CoreService) TemplateJobFromJob(job *Job) *TemplateJob {
	return &TemplateJob{
		Base:   job.Base,
		Kind:   job.Config.Kind,
		Tenant: job.Tenant,
		TemplateName: func() string {
			labels := job.Labels
			if labels != nil {
				if v, ok := labels[pai.LabelJobTemplateName]; ok {
					return v
				}
			}
			return ""
		}(),
		Values: func() map[string]any {
			annotaions := job.Annotations
			if annotaions != nil {
				if v, ok := annotaions[pai.AnnotationJobTemplateValues]; ok {
					var values map[string]any
					if err := json.Unmarshal([]byte(v), &values); err != nil {
						return nil
					}
					return values
				}
			}
			return nil
		}(),
		Raw:    job.Raw,
		Status: job.Status,
	}
}

func (m *CoreService) completeTemplateJob(ctx context.Context, region string, obj *TemplateJob) (*Job, error) {
	templatekind, templatename := obj.Kind, obj.TemplateName
	template, err := m.GetJobTemplate(ctx, templatekind, templatename)
	if err != nil {
		return nil, err
	}
	// render a job from template
	values := obj.Values
	if values == nil {
		values = make(map[string]any)
	}
	renderValues := TemplateJobValues{
		Release: TemplateRelease{
			Name:        obj.Name,
			DisplayName: obj.DisplayName,
			Tenant:      obj.Tenant,
			Kind:        templatekind,
			Region:      region,
		},
		Template: *template,
		Values:   values,
	}
	// validate values
	if err := ValidateSchema(ctx, &template.Config.Schema, values); err != nil {
		return nil, fmt.Errorf("validate values error: %w", err)
	}
	job, err := TemplateJobValuesToJob(ctx, template.Config.Template, renderValues)
	if err != nil {
		return nil, fmt.Errorf("render job from template %s error: %w", template.Name, err)
	}
	job.Creator = obj.Creator
	return job, nil
}

func TemplateJobValuesToJob(ctx context.Context, template string, values TemplateJobValues) (*Job, error) {
	renderdJob := &Job{}
	if template == "" {
		return nil, errors.New("template is empty")
	}
	originalValues := deepCopyMap(values.Values)

	// use online template
	rendered, err := RunGoTemplate(ctx, template, values)
	if err != nil {
		return nil, err
	}
	if err := yaml.Unmarshal([]byte(rendered), renderdJob); err != nil {
		return nil, err
	}
	// correct some fields
	renderdJob.Name = values.Release.Name
	if renderdJob.DisplayName == "" {
		renderdJob.DisplayName = values.Release.DisplayName
	}
	renderdJob.Region, renderdJob.Tenant = values.Release.Region, values.Release.Tenant
	renderdJob.Config.Kind = values.Release.Kind
	if renderdJob.Labels == nil {
		renderdJob.Labels = map[string]string{}
	}
	renderdJob.Labels[pai.LabelJobTemplateName] = values.Template.Name
	if renderdJob.Annotations == nil {
		renderdJob.Annotations = map[string]string{}
	}
	renderdJob.Annotations[pai.AnnotationJobTemplateValues] = func() string {
		b, _ := json.Marshal(originalValues)
		return string(b)
	}()
	return renderdJob, nil
}

func evaluationNameOfJob(job *Job) string {
	return fmt.Sprintf("%s-evaluation", job.Name)
}

func (m *CoreService) CreateTemplateJobEvaluation(ctx context.Context, region string, job *Job) (*Job, error) {
	tpljob := m.TemplateJobFromJob(job)

	template, err := m.GetJobTemplate(ctx, tpljob.Kind, tpljob.TemplateName)
	if err != nil {
		return nil, err
	}
	evaluationName := evaluationNameOfJob(job)
	values := TemplateJobValues{
		Values: tpljob.Values,
		Release: TemplateRelease{
			Name:   evaluationName,
			Tenant: tpljob.Tenant,
			Kind:   tpljob.Kind,
			Region: region,
		},
		Template: *template,
		From:     job,
	}
	evaljob, err := TemplateJobValuesToJob(ctx, template.Config.EvaluationTemplate, values)
	if err != nil {
		return nil, err
	}
	evaljob.Config.Kind = "evaluation"
	evaljob.Creator = job.Creator

	beforeupdate := func(ctx context.Context, evjob *paiv1beta1.Job) error {
		return controllerutil.SetControllerReference(job.Raw, evjob, controller.GetScheme())
	}
	opt := CreateJobOptions{PreCreateCallback: beforeupdate}
	if err := m.CreateJob(ctx, region, tpljob.Tenant, evaljob, opt); err != nil {
		return nil, err
	}
	return evaljob, nil
}

func (m *CoreService) GetTemplateJobEvaluation(ctx context.Context, region string, obj *Job) (*Job, error) {
	evaluationName := evaluationNameOfJob(obj)
	return m.GetJob(ctx, region, obj.Tenant, evaluationName)
}

func (m *CoreService) DeleteTemplateJobEvaluation(ctx context.Context, region string, obj *Job) error {
	evaluationName := evaluationNameOfJob(obj)
	return m.DeleteJob(ctx, region, obj.Tenant, evaluationName, DeleteJobOptions{
		SkipDeletOutPut: true,
	})
}

func ValidateSchema(ctx context.Context, schema *openapi.Schema, values any) error {
	return openapi.ValidateSchema(schema, values)
}

func RunGoTemplate(_ context.Context, tmpl string, data interface{}) (string, error) {
	t := template.New("gotpl")
	t.Funcs(goTemplateFuncMap())
	if _, err := t.Parse(tmpl); err != nil {
		return "", err
	}
	var buf strings.Builder
	if err := t.Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func goTemplateFuncMap() template.FuncMap {
	f := sprig.TxtFuncMap()
	delete(f, "env")
	delete(f, "expandenv")
	f["toYaml"] = func(v interface{}) string {
		data, err := yaml.Marshal(v)
		if err != nil {
			return err.Error()
		}
		return strings.TrimSuffix(string(data), "\n")
	}
	f["fromYaml"] = func(str string) map[string]interface{} {
		m := map[string]interface{}{}
		if err := yaml.Unmarshal([]byte(str), &m); err != nil {
			m["Error"] = err.Error()
		}
		return m
	}
	f["toJson"] = func(v interface{}) string {
		data, err := json.Marshal(v)
		if err != nil {
			return err.Error()
		}
		return string(data)
	}
	f["fromJson"] = func(str string) map[string]interface{} {
		m := map[string]interface{}{}
		if err := json.Unmarshal([]byte(str), &m); err != nil {
			m["Error"] = err.Error()
		}
		return m
	}
	return f
}

func deepCopyMap(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	ret := map[string]any{}
	for k, v := range m {
		switch v := v.(type) {
		case map[string]any:
			ret[k] = deepCopyMap(v)
		default:
			ret[k] = v
		}
	}
	return ret
}
