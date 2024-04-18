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
	"fmt"
	"time"

	"kubegems.io/library/rest/auth"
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
	Resource      string                  `json:"resource"`
	ResourceName  string                  `json:"resourceName"`
	OperationTime time.Time               `json:"operationTime,omitempty"`
	Latency       int64                   `json:"latency,omitempty"` // ms
	Request       auth.AuditRequest       `json:"request,omitempty"`
	Response      auth.AuditResponse      `json:"response,omitempty"`
	StatusCode    int                     `json:"statusCode,omitempty"`
	Metadata      auth.AuditExtraMetadata `json:"metadata,omitempty"`
	CreatedAt     time.Time               `json:"createdAt,omitempty"`
}

// GetTenant implements storage.Object.
func (r *ReformatedAuditLog) GetTenant() string {
	return r.Tenant
}

// SetTenant implements storage.Object.
func (r *ReformatedAuditLog) SetTenant(name string) {
	r.Tenant = name
}

// GetCreatedAt implements storage.StorageObject.
func (r *ReformatedAuditLog) GetCreatedAt() time.Time {
	return r.CreatedAt
}

// GetCreator implements storage.StorageObject.
func (r *ReformatedAuditLog) GetCreator() string {
	return ""
}

// GetDeletedAt implements storage.StorageObject.
func (r *ReformatedAuditLog) GetDeletedAt() *time.Time {
	return nil
}

// GetName implements storage.StorageObject.
func (r *ReformatedAuditLog) GetName() string {
	return fmt.Sprintf("%s-%s-%s-%s", r.Username, r.Resource, r.ResourceName, r.OperationTime.Format(time.RFC3339Nano))
}

// GetUpdatedAt implements storage.StorageObject.
func (r *ReformatedAuditLog) GetUpdatedAt() time.Time {
	return r.CreatedAt
}

// SetCreatedAt implements storage.StorageObject.
func (r *ReformatedAuditLog) SetCreatedAt(t time.Time) {
	r.CreatedAt = t
}

// SetCreator implements storage.StorageObject.
func (r *ReformatedAuditLog) SetCreator(string) {
}

// SetDeletedAt implements storage.StorageObject.
func (r *ReformatedAuditLog) SetDeletedAt(time *time.Time) {
}

// SetName implements storage.StorageObject.
func (r *ReformatedAuditLog) SetName(string) {
}

// SetUpdatedAt implements storage.StorageObject.
func (r *ReformatedAuditLog) SetUpdatedAt(time.Time) {
}

func (r ReformatedAuditLog) TableName() string {
	return "audit_logs"
}

var _ storage.Object = &ReformatedAuditLog{}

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
	return g.s.Create(g.ctx, formatedLog)
}
