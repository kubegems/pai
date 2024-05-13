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
	Kind         string         `json:"kind"`
	Tenant       string         `json:"tenant"`
	TemplateName string         `json:"templateName"`
	Values       map[string]any `json:"values"`
}

type TemplateJobValues struct {
	Release TemplateRelease
	Values  map[string]any
}

type TemplateRelease struct {
	Name   string
	Tenant string
	Kind   string
	Region string
}

func (m *CoreService) CreateTemplateJob(ctx context.Context, region string, obj *TemplateJob) error {
	templatekind, templatename := obj.Kind, obj.TemplateName
	template, err := m.GetJobTemplate(ctx, templatekind, templatename)
	if err != nil {
		return err
	}
	// render a job from template
	values := obj.Values
	if values == nil {
		values = make(map[string]any)
	}
	renderValues := TemplateJobValues{
		Release: TemplateRelease{
			Name:   obj.Name,
			Tenant: obj.Tenant,
			Kind:   templatekind,
			Region: region,
		},
		Values: values,
	}
	job, err := TemplateJobValuesToJob(ctx, template, renderValues)
	if err != nil {
		return fmt.Errorf("render job from template %s error: %w", template.Name, err)
	}
	return m.ApplyJob(ctx, region, obj.Tenant, job, false)
}

func TemplateJobValuesToJob(ctx context.Context, template *JobTemplate, values TemplateJobValues) (*Job, error) {
	renderdJob := &Job{}
	if template.Config.Template == "" {
		return nil, errors.New("template is empty")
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
	return renderdJob, nil
}

func (m *CoreService) UpdateTemplateJob(ctx context.Context, region string, obj *TemplateJob) error {
	return nil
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
