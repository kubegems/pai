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

package controller

import (
	"reflect"
	"testing"

	"k8s.io/apimachinery/pkg/api/resource"
)

func Test_calcRequest(t *testing.T) {
	type args struct{}
	tests := []struct {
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
			want:       "3276Mi", // truncate to Mi
		},
	}
	for _, tt := range tests {
		t.Run(tt.limit, func(t *testing.T) {
			limit := resource.MustParse(tt.limit)
			got := calcRequest(limit, tt.percentage)
			gotstr := got.String()
			if !reflect.DeepEqual(gotstr, tt.want) {
				t.Errorf("calcRequest() = %v, want %v", gotstr, tt.want)
			}
		})
	}
}
