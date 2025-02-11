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
	"encoding/base64"
	"errors"
	"fmt"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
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
	cli, err := NewAdminClient("minioadmin", "minioadmin", "http://127.0.0.1:9000", nil)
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

var notExist = errors.New("Specified user does not exist")

func TestCreateOrUpdateS3User(t *testing.T) {
	ctx := context.Background()
	cli, err := NewAdminClient("mpf64pmxtxc13ngb", "qhgumruvhs6re1kc", "http://127.0.0.1:9087", nil)
	if err != nil {
		t.Fatal(err)
	}
	userInfo, err := cli.GetUserInfo(ctx, "9x9um5h2bh7fcxk0")
	if err != nil {
		t.Fatal(err)
	}
	t.Log(userInfo.PolicyName)

	// if err := cli.SetPolicy(ctx, userInfo.PolicyName, "9x9um5h2bh7fcxk0", false); err != nil {
	// 	t.Fatal(err)
	// }
	// t.Log("success")

	// policies, err := cli.ListCannedPolicies(ctx)
	// if err != nil {
	// 	t.Fatal(err)
	// }
	// for k, v := range policies {
	// 	t.Log(k, "---->", string(v))
	// }
	//modelset-default-qwen-qwen2-7b-instruct-mlx-readonly
	policy, err := cli.InfoCannedPolicyV2(ctx, "modelset-default-qwen-qwen2-7b-instruct-mlx-readonly1")
	if err != nil {
		t.Fatal(err)
	}
	t.Log(policy.PolicyName, "---->", string(policy.Policy))

	//cli.GetUserInfo()
}

