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

package node

import "testing"

func Test_encodeCPUModelName(t *testing.T) {
	tests := []struct {
		raw  string
		want string
	}{
		{
			raw:  "Intel(R) Xeon(R) CPU E5-2680 v4 @ 2.40GHz",
			want: "Intel-Xeon-CPU-E5-2680-v4",
		},
		{
			raw:  "Intel(R) Core(TM) i7-7700 CPU @ 3.60GHz",
			want: "Intel-Core-i7-7700-CPU",
		},
		{
			raw:  "Intel(R) Xeon(R) Gold 6330 CPU @ 2.00GHz",
			want: "Intel-Xeon-Gold-6330-CPU",
		},
		{
			raw:  "Intel Xeon Processor (Skylake, IBRS)",
			want: "Intel-Xeon-Processor-Skylake-IBRS",
		},
		{
			raw:  "QEMU Virtual CPU version 2.5+",
			want: "QEMU-Virtual-CPU-version-2.5",
		},
	}
	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			if got := encodeCPUModelName(tt.raw); got != tt.want {
				t.Errorf("encodeCPUModelName() = %v, want %v", got, tt.want)
			}

		})
	}
}
