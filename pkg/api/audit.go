package api

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"gorm.io/datatypes"
	"kubegems.io/kubegems/pkg/utils/auth"
	"kubegems.io/pai/pkg/storage"
)

func NewStorageAuditSink(ctx context.Context, s storage.Storage) auth.AuditSink {
	return &StorageAuditSink{s: s, ctx: ctx}
}

type ReformatedAuditLog struct {
	Username      string                  `json:"username,omitempty"`
	Action        string                  `json:"action,omitempty"`
	Tenant        string                  `json:"tenant,omitempty"`
	Region        string                  `json:"region,omitempty"`
	Resource      string                  `json:"resource,omitempty"`
	ResourceName  string                  `json:"resourceName,omitempty"`
	OperationTime time.Time               `json:"operationTime,omitempty"`
	Latency       int64                   `json:"latency,omitempty"` // ms
	Request       auth.AuditRequest       `json:"request,omitempty"`
	Response      auth.AuditResponse      `json:"response,omitempty"`
	StatusCode    int                     `json:"statusCode,omitempty"`
	Metadata      auth.AuditExtraMetadata `json:"metadata,omitempty"`
	CreatedAt     time.Time               `json:"createdAt,omitempty"`
}

func (r ReformatedAuditLog) TableName() string {
	return "audit_logs"
}

type StorageAuditSink struct {
	s   storage.Storage
	ctx context.Context // nolint: containedctx
}

func (g *StorageAuditSink) Save(log *auth.AuditLog) error {
	tenent, region := "", ""
	for _, parent := range log.Parents {
		switch parent.Resource {
		case "tenants":
			if tenent == "" {
				tenent = parent.Name
			}
		case "regions":
			if region == "" {
				region = parent.Name
			}
		}
	}
	formatedLog := &ReformatedAuditLog{
		Username:      log.Subject,
		Action:        log.Action,
		Tenant:        tenent,
		Region:        region,
		Resource:      log.Resource,
		ResourceName:  log.Name,
		OperationTime: log.StartTime,
		Latency:       log.EndTime.Sub(log.StartTime).Microseconds(),
		StatusCode:    log.Response.StatusCode,
		Request:       log.Request,
		Response:      log.Response,
		Metadata:      log.Metadata,
	}
	fakename := fmt.Sprintf("%s-%s-%s-%s", log.Subject, log.Resource, log.Name, log.StartTime.Format(time.RFC3339Nano))
	return g.s.Create(g.ctx, fakename, formatedLog)
}

func toRawBytes(v any) datatypes.JSON {
	b, _ := json.Marshal(v)
	return b
}
