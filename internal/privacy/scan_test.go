package privacy

import (
	"fmt"
	"strings"
	"testing"
)

func TestDetection(t *testing.T) {
	for _, tc := range []struct{ in, value, kind string }{
		{"密码是 synthetic，稍后轮换", "synthetic", "password"},
		{"数据库密码为 sandbox", "sandbox", "password"},
		{"密码是“测试 示例”，周一轮换", "测试 示例", "password"},
		{"password: |-\n  secret text\n  second line\nport: 42", "  secret text\n  second line", "password"},
		{"https://user:fixture@host.example.invalid/db", "user:fixture", "database_credential"},
		{"密码：示例", "示例", "password"},
		{`{"api_key": "fixture token"}`, "fixture token", "api_key"},
		{`password: "not a real secret"`, "not a real secret", "password"},
		{"Authorization: Bearer fixture\nstatus: ok", "Bearer fixture", "access_token"},
		{"Cookie: sid=demo; name=fixture\n", "sid=demo; name=fixture", "cookie"},
		{"验证码是 000000", "000000", "verification_code"},
		{"-----BEGIN PRIVATE KEY-----\nfixture\n-----END PRIVATE KEY-----", "-----BEGIN PRIVATE KEY-----\nfixture\n-----END PRIVATE KEY-----", "private_key"},
		{"数据库 mysql://demo:fixture@host:8080/db", "demo:fixture", "database_credential"},
		{"电话 138-0000-0000", "138-0000-0000", "phone"},
		{"电话 138 0000 0000", "138 0000 0000", "phone"},
		{"账号11000020000101000X", "11000020000101000X", "id_card"},
		{"测试 4111 1111 1111 1111", "4111 1111 1111 1111", "bank_card"},
		{"服务 172.16.1.4:9000", "172.16.1.4", "private_ip"},
		{"API key fixture A1bc2DEf3ghI4jkL5mnO6pqR", "A1bc2DEf3ghI4jkL5mnO6pqR", "credential"},
	} {
		got, f := Field("content", tc.in)
		if len(f) != 1 || f[0].Type != tc.kind || string([]rune(tc.in)[f[0].Start:f[0].End]) != tc.value || got != strings.Replace(tc.in, tc.value, "["+strings.ToUpper(tc.kind)+"]", 1) {
			t.Errorf("%s -> %s %+v", tc.in, got, f)
		}
	}
	for _, s := range []string{"修改密码", "密码轮换计划", "订单 123456789012345678", "账户 4111111111111112", "9b1d796c-1774-4e46-a731-f66377793cec", "172.32.0.1", "192.0.2.8", "10.222.999.1", "HTTP basic usage"} {
		if Sensitive(s) {
			t.Errorf("unexpected detection: %q", s)
		}
	}
}

func TestUnicodeAndOverlaps(t *testing.T) {
	got, f := Field("content", "联系人：dev@example.invalid，密码：sk-fakefixture，值班。")
	if got != "联系人：[EMAIL]，密码：[PASSWORD]，值班。" || len(f) != 2 || f[0] != (Finding{"email", "content", 4, 23}) || f[1].Start != 27 {
		t.Fatal(got, f)
	}
}

func TestCacheDoesNotShareMutableRanges(t *testing.T) {
	var c Cache
	raw := strings.Repeat("测试", 60) + "密码：fixture"
	first, spans := c.Field("title", raw)
	if len(spans) != 1 {
		t.Fatal(spans)
	}
	spans[0].Start = 0
	second, other := c.Field("content", raw)
	if first != second || other[0].Field != "content" || other[0].Start != 123 {
		t.Fatal(other)
	}
	changed, f := c.Field("content", "新"+raw)
	if changed != "新"+first || f[0].Start != 124 {
		t.Fatal(f)
	}
}

func BenchmarkScan(b *testing.B) {
	for _, size := range []int{1, 64} {
		body := strings.Repeat("维护说明\nowner: fixture@example.invalid\n密码是 SampleValue\n10.0.0.8:3306\n", size)
		b.Run(fmt.Sprintf("records=%d", size), func(b *testing.B) {
			b.SetBytes(int64(len(body)))
			b.ReportAllocs()
			for b.Loop() {
				_, f := Field("content", body)
				if len(f) != 3*size {
					b.Fatal(len(f))
				}
			}
		})
	}
}
