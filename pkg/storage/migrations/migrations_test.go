package migrations

import (
	"context"
	"testing"
)

func TestRunMigrations(t *testing.T) {
	tests := []struct {
		name    string
		dsn     string
		wantErr bool
	}{
		{
			name: "mysql",
			dsn:  "mysql://root:password@tcp(127.0.0.1:3306)/kubegems-pai?parseTime=true",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := RunMigrations(context.TODO(), tt.dsn); (err != nil) != tt.wantErr {
				t.Errorf("RunMigrations() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
