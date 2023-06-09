package controller

import "testing"

func Test_setKeyIfEmpty(t *testing.T) {
	type args struct {
		into map[string]any
		val  string
		path []string
	}
	tests := []struct {
		name string
		args args
		want string
	}{
		{
			name: "test",
			args: args{
				into: map[string]any{},
				val:  "test",
				path: []string{"a", "b", "c"},
			},
			want: "test",
		},
		{
			name: "test existing",
			args: args{
				into: map[string]any{
					"a": map[string]any{
						"b": map[string]any{
							"c": "test",
						},
					},
				},
				val:  "hello",
				path: []string{"a", "b", "c"},
			},
			want: "test",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := setPathIfEmpty(tt.args.into, tt.args.val, tt.args.path...)
			if got != tt.want {
				t.Errorf("setKeyIfEmpty() = %v, want %v", got, tt.want)
			}
		})
	}
}
