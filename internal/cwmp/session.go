package cwmp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/oekit/concurrency/loop"
)

// sessionCookieName 是我们回给 CPE 的会话标识 cookie。
//
// 为什么需要它：CWMP 每个 HTTP 请求只承载一个 RPC，而 ACS 的 HTTP 是无状态的，
// 必须有个办法把「同一台 CPE 的一次会话里的多个 POST」串起来。
// 参考实现 GenieACS 用的就是这个 session cookie（CPE 支持 cookie 时会回传）。
// 不是所有 CPE 都回传 cookie，所以还有一份按「来源 IP + User-Agent」的兜底指纹。
const sessionCookieName = "session"

// Session 表示一台 CPE 的一次配置会话。
type Session struct {
	ID       string
	Key      string // 兜底指纹：IP|UA
	DeviceID int64  // 0 表示还不知道是哪台设备（Inform 之前）
	Created  time.Time
	LastSeen time.Time

	cwmpNS string // 本次会话使用的 CWMP 命名空间

	pendingTask int64 // 已下发、等待 CPE 回执的任务 ID

	// deferIDs：本次会话中要「先跳过」的任务 ID。
	//
	// 用途：写入参数后的核对任务。真机（华为 HN8145X6N）的无线参数是**异步生效**的：
	// 写入立即返回 Status=0，但同一会话里读回来还是旧值，几秒到几十秒后才变。
	// 所以先把核对任务排到**设备下一轮会话**再跑，避免误报「写入未生效」。
	deferIDs []int64

	lock chan struct{} // 信号量，保证同一会话串行处理
}

func (s *Session) tryLock(timeout time.Duration) bool {
	select {
	case s.lock <- struct{}{}:
		return true
	case <-time.After(timeout):
		return false
	}
}

func (s *Session) unlock() { <-s.lock }

// deferTask 把某个任务排到下一轮会话再跑（本次会话不取它）。
// 调用方必须已经持有会话锁。
func (s *Session) deferTask(id int64) {
	for _, x := range s.deferIDs {
		if x == id {
			return
		}
	}
	s.deferIDs = append(s.deferIDs, id)
}

// deferredIDs 返回本轮要跳过的任务 ID。调用方必须已持有会话锁。
func (s *Session) deferredIDs() []int64 { return s.deferIDs }

// clearDeferred 清空推迟列表。一个会话结束时调用，否则任务会被永久跳过。
func (s *Session) clearDeferred() { s.deferIDs = nil }

// sessionManager 维护所有在途会话。
type sessionManager struct {
	mu       sync.Mutex
	byID     map[string]*Session
	byKey    map[string]*Session
	byDevice map[int64]*Session
	timeout  time.Duration
}

func newSessionManager(timeout time.Duration) *sessionManager {
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	return &sessionManager{
		byID:     map[string]*Session{},
		byKey:    map[string]*Session{},
		byDevice: map[int64]*Session{},
		timeout:  timeout,
	}
}

func newSessionID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return hex.EncodeToString([]byte(time.Now().Format(time.RFC3339Nano)))
	}
	return hex.EncodeToString(b)
}

