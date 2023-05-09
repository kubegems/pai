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
	}
	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			if got := encodeCPUModelName(tt.raw); got != tt.want {
				t.Errorf("encodeCPUModelName() = %v, want %v", got, tt.want)
			}
		})
	}
}
