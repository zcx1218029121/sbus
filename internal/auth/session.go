// Package auth 提供登录会话的签发与校验。
//
// 不引入 JWT 库：会话就是一串 base64 载荷 + HMAC 签名，够用且无依赖。
// 签名密钥由「用户名+密码」派生，所以改密码会立刻让旧会话失效，
// 不需要额外维护密钥文件。
package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// CookieName 会话 cookie 名。
const CookieName = "sbus_session"

// 会话有效期上限（小时）。
const MaxTTLHours = 24 * 30

// Session 会话载荷。
type Session struct {
	User string `json:"u"`
	Exp  int64  `json:"e"` // Unix 秒
}

// Expired 是否过期。
func (s Session) Expired(now time.Time) bool {
	return now.Unix() >= s.Exp
}

func key(username, password string) []byte {
	sum := sha256.Sum256([]byte(username + "\x00" + password))
	return sum[:]
}

// Issue 签发会话，返回 cookie 值。
func Issue(username, password string, ttl time.Duration) (string, error) {
	if ttl <= 0 {
		return "", errors.New("会话有效期必须大于 0")
	}
	if ttl > MaxTTLHours*time.Hour {
		return "", errors.New("会话有效期过长")
	}

	s := Session{User: username, Exp: time.Now().Add(ttl).Unix()}
	payload, err := json.Marshal(s)
	if err != nil {
		return "", err
	}

	b64 := base64.RawURLEncoding.EncodeToString(payload)
	return b64 + "." + sign(b64, key(username, password)), nil
}

// Verify 校验 cookie，返回会话。ok=false 表示无效或过期。
func Verify(token, username, password string, now time.Time) (Session, bool) {
	var s Session

	parts := strings.SplitN(token, ".", 2)
	if len(parts) != 2 {
		return s, false
	}

	want := sign(parts[0], key(username, password))
	if subtle.ConstantTimeCompare([]byte(parts[1]), []byte(want)) != 1 {
		return s, false
	}

	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return s, false
	}
	if err := json.Unmarshal(payload, &s); err != nil {
		return s, false
	}
	if s.Expired(now) {
		return s, false
	}
	return s, true
}

func sign(b64 string, k []byte) string {
	m := hmac.New(sha256.New, k)
	m.Write([]byte(b64))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// EqualPassword 常量时间比较，避免时序侧信道。
func EqualPassword(got, want string) bool {
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}
