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
