package seam

import (
	"sync"
	"time"

	lua "github.com/yuin/gopher-lua"
)

// Session 连接级会话。
//
// stateful 协议（握手 → 鉴权 → 订阅 → 数据）需要跨帧保留状态：
// 上一帧刚回过 challenge，这一帧要校验 response。会话变量就放这里。
//
// 生命周期跟着连接走：新连接是全新的会话，重连后不会带着上一轮的
// 鉴权状态，避免"断了又连上还是已登录"这种安全问题。
type Session struct {
	mu     sync.RWMutex
	id     string
	remote string
	since  time.Time
	vars   map[string]any
}

// NewSession 新开一个会话。id 一般用连接标识。
func NewSession(id, remote string) *Session {
	return &Session{
		id:     id,
		remote: remote,
		since:  time.Now(),
		vars:   map[string]any{},
	}
}

// Get 读会话变量。
func (s *Session) Get(k string) (any, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.vars[k]
	return v, ok
}

// Set 写会话变量。
func (s *Session) Set(k string, v any) {
	s.mu.Lock()
	s.vars[k] = v
	s.mu.Unlock()
}

// Del 删会话变量。
func (s *Session) Del(k string) {
	s.mu.Lock()
	delete(s.vars, k)
	s.mu.Unlock()
}

// Snapshot 会话只读信息，用于日志与排障。
func (s *Session) Snapshot() map[string]any {
	s.mu.RLock()
	defer s.mu.RUnlock()
	vars := make(map[string]any, len(s.vars))
	for k, v := range s.vars {
		vars[k] = v
	}
	return map[string]any{
		"id":     s.id,
		"remote": s.remote,
		"since":  s.since.Unix(),
		"vars":   vars,
	}
}

// ---- 当前会话（单北向通道，进程内只有一个）----

var (
	sessMu  sync.RWMutex
	current *Session
)

// OpenSession 新连接建立：换一个全新会话。
func OpenSession(id, remote string) {
	sessMu.Lock()
	current = NewSession(id, remote)
	sessMu.Unlock()
}

// CloseSession 连接断开：丢弃会话，不留鉴权残留。
func CloseSession() {
	sessMu.Lock()
	current = nil
	sessMu.Unlock()
}

// CurrentSession 当前会话，可能为 nil。
func CurrentSession() *Session {
	sessMu.RLock()
	defer sessMu.RUnlock()
	return current
}

// ---- Lua 绑定 ----

// session 是 userdata，用元表把 session.xxx 映射到 Go 侧的会话变量。
//
// 这样脚本里就是最自然的写法：
//
//	if session.stage == nil then session.stage = "hello" end
func pushSession(L *lua.LState) {
	s := CurrentSession()
	if s == nil {
		L.SetGlobal("session", lua.LNil)
		return
	}

	ud := L.NewUserData()
	ud.Value = s
	L.SetMetatable(ud, sessionMetaTable(L))
	L.SetGlobal("session", ud)
}

var sessionMTOnce sync.Once

func sessionMetaTable(L *lua.LState) *lua.LTable {
	mt := L.NewTypeMetatable("seam_session")
	L.SetField(mt, "__index", L.NewFunction(sessionIndex))
	L.SetField(mt, "__newindex", L.NewFunction(sessionNewIndex))
	L.SetField(mt, "__tostring", L.NewFunction(func(L *lua.LState) int {
		s := sessionOf(L)
		if s == nil {
			L.Push(lua.LString("<no session>"))
			return 1
		}
		L.Push(lua.LString("session(" + s.id + " " + s.remote + ")"))
		return 1
	}))
	return mt
}

func sessionOf(L *lua.LState) *Session {
	ud, ok := L.Get(1).(*lua.LUserData)
	if !ok {
		return nil
	}
	s, _ := ud.Value.(*Session)
	return s
}

func sessionIndex(L *lua.LState) int {
	s := sessionOf(L)
	if s == nil {
		L.Push(lua.LNil)
		return 1
	}

	key := L.Get(2).String()
	switch key {
	case "id":
		L.Push(lua.LString(s.id))
	case "remote":
		L.Push(lua.LString(s.remote))
	case "since":
		L.Push(lua.LNumber(s.since.Unix()))
	case "vars":
		L.Push(toLua(L, s.Snapshot()["vars"]))
	default:
		if v, ok := s.Get(key); ok {
			L.Push(toLua(L, v))
		} else {
			L.Push(lua.LNil)
		}
	}
	return 1
}

func sessionNewIndex(L *lua.LState) int {
	s := sessionOf(L)
	if s == nil {
		return 0
	}

	key := L.Get(2).String()
	switch key {
	case "id", "remote", "since", "vars":
		L.RaiseError("session.%s 是只读字段", key)
		return 0
	}

	s.Set(key, fromLua(L.Get(3)))
	return 0
}

// pushSessionObj 把指定会话挂到脚本全局（多通道时用来源通道的会话）。
func pushSessionObj(L *lua.LState, s *Session) {
	if s == nil {
		L.SetGlobal("session", lua.LNil)
		return
	}
	ud := L.NewUserData()
	ud.Value = s
	L.SetMetatable(ud, sessionMetaTable(L))
	L.SetGlobal("session", ud)
}
