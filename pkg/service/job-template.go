package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"text/template"

	"github.com/Masterminds/sprig/v3"
	"github.com/go-openapi/spec"
	"github.com/go-openapi/strfmt"
	"github.com/go-openapi/validate"
	"kubegems.io/pai/pkg/apis/pai"
	paiv1beta1 "kubegems.io/pai/pkg/apis/pai/v1beta1"
	"sigs.k8s.io/yaml"
)

type JobTemplate struct {
	Base   `json:",inline"`
	Kind   string `json:"kind,omitempty"`
	Config Config `json:"config,omitempty"`
}

type Config struct {
	Image    string      `json:"image,omitempty"`
	Schema   spec.Schema `json:"schema,omitempty"`
	Template string      `json:"template,omitempty"`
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
	Release TemplateRelease
	Values  map[string]any
}

type TemplateRelease struct {
	Name         string
	Tenant       string
	Kind         string
	Region       string
	TemplateName string
}

func (m *CoreService) CreateTemplateJob(ctx context.Context, region string, obj *TemplateJob) error {
	job, err := m.completeTemplateJob(ctx, region, obj)
	if err != nil {
		return err
	}
	return m.ApplyJob(ctx, region, obj.Tenant, job, false)
}

func (m *CoreService) UpdateTemplateJob(ctx context.Context, region string, obj *TemplateJob) error {
	job, err := m.completeTemplateJob(ctx, region, obj)
	if err != nil {
		return err
	}
	return m.ApplyJob(ctx, region, obj.Tenant, job, true)
}

// templateJobFromJob
func (m *CoreService) TemplateJobFromJob(job *Job) TemplateJob {
	return TemplateJob{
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
			Name:         obj.Name,
			Tenant:       obj.Tenant,
			Kind:         templatekind,
			Region:       region,
			TemplateName: templatename,
		},
		Values: values,
	}
	job, err := TemplateJobValuesToJob(ctx, template, renderValues)
	if err != nil {
		return nil, fmt.Errorf("render job from template %s error: %w", template.Name, err)
	}
	return job, nil
}

func TemplateJobValuesToJob(ctx context.Context, template *JobTemplate, values TemplateJobValues) (*Job, error) {
	renderdJob := &Job{}
	if template.Config.Template == "" {
		return nil, errors.New("template is empty")
	}
	// validate values
	if err := ValidateSchema(ctx, &template.Config.Schema, values); err != nil {
		return nil, fmt.Errorf("validate values error: %w", err)
	}
	// use online template
	rendered, err := RunGoTemplate(ctx, template.Config.Template, values)
	if err != nil {
		return nil, err
	}
	if err := yaml.Unmarshal([]byte(rendered), renderdJob); err != nil {
		return nil, err
	}
	// correct some fields
	renderdJob.Name = values.Release.Name
	renderdJob.Region, renderdJob.Tenant = values.Release.Region, values.Release.Tenant
	renderdJob.Config.Kind = values.Release.Kind
	if renderdJob.Labels == nil {
		renderdJob.Labels = map[string]string{}
	}
	renderdJob.Labels[pai.LabelJobTemplateName] = values.Release.TemplateName
	if renderdJob.Annotations == nil {
		renderdJob.Annotations = map[string]string{}
	}
	renderdJob.Annotations[pai.AnnotationJobTemplateValues] = func() string {
		b, _ := json.Marshal(values.Values)
		return string(b)
	}()
	return renderdJob, nil
}

func ValidateSchema(ctx context.Context, schema *spec.Schema, values any) error {
	return validate.AgainstSchema(schema, values, strfmt.Default)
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