// sessionKeyOf 给出无 cookie 时的兜底指纹。
func sessionKeyOf(r *http.Request) string {
	ip := clientIP(r)
	ua := r.UserAgent()
	user := ""
	if u, _, ok := r.BasicAuth(); ok {
		user = u
	}
	return ip + "|" + ua + "|" + user
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// acquire 找到或新建本次请求所属的会话。
func (m *sessionManager) acquire(r *http.Request) *Session {
	m.mu.Lock()
	defer m.mu.Unlock()

	if id := cookieValue(r, sessionCookieName); id != "" {
		if s, ok := m.byID[id]; ok {
			return s
		}
		// cookie 指向的会话已过期：沿用同一个 id 重开，避免 CPE 反复换会话
		return m.registerLocked(&Session{ID: id, Key: sessionKeyOf(r)})
	}

	key := sessionKeyOf(r)
	if s, ok := m.byKey[key]; ok {
		return s
	}
	return m.registerLocked(&Session{ID: newSessionID(), Key: key})
}

func (m *sessionManager) registerLocked(s *Session) *Session {
	now := time.Now()
	s.Created = now
	s.LastSeen = now
	s.lock = make(chan struct{}, 1)
	m.byID[s.ID] = s
	if s.Key != "" {
		m.byKey[s.Key] = s
	}
	return s
}

// bindDevice 把会话绑到具体设备上。同一设备已有别的会话时，旧会话作废
// （CPE 一次只跑一个会话，出现第二个说明旧的已经死了）。
//
// 另一个方向同样要处理：**一个会话被两台设备先后复用**。无 cookie 时
// sessionKeyOf 的兜底指纹是 (源IP, User-Agent, BasicAuth用户)，而开启
// CPE 认证后 user 这一维对所有设备是同一个常量，指纹实际退化成
// (源IP, User-Agent) —— 同一 NAT/CGNAT 出口、同型号同固件的两台设备会
// 撞进同一个会话。若不处理，A 设备的回执会按 sess.DeviceID 写进 B 设备名下
// （参数、设备信息、任务下发都取这个字段）。
// 返回 false 表示绑定失败且本会话已被丢弃（指纹撞车），调用方应让 CPE 重开会话。
func (m *sessionManager) bindDevice(s *Session, deviceID int64) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	// 会话已经属于别的设备：这说明指纹撞了，不能改绑 —— 强行覆盖会让
	// 前一台设备的在途回执写到错误设备名下。此时丢弃本会话（dropLocked 会把
	// 它从 byID/byKey 摘掉），调用方会在下一个请求拿到全新的会话。
	if s.DeviceID != 0 && s.DeviceID != deviceID {
		m.dropLocked(s)
		return false
	}
	if old, ok := m.byDevice[deviceID]; ok && old != s {
		m.dropLocked(old)
	}
	s.DeviceID = deviceID
	m.byDevice[deviceID] = s
	return true
}

func (m *sessionManager) touch(s *Session) {
	m.mu.Lock()
	s.LastSeen = time.Now()
	m.mu.Unlock()
}

// end 结束一个会话（CPE 已经收到 204 或会话不再有效）。
func (m *sessionManager) end(s *Session) {
	m.mu.Lock()
	m.dropLocked(s)
	m.mu.Unlock()
}

// hasSession 判断设备当前是否有在途会话。
func (m *sessionManager) hasSession(deviceID int64) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.byDevice[deviceID]
	return ok
}

func (m *sessionManager) dropLocked(s *Session) {
	if s == nil {
		return
	}
	if m.byID[s.ID] == s {
		delete(m.byID, s.ID)
	}
	if s.Key != "" && m.byKey[s.Key] == s {
		delete(m.byKey, s.Key)
	}
	if s.DeviceID != 0 && m.byDevice[s.DeviceID] == s {
		delete(m.byDevice, s.DeviceID)
	}
	// 关键：清掉会话对象上的 DeviceID。只从 map 删索引不够 —— 这个 *Session
	// 可能还被别处持有（inflight 的 HTTP 请求、Cookie 重放），带着旧 DeviceID
	// 的它一旦被继续使用，回执就会写进那台设备名下。
	// 置 0 也让 bindDevice 的「已属于别的设备」判断重新成立（0 = 未绑定）。
	s.DeviceID = 0
}

// janitor 定期清理超时会话。
//
// 用 oekit/concurrency/loop 而不是手搓 ticker：单轮 panic 收编是关键 ——
// 手写版本一轮 panic 会把整个循环带走，会话清理从此停摆（超时会话永不释放，
// byID 一直涨），而且没有任何告警。
func (m *sessionManager) janitor(ctx context.Context, every time.Duration) {
	if every <= 0 {
		every = 30 * time.Second
	}
	l := loop.Run(ctx, loop.Config{Interval: every, Name: "session-janitor"}, func(context.Context) {
		now := time.Now()
		m.mu.Lock()
		defer m.mu.Unlock()
		for _, s := range m.byID {
			if now.Sub(s.LastSeen) > m.timeout {
				m.dropLocked(s)
			}
		}
	})
	l.Wait()
}

// cookieValue 从 Cookie 头里取出指定 cookie。
// 有些设备不按规范只用 ";" 分隔，还会用 ","、带空格，所以容错解析（同 GenieACS 做法）。
func cookieValue(r *http.Request, name string) string {
	raw := r.Header.Get("Cookie")
	if raw == "" {
		return ""
	}
	parts := strings.FieldsFunc(raw, func(c rune) bool { return c == ';' || c == ',' })
	for _, p := range parts {
		kv := strings.SplitN(strings.TrimSpace(p), "=", 2)
		if len(kv) != 2 {
			continue
		}
		if strings.TrimSpace(kv[0]) == name {
			return strings.Trim(strings.TrimSpace(kv[1]), `"`)
		}
	}
	return ""
}
