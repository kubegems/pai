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

import (
	"testing"

	"k8s.io/apimachinery/pkg/util/validation"
)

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
		{
			raw:  "AMD EPYC 7742 64-Core Processor",
			want: "AMD-EPYC-7742-64-Core-Processor",
		},
		{
			raw:  "Hygon C86 7185 32-core Processor",
			want: "Hygon-C86-7185-32-core-Processor",
		},
		{
			raw:  "Apple M1",
			want: "Apple-M1",
		},
		{
			raw:  "---Intel Xeon---",
			want: "Intel-Xeon",
		},
		{
			raw:  "Intel  Xeon   Gold",
			want: "Intel-Xeon-Gold",
		},
		{
			raw:  "This is a very long CPU model name that might exceed the sixty three character limit of a kubernetes label value",
			want: "This-is-a-very-long-CPU-model-name-that-might-exceed-the-sixty",
		},
		{
			raw:  "Intel® Xeon® Gold 6248R",
			want: "Intel-Xeon-Gold-6248R",
		},
		{
			raw:  "",
			want: "",
		},
		{
			raw:  "!!!",
			want: "",
		},
		{
			raw:  "123 456",
			want: "123-456",
		},
		{
			raw:  "Hygon-C86-4G-0PN:7490",
			want: "Hygon-C86-4G-0PN-7490",
		},
	}
	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			if got := encodeCPUModelName(tt.raw); got != tt.want {
				t.Errorf("encodeCPUModelName(%q) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}

func FuzzEncodeCPUModelName(f *testing.F) {
	seeds := []string{
		"Intel(R) Xeon(R) CPU E5-2680 v4 @ 2.40GHz",
		"AMD EPYC 7742 64-Core Processor",
		"Hygon-C86-4G-0PN:7490",
		"---Intel Xeon---",
		"This is a very long CPU model name that might exceed the sixty three character limit",
		"Intel® Xeon® Gold 6248R",
		"!!!",
		"",
	}
	for _, seed := range seeds {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		got := encodeCPUModelName(raw)
		if errs := validation.IsValidLabelValue(got); len(errs) > 0 {
			t.Errorf("invalid label value %q (raw: %q): %v", got, raw, errs)
		}
	})
}