func TestCreatePolicy(t *testing.T) {
	cli, err := NewAdminClient("minioadmin", "minioadmin", "http://127.0.0.1:9000", nil)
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

func TestBase64EncodeCharSet(t *testing.T) {
	s := "ItLUz8LOyszi0+vPwsPmtcTQxc+i09C52KGjDQqhsNTayM66zrn6vNKjrMnnu+G2vMrH0rvW1rijwPuho7WrvLTKudTa1+66w7XE17TMrM/Co6zV/riu0rKyu7n9ysex2NKqtcS28aGjtb3By9fu1OO44rXE17TMrKOsy/y+zcrHwe7Iy87et6jIzMrctcSho9Lyzqq1sc7Sw8fS8tX+uK7U4srczbS/4Lvy1OLK3LW91NrDu9PQ1f64rrXEufq80r/JxNzUpMbatcTNrNH5tcS/4MTRyrGjrM7Sw8fL+dPDtcTK1rbOyrnO0sPHuNC1vbj8vNO1xNTWxNGho9X+uK6+zc/x17DK+NK70fmjrMrHyqfIpczs1ea1xLvV1cKho7n6zfW1xLmste69qNTa0sG16dSwtcS3z9Dmyc+ho9LyzqrI57n7wbzQxLXEs+W2r8rHw/fIt6GizbPSu7rNsru/yb+5vty1xKOsxMfDtMjLwOC+zbK70OjSqsbky/u1xMGit6jV36GjtavKx9Xi1tbH6b/2sqK3x8jntMujrMv7t6LP1tPQsdjSqrfFxvrL+7XEssay+rXE0ruyv7fWwLTOqsbk0+Cyv7fWzOG5qbGju6S1xMrWts6ho8v71eLR+df2ysexu9Taw7/W1sfpv/bPwra8vajS6cv7tNPBvbj21++28dbQ0aHU8b3P0KG1xNfvtvG1xM2s0fm1xL33yffL+dPVtby1xKGj0vK0y6OssLLIq8rH1f64rrXE1ebV/cnovMa6zcS/tcSjrLK7v8mx57K1tcTKx6Oszt7C27rO1tbQzsq91+7T0L/JxNzIt7GjztLDx7vxtcPL/KOs0tTX7tChtcS7qLfRus3X7rTztcTA+9Lmo6y2vLHIxuTL+9K7x9C2vLj8v8nIoaGjobENCs3Qwu3LuaGkxcu296Osobazo8q2obejrDE3NzbE6g0Kyc/K9szhtb21xKGwv+DE0aGx1tCjrMTE0ru49srHuvO478P8yrHG2rXEt7TBqrDu1vfS5dXf1+7HtNTwtcSjvyIsttSxtL/PxdHC0rXE1+nWr7e006Yswaqw7rbUsszLucXRwtK1xLvY06Yswaqw7rbUzf7Kv7zJt7TF0bXEu9jTpizBqrDuttTF07XZ0ce/y8XRwtK1xLvY06YsQw0KItXiuPbOysziyea8sNLUz8LQxc+ioaMNCqGw08nT2s7Sw8fU2r+1xNrLuc3QvNPXr9Swus3AvL+qy7nM2LXE0NDOqtL9xvDBy9DttuCywrLio6zS1Lyw1NrV4sDvus3W3LHf1f64rtbQ09DQ7bbgsrvNrLXEudu146O709DQqcjLzqrWrrHnu6SjrNPQ0KnIy8e01PDL/KO709DQqcjLv+2087SmwO3X79DQo6zT0NCpyMu28dLitdi9q8bkw+i75rPJ1+6/ydT3tvG1xNHVyaujrM7Sw8fIz86qz/K5q9bas8rP1tX7uPbKwsfpysfO0sPHtcTWsNTwoaOhraGtDQqhsMjnufvV4tCpysLH6bK71+PS1Nakw/e587jxu+HIy7bU06G12rCy0rDC+cjLtcSyu7rPwO24vdfFo6y84baotcS+9tDE0qrWp7PWy/vDx6OssqK21MjLwODAp76zusGyu8P0uNCjrMTHw7TIw87Sw8e/vMLH0rvQqbj8vfzG2rXEysLKtaGjtbHO0sPHt6LP1silxOrPxMzsztLDx7/JxNzO3reotcO1vdX+uK61xLDv1vrKsaOs0rvQqda+1LjV39TaztLDx9fUvLq1xLfR08PPwrP2yKXBy6Osvva2qLTTztLDx7XEsd+958f91vC10MjLoaO1sc7Sw8e90738tPO1usqxo6zO0sPHwcu94rW90rvQqcv7w8e1xNW9yr/S0b6tyKW5pbv3ztLDx7XEsd+956Gj0vK0y6OsztLDx7e1u9iyotTaw6K3xsm90+vL+8PH1b22t6Os1NrEx8DvztLDx8qnyKXBy9K70KnIy9Sxo6zJscvAwcvSu9Cpy/vDx7XE1b3Kv6OstNO2+NTawe3Su7TO1LbV99bQ1fy+yMHLztLDx7XEsd+956GjtavKx6Os1NrO0sPHu/ew3Mv7w8e1xLTztbq1xMG4yrOyosbGu7XL+8PH0+uyrsD7uuPJxsG8tcTIy7XEw7PS17rzo6zV4tCpsbu7s9LJ1Pi+rdTasbGwssbVttnP2MSxybHO0sPHtcTF89PRtcTTobXasLLIy6OssbvSu9CpufO48bvhyMu1xNOwz+zPwrG71f64rrGju6SjrNLUsaO7pMv7w8fD4srcsbvEscmxtcTF89PRus3H18r0tcSxqLi0o6yyotTa1fu49raszOzWp7PWy/vDx6GjobENCqGqoaqhtsXBv8vLubbZxNC6orXExeLA8crpobejqNChsuHX06Opo6wxNzY0xOqjqNeio7qhsMXiwPGhsdTatMvJz8/CzsTW0NOmsbu94rbBzqrSu9bWveLKzaOstvi3x8jP1++78rrzu9qho6OpDQrJz8r2veLKzdbQse2077XEx+m40Le007PBy8PAufrWs8PxyrHG2rPW0Pi1xMTE0Km99NXFudjPtaO/IizTorn61f6y39PrsbHDwNazw/HV37XE1LjN+9auvOS1xL301cW52M+1oaMst6i5+sGqw8u1xMPA1t7TobXasLLIy9Pr0+vTorn6veHDy7XE06G12rCyyMvWrrzktcS99NXFudjPtaGjLNfU08m3x9Lhw8C5+sjL0+uw18jL1tbWstSw1vfWrrzktcS99NXFudjPtaGjLNazw/HDwNbexNqyv7XEuvPJvbXYx/jSxsPx0+u+q9Oi1q685LXEvfTVxbnYz7WhoyxEDQoitMvOyszi0+vS1M/C0MXPotPQudihow0KobDU2s7SyM/OqsTjsdjQ69bGtqi1xNDCt6jCydbQo6zO0s+jzfvE47zHtcPFrsq/w8ejrLKittTL/cPHuPy807+2v666zdPQwPvT2sv9w8e1xM/I1+aho7K70qqw0dXi1tbO3s/etcTIqMGmt8XU2tXJt/K1xMrW1tCho8frvMfXoaOsyOe5+7K7zNix8LnY16LFrsq/w8ejrM7Sw8e9q772tqjJv7av0ruzocXRwtKjrLKisru74crctb3O0sPHw7vT0Lei0dS78rT6se3IqLXEyM66zreowsm1xNS8yviho6GxDQqworHIuMe2+6Gk0ce1scu51NrSu7fi0LS4+NS8urKhpNHHtbHLubXE0MXW0KOsMTc3NsTqDQqhsM6quL7FrszYsfDBoreo0tG+rcq5ztLDx7Sm09rX7rK7zsi2qLXEtdjOu6Gj1NrEs9Cptdi3vaOsuLPT6Li+xa65q8PxyKjA+6GqoarRocPxoaLF48nz1LGhornZ1LGhqqGq1L25/dK7zPXP68/z1tC1xL3nz9+jrM/C0ru49rXYt72jrMv9w8ezyc6qwcu21M/zoaPU2sSz0KnW3aOs0tG76bi+xa6/ydLU0tTX1Ly6tcTD+9Ll07XT0LLGsvq6zb340NC9u9LXo7vU2sbky/vSu9Cp1t2jrMv9w8e1xMrVyOu56cbk1cm38sv509Cho9TaxLPQqdbdo6zFrsjLv8nS1NXrttTG5NXJt/LX99ako6zU2reo1LrG8Mvfus2xu8bwy9+ju9TaxuTL+9K70KnW3aOsy/3Dx9TayMvJ7aGissay+rvy0NS48crcy/C3vcPmw7vT0L7IvMOho9Ta0vLVybfyzai86bb4wOu76bXEx+m/9s/Co6yz/bfHt6jUuszYsfDD/MHuo6y38dTyzt65vLXExt7X07G7yM/OqsO709DIqMD707XT0NfTxa678rLGsvqho7Wr1NrDwLn6waqw7rXEyM66ztK7uPbW3cDvo6zG3tfTtrzDu9PQz+3T0NfUvLq1xMjLye3IqMD7u/K5ss2sus+778bz0rXK1dLmtcTIqMD7oaPU2sSz0KnW3aOsxa7Q1L/J0tS9+Mjrt6jRp9S6sqLU2reo1LrKtbz5o6y2+NTaxuTL+9K70KnW3aOsy/3Dx7G7vfvWuaGj1NrEs9CptPPRp8Dvo6zFrrqiz+3T0NPrxNC6os/gzay1xL3M0/27+rvho6y2+NXiuPa5+rzS1+7S/dLUzqqwwbXE0O224Lv6ubnItL7cvvjBy8v9w8e1xL34yOujrL6hudzW0Ln6oaLI1bG+us23x9betcS2+dfTw8fU2sTHwO/K3LW9u7bTraGjtavKx6OsuPfW3dLRvq3K2tPotcTM2Miovviyu7/Jv7+ho6GxDQrL1cm6oaSwsrarxOGjrKGwuL7FrsiowPvQ+9HUobGjrDE4NzbE6jfUwjTI1Q0Ky9XJuqGksLK2q8Th1Nq12rb+ts7VqsK81tCx7bTvtcTH6dD31+6/ycTc1qez1iIsxr21yMiowPvQ3tX9sLgsxtWx6dGhvtnIqCzW3cioLL37vsYsQg0KItLUz8LOysziyea8sNLUz8LQxc+ioaMNCs7Sw8e1xMHstbzIy8y4wtvNo9a5wLTX1LGxt721xMfWwtSjrLWr1eLKx9S9xM/Iy9auvOS1xLa31fmjrNaxtb3O0sPHvenI66GjztLDx8vGuvXSu9DE0qrV/L7I1L3Ez8Piyty6+ta+w/e1xMfWuqajrLy0yrnO0sPHsru1w7K7ybHLwMv7w8eyorTdu9nL+8PHtcS5+rzSoaO1sbG+tdjIy8z3zfuxu9Wou9m1xLTl16+horG7xP25zMb7083J1cnLtcS4vsWuus22+c2voaKxu7Tdu9m1xLW+zO/S1LywsbvO0sPHvvy209W8wey1xLPHytDKsaOsy/vDx87e0sm74bC1tdjA77bU1L25stPOu/e207rNw8C+/Mu1o7qhsMG9vNK2vMrH1NbE0aGjobGhrSDNo9a5uuTVqMTPsbHUvaOsveHK+MvRy/e6zbTdu9m9+Lml0NC2r6OssqK9q87Sw8e1xL78ysLQ0Lavz97WxtTatdjD5r/Y1say2df3yc+ho7rk1aixsbe9zrTE3Nfo1rm78tHP1ti08rv3z/LEz7e9tcSyv7bTwfe2r6OssqK/ycTctbzWwrrTxNq3vcPmtPO+2beitq+4/LTztcTVvdX5oaMNCqGqoarHx9bOoaTC87jqzsSyztLp1LGjrKGw1L3Ez7XEvczRtaGxo6wxOTY3xOo01MIyNcjVDQrS1M/CxMTW1rnbtePX7taxvdO3tNOzwcvHx9bOoaTC87jqzsTR3b2ytcS527Xjo78iLMPAufrIy7HY0OvX7rTzu6/U2tS9xM+1xLy8yvXTxcrGoaMsw8C5+tTa1L3Ez7XEuuTVqLK9sr3OqtOqo6zV/dTa0v21vNW91fm9+LK9oaMsw8C5+tTa1L3Ez7XEuuTVqMrHyqew3LXEoaMsw8C5+rK706a21NS9xM/VvdX5yqfIpdDF0MShoyxDDQoi0tTPwsTayN3Kx7nY09rExLj2zsrM4rXEoaMNCs7SsqKyu8rHzqrBy7j2yMvSqsfztvjAtKOs0rKyu8rHzqrBy8Sxx/O49sjLusO0pqO7ztLX986qxMfQqc7et6jX1LHntcTIy7XEs6u1vNXfs/bP1qO7ztLX986qxMfQqbG70sXG+qGiytzRucbIus2++M37tcTIy7XExfPT0bP2z9aho9Tayc+127XEsLLFxc/Co6zO0srHxMfQqbTTxOPDx7XEvODT/NL1sLW1xLXYwM7W0Leis/a0zLb6tcS69LqwyfmjrMi0srvE3LG7xOPDx7XEwaK3qLTzzPzL+cz9tb21xLfo19O1xMn50vSho87SysfEx9Cp1NrE48PHtcS+yLzD1Lq1xMDOt7+horv1xe+hosH919O6zbvEt7/W0Mrcv+DK3MTRtcS/ycGvt+jX08PHtcTPo837oaPO0srHyv2w2cP7sa/D+aGizbS/4LXEtq/O77XExvTKvqOsy/vDx7G70v6y2NTaxOPDx7XEy73Iy9ehy/mhosC4yKa6zdChzt3W0KOssbu49MDroaLH0LbPwcvL+dPQ1s7T+rXE07DP7KGiu9a4tMDt1se1xNXVucuhraGtyOe5+8v7w8ezwdP0tcTA+sq3xNzP8dfuvfzI/bj21MLO0rXEsa/NtNDEwenL+dW5z9a1xMTH0fmzys/W1NrE48Pmx7CjrMTju+G24MO00bjL2aGituDDtMjP1ea12NGw1dLX7tPQ0Ke1xL7IvMO3vcq9o7vP4LHI1q7PwqOsxOPDx7G70qrH89f2s/a1xM7+yfy9q8/UtcPOorK71+O1wKOsyOe6zsrHydmju8/gscjWrs/Co6y008O/uPa5q8PxxMfA77PvvK+1xLy4uPbQoceuo6y9q7vh1NrTtdPQtcS829a1t73D5rTztPO9tbXNo6zT686qu7zE0bXEvqvJ8bKhyMu9qNTs0ru49srKtbG1xNK91LqjrMi3saPL+8PHtcO1vci3tqi1xLrDtKa6zb7etPO1xMD70ua1xLfuz9e6zc22yOvP4LHIo6y9q7vhzqKyu9fjtcAuLi4uLi4NCqGqoaq24MLczvfmq6Gktc+/y8u5o6yhts6qwcuxo7ukus3WzsHGt+jX07b4z/LDwLn6sbG/qMLewLPEydbd0um74czhvbu1xLzNxO6xrqG3o6wxODQ4xOoxMdTCDQq24MLczvfmq6Gktc+/y8u51+6/ydLU0+vLrbHIvc+jvyIssKKxyLjHtvuhpNHHtbHLuSy/y8CtwK2hpLDNttks0anA8qGkzKnO7sq/LM+jwK3A76Gkv8vB1rbZ"
	str1, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}

	if isGBK(str1) {
		t.Log("GBK")
		utf8Data, _ := simplifiedchinese.GBK.NewDecoder().Bytes(str1) //将gbk再转换为utf-8
		fmt.Println("after convert:", string(utf8Data))
	}

}

func isGBK(data []byte) bool {
	length := len(data)
	var i int = 0
	for i < length {
		if data[i] <= 0x7f {
			//编码0~127,只有一个字节的编码，兼容ASCII码
			i++
			continue
		} else {
			//大于127的使用双字节编码，落在gbk编码范围内的字符
			if data[i] >= 0x81 &&
				data[i] <= 0xfe &&
				data[i+1] >= 0x40 &&
				data[i+1] <= 0xfe &&
				data[i+1] != 0x7f {
				i += 2
				continue
			} else {
				return false
			}
		}
	}
	return true
}
