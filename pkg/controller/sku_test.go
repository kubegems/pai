package controller

import (
	"reflect"
	"testing"

	"k8s.io/apimachinery/pkg/api/resource"
)

func Test_calcRequest(t *testing.T) {
	type args struct{}
	tests := []struct {
		name       string
		limit      string
		percentage int
		want       string
	}{
		{
			limit:      "1",
			percentage: 50,
			want:       "500m",
		},
		{
			limit:      "2",
			percentage: 80,
			want:       "1600m",
		},
		{
			limit:      "4Gi",
			percentage: 80,
			want:       "3435973836800m",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			limit := resource.MustParse(tt.limit)
			got := calcRequest(limit, tt.percentage)
			gotstr := got.String()
			if !reflect.DeepEqual(gotstr, tt.want) {
				t.Errorf("calcRequest() = %v, want %v", gotstr, tt.want)
			}
		})
	}
}
