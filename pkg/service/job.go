package service

import "context"

type Job struct {
	Base   `json:",inline"`
	Region string    `json:"region"`
	Tenant string    `json:"tenant"`
	Type   string    `json:"type"` // notebook or job
	Config JobConfig `json:"config"`
}

type JobConfig struct {
	Roles []JobRole `json:"roles,omitempty"`
}

type JobRole struct {
	Name         string            `json:"name,omitempty"`
	Image        string            `json:"image,omitempty"`
	SKU          map[string]string `json:"sku,omitempty"`
	Command      []string          `json:"command,omitempty"`
	NodeSelector map[string]string `json:"nodeSelector,omitempty"`
	DataSets     []DataSet         `json:"datasets,omitempty"`
}

type DataSet struct {
	Kind       string `json:"kind,omitempty"`       // 数据卷类型， 输入/输出/code
	Name       string `json:"name,omitempty"`       // 数据卷名字
	TargetPath string `json:"targetPath,omitempty"` // 挂载路径
}

func (m *CoreService) ListJobs(ctx context.Context, region string, tenant string, jobtype string) ([]Job, error) {
	list := []Job{}

	s := m.onRT(region, tenant)
	if jobtype != "" {
		s = s.On(CondEqual("type", jobtype))
	}
	if err := s.List(ctx, &list); err != nil {
		return nil, err
	}
	return list, nil
}

func (m *CoreService) CreateJob(ctx context.Context, region string, tenant string, job *Job) error {
	job.Region = region
	job.Tenant = tenant
	return applyStorage(ctx, m.onRT(region, tenant), job.Name, job)
}

func (m *CoreService) GetJob(ctx context.Context, region string, tenant string, name string) (*Job, error) {
	job := &Job{}
	if err := m.onRT(region, tenant).Get(ctx, name, job); err != nil {
		return nil, err
	}
	return job, nil
}

func (m *CoreService) DeleteJob(ctx context.Context, region string, tenant string, name string) error {
	return m.onRT(region, tenant).Delete(ctx, name, &Job{})
}
