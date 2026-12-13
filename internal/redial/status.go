package redial

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/zy84338719/lightcat/internal/ontweb"
)

// Status 是面板顶部「光猫状态卡片」的四格数据（对齐 luci-app-modem-redial）：
// 当前公网 IP / 连接状态 / 拨号模式 / 目标 WAN。带 5 秒短缓存，避免页面
// 快速刷新时反复挤占光猫单用户会话。
type Status struct {
	// Enabled 为 false 时其余字段仅作占位（对齐参考实现的「未启用」口径）。
	Enabled    bool   `json:"enabled"`
	Status     string `json:"status"` // 已连接 / 连接中 / 已断开 / 登录失败 …
	RawStatus  string `json:"raw_status,omitempty"`
	IP         string `json:"ip"`
	Trigger    string `json:"trigger"` // 自动拨号 / 手动拨号 …
	RawTrigger string `json:"raw_trigger,omitempty"`
	WAN        string `json:"wan"`
	Domain     string `json:"domain,omitempty"`
	Running    bool   `json:"running"`
	Cooldown   int    `json:"cooldown,omitempty"`
	// CachedAt 便于前端显示「x 秒前」；0 = 刚查的或失败。
	CachedAt time.Time `json:"cached_at,omitempty"`
	Error    string    `json:"error,omitempty"`
}

// statusCache 是 5 秒短缓存（与参考实现 TTL 一致）。
type statusCache struct {
	mu   sync.Mutex
	last Status
	at   time.Time
}

const statusCacheTTL = 5 * time.Second

// QueryStatus 查光猫 WAN 状态（登录 → getwanlist → 找目标 → logout）。
// force=true 跳过缓存。重拨进行中直接返回「重拨中…」，绝不并发登录光猫。
func (m *Manager) QueryStatus(force bool) Status {
	cfg := m.LoadConfigCached()

	if !cfg.Enabled {
		return Status{
			Enabled: false,
			Status:  "未启用",
			IP:      "未启用",
			Trigger: "-",
			WAN:     cfg.WANName,
		}
	}

	// 任意设备在跑都算「重拨中」：光猫是单用户会话，绝不能并发登录
	m.mu.Lock()
	anyRunning := false
	for _, v := range m.running {
		if v {
			anyRunning = true
			break
		}
	}
	m.mu.Unlock()
	if anyRunning {
		return Status{
			Enabled: true,
			Status:  "重拨中...",
			IP:      "正在获取新IP...",
			Trigger: "切换中",
			WAN:     cfg.WANName,
			Running: true,
		}
	}

	base, user, pass := m.creds.URL, m.creds.User, m.creds.Pass
	if base == "" || user == "" {
		return Status{
			Enabled: true,
			Status:  "未配置",
			IP:      "未配置",
			Trigger: "-",
			WAN:     cfg.WANName,
			Error:   "未配置光猫地址或账号（-ontweb-url / -ontweb-user）",
		}
	}

	// 5 秒缓存
	m.stCache.mu.Lock()
	if !force && !m.stCache.at.IsZero() && time.Since(m.stCache.at) < statusCacheTTL {
		c := m.stCache.last
		c.Cooldown = m.CooldownRemaining()
		m.stCache.mu.Unlock()
		return c
	}
	m.stCache.mu.Unlock()

	st := m.fetchStatus(base, user, pass, cfg.WANName)
	st.Enabled = true
	st.Cooldown = m.CooldownRemaining()
	st.CachedAt = time.Now()

	m.stCache.mu.Lock()
	m.stCache.last = st
	m.stCache.at = time.Now()
	m.stCache.mu.Unlock()
	return st
}

// fetchStatus 真正登录光猫查一次 WAN 状态（纯函数式，便于测试注入）。
func (m *Manager) fetchStatus(base, user, pass, wanName string) Status {
	out := Status{WAN: wanName, IP: "未知", Trigger: "未知", Status: "未知"}
	client, err := m.dialStatus(base, user, pass)
	if err != nil {
		out.Status = "登录失败"
		out.Error = err.Error()
		return out
	}
	st, err := client.QueryWAN(wanName)
	if err != nil {
		out.Status = "错误"
		out.Error = err.Error()
		_ = client.CloseSession()
		return out
	}
	_ = client.CloseSession()
	out.Status = ontweb.FormatWanStatus(st.Status)
	out.RawStatus = st.Status
	out.Trigger = ontweb.FormatTrigger(st.Trigger)
	out.RawTrigger = st.Trigger
	out.WAN = st.Name
	out.Domain = st.Domain
	out.IP = st.IP
	if out.IP == "" {
		out.IP = "未知"
	}
	return out
}

// StatusClient 是查 WAN 状态需要的最小客户端（*ontweb.Client 满足）。
type StatusClient interface {
	QueryWAN(nameSubstr string) (ontweb.WANQueryResult, error)
	CloseSession() error
}

