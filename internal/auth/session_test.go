package auth

import (
	"strings"
	"testing"
	"time"
)

// TestIssueVerify 正常签发与校验。
func TestIssueVerify(t *testing.T) {
	token, err := Issue("admin", "pw", time.Hour)
	if err != nil {
		t.Fatalf("签发失败: %v", err)
	}

	s, ok := Verify(token, "admin", "pw", time.Now())
	if !ok {
		t.Fatal("应校验通过")
	}
	if s.User != "admin" {
		t.Fatalf("User = %q", s.User)
	}
}

// TestVerifyRejectsTampered 篡改载荷或签名都必须失败。
func TestVerifyRejectsTampered(t *testing.T) {
	token, _ := Issue("admin", "pw", time.Hour)
	parts := strings.SplitN(token, ".", 2)

	cases := []string{
		"x" + parts[0] + "." + parts[1], // 改载荷
		parts[0] + ".x" + parts[1],      // 改签名
		parts[0],                        // 缺签名
		"",                              // 空
	}
	for _, c := range cases {
		if _, ok := Verify(c, "admin", "pw", time.Now()); ok {
			t.Fatalf("%q 不应通过", c)
		}
	}
}

// TestVerifyPasswordChangeInvalidates 改密码后旧会话立即失效。
func TestVerifyPasswordChangeInvalidates(t *testing.T) {
	token, _ := Issue("admin", "pw", time.Hour)
	if _, ok := Verify(token, "admin", "pw2", time.Now()); ok {
		t.Fatal("密码变了，旧会话应失效")
	}
}

// TestVerifyExpired 过期会话失效。
func TestVerifyExpired(t *testing.T) {
	token, _ := Issue("admin", "pw", time.Second)
	time.Sleep(1100 * time.Millisecond)
	if _, ok := Verify(token, "admin", "pw", time.Now()); ok {
		t.Fatal("过期会话应失效")
	}
}

// TestEqualPassword 常量时间比较。
func TestEqualPassword(t *testing.T) {
	if !EqualPassword("abc", "abc") {
		t.Fatal("相同密码应相等")
	}
	if EqualPassword("abc", "abd") || EqualPassword("abc", "") {
		t.Fatal("不同密码不应相等")
	}
}
