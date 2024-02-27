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
	"context"
	"testing"
)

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

func TestGetAccountInfo(t *testing.T) {
	cli, err := NewAdminClient("minioadmin", "minioadmin", "http://127.0.0.1:9000")
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()

	u, err := cli.GetUserInfo(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Log(u)

}

func TestCreatePolicy(t *testing.T) {
	cli, err := NewAdminClient("minioadmin", "minioadmin", "http://127.0.0.1:9000")
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	var u = []struct {
		ak     string
		sk     string
		policy string
		status string
		bucket string
	}{
		{
			ak:     "zhengke",
			sk:     "zhengke1234",
			policy: "zhengke-readonly",
			status: "readonly",
			bucket: "readonly",
		},
		{
			ak:     "zhengke1",
			sk:     "zhengke1234",
			policy: "zhengke-readwrite",
			status: "readwrite",
			bucket: "readwrite",
		},
	}
	for _, element := range u {
		//创建只读用户
		if err = cli.AddUser(ctx, element.ak, element.sk); err != nil {
			t.Fatal(err)
		}
		var rawPolicy []byte
		if element.status == "readonly" {
			// 创建只读的policy
			rawPolicy = generateBucketReadOnly(element.bucket)

		} else if element.status == "readwrite" {
			// 创建读写的policy
			rawPolicy = generateBucketReadWrite(element.bucket)
		}
		if err = cli.AddCannedPolicy(ctx, element.policy, rawPolicy); err != nil {
			t.Fatal(err)
		}
		//给用户绑定policy
		if err = cli.SetPolicy(ctx, element.policy, element.ak, false); err != nil {
			t.Fatal(err)
		}
	}
	t.Log("finished")

}
