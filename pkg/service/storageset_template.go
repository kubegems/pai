package service

type StorageSetTemplate struct {
	Base        `json:",inline"`
	Kind        StorageSetKind           `json:"kind"`
	Source      string                   `json:"source"`
	Downloaders Downloaders              `json:"downloaders"`
	Config      StorageSetTemplateConfig `json:"config"`
	Public      bool                     `json:"public"`
	IsSystem    bool                     `json:"isSystem"`
}

type StorageSetTemplateConfig map[string]any
