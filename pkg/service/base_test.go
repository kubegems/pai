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

package service

import "testing"

func TestEncodeToK8sName(t *testing.T) {
	tests := []struct {
		name string
		want string
	}{
		{name: "test.", want: "test"},
		{name: "testwith_char@中文", want: "testwith-char"},
		{name: "with/slash", want: "with-slash"},
		{name: "UPPER.case.......", want: "upper.case"},
		{
			name: "with/slash/and/char-and-tooooooooooooooooooooooooooooooooooooooooooooooooooooolong",
			want: "with-slash-and-char-and-tooooooooooooooooooooooooooooooo-e8b8c1",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := EncodeToK8sName(tt.name); got != tt.want {
				t.Errorf("EncodeToK8sName() = %v, want %v", got, tt.want)
			}
		})
	}
}