// dialStatus 默认用 ontweb；测试可替换。
func (m *Manager) dialStatus(base, user, pass string) (StatusClient, error) {
	if m.dialWAN != nil {
		return m.dialWAN(base, user, pass)
	}
	return ontweb.New(base, user, pass)
}

// ---- QoS 持久日志（对齐参考实现的 /etc/modem_redial_qos.log）----

// QoSEvent 是一条 QoS 触发/恢复记录。
type QoSEvent struct {
	At      time.Time `json:"at"`
	Kind    string    `json:"kind"` // trigger / success / fail / recover
	Message string    `json:"message"`
}

// AppendQoSLog 追加一条持久化 QoS 日志（保留最近 N 条）。
func (m *Manager) AppendQoSLog(kind, message string) {
	m.qosMu.Lock()
	defer m.qosMu.Unlock()
	m.qosLog = append(m.qosLog, QoSEvent{At: time.Now(), Kind: kind, Message: message})
	if len(m.qosLog) > qosLogMax {
		m.qosLog = m.qosLog[len(m.qosLog)-qosLogMax:]
	}
	// 尽力持久化到 settings（重启不丢）；失败只记内存
	m.persistQoSLogLocked()
}

// QoSLog 返回全部持久化 QoS 日志（新→旧）。
func (m *Manager) QoSLog() []QoSEvent {
	m.qosMu.Lock()
	defer m.qosMu.Unlock()
	out := make([]QoSEvent, len(m.qosLog))
	copy(out, m.qosLog)
	return out
}

// ClearQoSLog 清空持久化 QoS 日志。
func (m *Manager) ClearQoSLog() {
	m.qosMu.Lock()
	defer m.qosMu.Unlock()
	m.qosLog = nil
	_ = m.st.SetSetting(KeyQoSLog, "")
}

// FormatQoSLog 渲染持久化日志文本（面板展示 / CLI）。
func FormatQoSLog(events []QoSEvent) string {
	if len(events) == 0 {
		return "（暂无 QoS 触发记录）\n"
	}
	var sb strings.Builder
	sb.WriteString("=" + strings.Repeat("=", 75) + "\n")
	sb.WriteString("UDP QoS 触发重拨历史日志\n")
	sb.WriteString(strings.Repeat("-", 76) + "\n")
	// 新→旧展示
	for i := len(events) - 1; i >= 0; i-- {
		e := events[i]
		sb.WriteString(fmt.Sprintf("[%s] (%s) %s\n",
			e.At.Format("2006-01-02 15:04:05"), e.Kind, e.Message))
	}
	sb.WriteString("=" + strings.Repeat("=", 75) + "\n")
	return sb.String()
}

const qosLogMax = 200

func (m *Manager) persistQoSLogLocked() {
	if m.st == nil {
		return
	}
	var sb strings.Builder
	for _, e := range m.qosLog {
		sb.WriteString(e.At.Format(time.RFC3339))
		sb.WriteByte('|')
		sb.WriteString(e.Kind)
		sb.WriteByte('|')
		sb.WriteString(strings.ReplaceAll(e.Message, "\n", " "))
		sb.WriteByte('\n')
	}
	_ = m.st.SetSetting(KeyQoSLog, sb.String())
}

func (m *Manager) loadQoSLog() {
	if m.st == nil {
		return
	}
	raw, ok, err := m.st.GetSetting(KeyQoSLog)
	if err != nil || !ok || raw == "" {
		return
	}
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "|", 3)
		if len(parts) < 3 {
			continue
		}
		at, _ := time.Parse(time.RFC3339, parts[0])
		m.qosLog = append(m.qosLog, QoSEvent{At: at, Kind: parts[1], Message: parts[2]})
	}
	if len(m.qosLog) > qosLogMax {
		m.qosLog = m.qosLog[len(m.qosLog)-qosLogMax:]
	}
}

// ---- 测试 Ntfy ----

// TestNtfy 发一条测试通知（面板「发送测试通知」按钮 / CLI --test-ntfy）。
func (m *Manager) TestNtfy() error {
	cfg := m.LoadConfigCached()
	if !cfg.NtfyEnabled {
		return fmt.Errorf("未启用 Ntfy 通知")
	}
	if cfg.NtfyTopic == "" {
		return fmt.Errorf("未配置 Ntfy topic")
	}
	title := "✅ LightCat 重拨管家测试通知"
	body := fmt.Sprintf(`### ✅ LightCat 重拨管家测试通知
> **这是一条测试消息，说明 Ntfy 通道已经打通。**

- **服务器**: %s
- **Topic**: %s
- **发送时间**: %s`,
		cfg.NtfyServer, cfg.NtfyTopic, time.Now().Format("2006-01-02 15:04:05"))
	return m.ntfy.post(cfg.NtfyServer, cfg.NtfyTopic, cfg.NtfyToken, title, body, 3,
		[]string{"white_check_mark", "bell"})
}
