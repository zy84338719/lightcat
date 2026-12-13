// Package redial 是「重拨管家」编排层：把光猫重拨（换公网 IP）做成
// 可手动触发、可定时、可被 UDP QoS 监测自动触发的后台能力，并把结果
// 写进告警库 / 推 Ntfy。
//
// 对齐参考实现 luci-app-modem-redial（OpenWrt LuCI 插件）的行为口径：
//   - 三步重拨：Manual → 等待 → AlwaysOn，失败强制回滚，绝不卡在断网态；
//   - UDP 探测（DNS/STUN/NTP）连续全不通才判定 QoS 阻断，带冷却避让；
//   - Ntfy Markdown 推送（手动/定时/QoS/失败 四类事件可分别开关）；
//   - 单飞互斥：同一台设备同一时刻只允许一个重拨在跑。
//
// 设计取舍（与 LuCI 版的差异，都是有意的）：
//   - 配置进 settings 表而不是 UCI，面板上改完即存；
//   - 日志进内存环形缓冲（面板轮询），不写 Flash；
//   - 多设备：手动重拨按设备；QoS 监测与定时重拨绑定「主重拨设备」
//     （家庭场景通常只有一台出口光猫）。
package redial

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/oekit/concurrency/loop"
	"github.com/oekit/concurrency/retry"
	"github.com/zy84338719/lightcat/internal/ontweb"
	"github.com/zy84338719/lightcat/internal/store"
)

// settings 键（面板设置页读写，与 internal/web 对齐）。
const (
	KeyEnabled       = "redial_enabled"        // 总开关
	KeyWANName       = "redial_wan"            // 默认 WAN 名称子串
	KeyPauseSec      = "redial_pause_sec"      // Manual 后等待秒数
	KeyPrimaryDevice = "redial_primary_device" // QoS/定时绑定的设备 id
	KeyCronEnabled   = "redial_cron_enabled"
	KeyCronSpec      = "redial_cron_spec" // 5 段 cron，如 0 4 * * *

	KeyQoSEnabled   = "redial_qos_enabled"
	KeyQoSInterval  = "redial_qos_interval_sec"
	KeyQoSThreshold = "redial_qos_fail_threshold"
	KeyQoSCooldown  = "redial_qos_cooldown_sec"
	KeyQoSTargets   = "redial_qos_targets" // 逗号/空白分隔 host:port

	KeyNtfyEnabled  = "redial_ntfy_enabled"
	KeyNtfyServer   = "redial_ntfy_server"
	KeyNtfyTopic    = "redial_ntfy_topic"
	KeyNtfyToken    = "redial_ntfy_token"
	KeyNtfyOnManual = "redial_ntfy_on_manual"
	KeyNtfyOnCron   = "redial_ntfy_on_cron"
	KeyNtfyOnQoS    = "redial_ntfy_on_qos"
	KeyNtfyOnFail   = "redial_ntfy_on_fail"

	// KeyQoSLog 是 QoS 触发历史（持久化，重启不丢；对齐参考实现的独立日志文件）。
	KeyQoSLog = "redial_qos_log"
)

// 默认值（与 luci-app-modem-redial 的 UCI 默认一致）。
const (
	DefaultPauseSec      = 3
	DefaultCronSpec      = "0 4 * * *"
	DefaultQoSInterval   = 60
	DefaultQoSThreshold  = 2
	DefaultQoSCooldown   = 180
	DefaultNtfyServer    = "https://ntfy.sh"
	DefaultUdpTimeout    = 1500 * time.Millisecond
	DefaultNtfySettleSec = 10
)

// DefaultQoSTargets 高敏 UDP 探测目标（DNS 53 / STUN 3478 / NTP 123）。
var DefaultQoSTargets = []string{
	"223.5.5.5:53",
	"119.29.29.29:53",
	"180.76.76.76:53",
	"114.114.114.114:53",
	"stun.miwifi.com:3478",
	"ntp.aliyun.com:123",
}

// TriggerSource 是一次重拨的触发来源。
type TriggerSource string

const (
	TriggerManual TriggerSource = "manual"
	TriggerCron   TriggerSource = "cron"
	TriggerQoS    TriggerSource = "qos"
)

// Config 是运行期读到的一份配置快照。
type Config struct {
	Enabled       bool
	WANName       string
	PauseSec      int
	PrimaryDevice string
	CronEnabled   bool
	CronSpec      string

	QoSEnabled   bool
	QoSInterval  int
	QoSThreshold int
	QoSCooldown  int
	QoSTargets   []string

	NtfyEnabled  bool
	NtfyServer   string
	NtfyTopic    string
	NtfyToken    string
	NtfyOnManual bool
	NtfyOnCron   bool
	NtfyOnQoS    bool
	NtfyOnFail   bool
}

// LoadConfig 从 settings 表读配置（缺省用默认值）。
func LoadConfig(st *store.Store) Config {
	get := func(k string) string {
		if st == nil {
			return ""
		}
		v, _, err := st.GetSetting(k)
		if err != nil {
			return ""
		}
		return v
	}
	getBool := func(k string, def bool) bool {
		v := strings.TrimSpace(get(k))
		if v == "" {
			return def
		}
		return v == "1" || strings.EqualFold(v, "true") || v == "on"
	}
	getInt := func(k string, def int) int {
		return ontweb.ParseInt(get(k), def)
	}
	cfg := Config{
		Enabled:       getBool(KeyEnabled, false),
		WANName:       strings.TrimSpace(get(KeyWANName)),
		PauseSec:      getInt(KeyPauseSec, DefaultPauseSec),
		PrimaryDevice: strings.TrimSpace(get(KeyPrimaryDevice)),
		CronEnabled:   getBool(KeyCronEnabled, false),
		CronSpec:      strings.TrimSpace(get(KeyCronSpec)),
		QoSEnabled:    getBool(KeyQoSEnabled, false),
		QoSInterval:   getInt(KeyQoSInterval, DefaultQoSInterval),
		QoSThreshold:  getInt(KeyQoSThreshold, DefaultQoSThreshold),
		QoSCooldown:   getInt(KeyQoSCooldown, DefaultQoSCooldown),
		NtfyEnabled:   getBool(KeyNtfyEnabled, false),
		NtfyServer:    strings.TrimSpace(get(KeyNtfyServer)),
		NtfyTopic:     strings.TrimSpace(get(KeyNtfyTopic)),
		NtfyToken:     strings.TrimSpace(get(KeyNtfyToken)),
		NtfyOnManual:  getBool(KeyNtfyOnManual, true),
		NtfyOnCron:    getBool(KeyNtfyOnCron, true),
		NtfyOnQoS:     getBool(KeyNtfyOnQoS, true),
		NtfyOnFail:    getBool(KeyNtfyOnFail, true),
	}
	if cfg.CronSpec == "" {
		cfg.CronSpec = DefaultCronSpec
	}
	if cfg.QoSInterval < 5 {
		cfg.QoSInterval = DefaultQoSInterval
	}
	if cfg.QoSThreshold < 1 {
		cfg.QoSThreshold = DefaultQoSThreshold
	}
	if cfg.QoSCooldown < 10 {
		cfg.QoSCooldown = DefaultQoSCooldown
	}
	if cfg.NtfyServer == "" {
		cfg.NtfyServer = DefaultNtfyServer
	}
	targets := strings.TrimSpace(get(KeyQoSTargets))
	if targets == "" {
		cfg.QoSTargets = append([]string(nil), DefaultQoSTargets...)
	} else {
		for _, t := range strings.FieldsFunc(targets, func(r rune) bool {
			return r == ',' || r == ' ' || r == ';' || r == '\n' || r == '\t'
		}) {
			t = strings.TrimSpace(t)
			if t != "" {
				cfg.QoSTargets = append(cfg.QoSTargets, t)
			}
		}
	}
	return cfg
}

// LoadConfigCached 带短 TTL 的配置读取（后台循环用）。
// 面板保存后最多 5 秒生效；一次查询足够覆盖多个 tick。
// OpenWrt 场景（Options.UCIPath 有值）以 UCI 为准 —— LuCI 改完配置，
// 重启服务或等 TTL 过期即生效。
func (m *Manager) LoadConfigCached() Config {
	if m.st == nil && m.uciPath == "" {
		return LoadConfig(nil)
	}
	m.cfgMu.Lock()
	if m.cfgTTL <= 0 {
		m.cfgTTL = 5 * time.Second
	}
	if !m.cfgAt.IsZero() && time.Since(m.cfgAt) < m.cfgTTL {
		c := m.cfgCache
		m.cfgMu.Unlock()
		return c
	}
	m.cfgMu.Unlock()
	cfg, _, _ := LoadConfigWith(m.st, m.uciPath)
	m.cfgMu.Lock()
	m.cfgCache = cfg
	m.cfgAt = time.Now()
	m.cfgMu.Unlock()
	return cfg
}

// InvalidateConfig 让下一次 LoadConfigCached 立刻重读（面板保存设置后调用）。
func (m *Manager) InvalidateConfig() {
	m.cfgMu.Lock()
	m.cfgAt = time.Time{}
	m.cfgMu.Unlock()
}

// Dialer 抽象 ontweb 客户端构造，便于测试注入假光猫。
type Dialer func(base, user, pass string) (RedialClient, error)

// RedialClient 是重拨需要的最小客户端接口（*ontweb.Client 满足）。
type RedialClient interface {
	RedialWAN(opt ontweb.RedialOptions) ontweb.RedialResult
}

// ontwebDialer 是生产用的构造器。
func ontwebDialer(base, user, pass string) (RedialClient, error) {
	return ontweb.New(base, user, pass)
}

// DeviceCreds 是设备的 Web 通道凭据（从启动配置/环境读，与 ontweb 轮询共用）。
type DeviceCreds struct {
	URL  string
	User string
	Pass string
}

// Manager 编排手动/定时/QoS 三种重拨，写日志环、发 Ntfy、记告警。
type Manager struct {
	st     *store.Store
	log    *slog.Logger
	dial   Dialer
	creds  DeviceCreds
	alerts AlertSink
	ntfy   *NtfySender

	mu            sync.Mutex
	running       map[string]bool // deviceID key → 是否在跑
	cooldownUntil time.Time       // QoS 探测避让
	logs          *LogBuffer

	// lastCronFire 记录每个 cron 表达式上次触发的分钟，防同分钟重复跑。
	lastCronFire map[string]string

	// stCache 是 WAN 状态 5 秒短缓存（状态卡片）。
	stCache statusCache
	// dialWAN 可替换的状态查询客户端构造（测试用）。
	dialWAN func(base, user, pass string) (StatusClient, error)

	// qosMu / qosLog 是 QoS 触发历史（持久化）。
	qosMu  sync.Mutex
	qosLog []QoSEvent

	// cfgMu / cfgCache：LoadConfig 每轮 tick 都打库太浪费（QoS 每 60s、cron 每 30s），
	// 缓存 5 秒即可；写设置后 5 秒内生效，对这类低频配置完全够用。
	cfgMu    sync.Mutex
	cfgCache Config
	cfgAt    time.Time
	cfgTTL   time.Duration

	// uciPath 非空时配置以 UCI 为准（OpenWrt 场景，见 LoadConfigWith）。
	uciPath string
}

// AlertSink 是告警落库接口（避免与 internal/alert 循环依赖，由 main 注入）。
type AlertSink interface {
	RaiseRedial(deviceID int64, serial, model, kind, message string) error
}

// Options 构造 Manager。
type Options struct {
	Store   *store.Store
	Log     *slog.Logger
	Dial    Dialer
	Creds   DeviceCreds
	Alerts  AlertSink
	LogSize int
	// UCIPath 是 OpenWrt 的 UCI 配置文件（非空且文件存在时，
	// 配置以 UCI 为准、settings 表回退 —— 见 LoadConfigWith）。
	// 完整 LightCat 面板场景留空即可，配置走 settings 表。
	UCIPath string
}

// New 构造 Manager。
func New(opt Options) *Manager {
	if opt.Log == nil {
		opt.Log = slog.Default()
	}
	if opt.Dial == nil {
		opt.Dial = ontwebDialer
	}
	if opt.LogSize <= 0 {
		opt.LogSize = 500
	}
	m := &Manager{
		st:           opt.Store,
		log:          opt.Log,
		dial:         opt.Dial,
		creds:        opt.Creds,
		alerts:       opt.Alerts,
		ntfy:         NewNtfySender(opt.Log),
		uciPath:      opt.UCIPath,
		running:      map[string]bool{},
		logs:         NewLogBuffer(opt.LogSize),
		lastCronFire: map[string]string{},
	}
	m.cfgTTL = 5 * time.Second
	m.loadQoSLog()
	return m
}

// Logs 暴露日志缓冲（面板轮询）。
func (m *Manager) Logs() *LogBuffer { return m.logs }

// IsRunning 该设备是否正在重拨。
func (m *Manager) IsRunning(deviceID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.running[deviceID]
}

// CooldownRemaining QoS 冷却剩余秒数（0 = 不在冷却）。
func (m *Manager) CooldownRemaining() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	d := time.Until(m.cooldownUntil)
	if d <= 0 {
		return 0
	}
	return int(d.Seconds()) + 1
}

func (m *Manager) setCooldown(sec int) {
	if sec < 10 {
		sec = DefaultQoSCooldown
	}
	m.mu.Lock()
	m.cooldownUntil = time.Now().Add(time.Duration(sec) * time.Second)
	m.mu.Unlock()
}

// Request 是一次重拨请求。
type Request struct {
	DeviceID int64
	Serial   string
	Model    string
	// Base/User/Pass 是光猫 Web 地址与普通账号；空则回落 Manager.Creds。
	Base, User, Pass string
	WANName          string
	PauseSec         int
	Source           TriggerSource
	ExtraInfo        string
	// SkipNotify 测试用：跳过 Ntfy。
	SkipNotify bool
}

// Run 执行一次重拨（单飞）。返回结果与错误（业务失败也在 Result.FailReason）。
func (m *Manager) Run(ctx context.Context, req Request) (ontweb.RedialResult, error) {
	cfg := m.LoadConfigCached()
	deviceID := req.DeviceID
	key := strconv.FormatInt(deviceID, 10)
	if deviceID == 0 {
		key = req.Base
	}

	m.mu.Lock()
	if m.running[key] {
		m.mu.Unlock()
		return ontweb.RedialResult{}, fmt.Errorf("该设备已有重拨任务在执行")
	}
	m.running[key] = true
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		delete(m.running, key)
		m.mu.Unlock()
		// 重拨结束后继续冷却，给新 IP 稳定留时间（与参考实现一致）
		m.setCooldown(cfg.QoSCooldown)
	}()

	base := req.Base
	if base == "" {
		base = m.creds.URL
	}
	user := req.User
	if user == "" {
		user = m.creds.User
	}
	pass := req.Pass
	if pass == "" {
		pass = m.creds.Pass
	}
	if base == "" {
		return ontweb.RedialResult{}, fmt.Errorf("未配置光猫地址")
	}
	wan := req.WANName
	if wan == "" {
		wan = cfg.WANName
	}
	pause := req.PauseSec
	if pause <= 0 {
		pause = cfg.PauseSec
	}

	// 重拨开始即进入冷却，QoS 监测避让
	m.setCooldown(cfg.QoSCooldown)

	srcDesc := map[TriggerSource]string{
		TriggerManual: "手动触发",
		TriggerCron:   "定时任务",
		TriggerQoS:    "QoS 阻断触发",
	}[req.Source]
	if srcDesc == "" {
		srcDesc = "手动触发"
	}
	m.logs.Reset(key)
	m.logs.Append(key, fmt.Sprintf("开始执行光猫重新拨号任务 (目标: %s, 来源: %s)", wan, srcDesc))
	if req.ExtraInfo != "" {
		m.logs.Append(key, "触发原因: "+req.ExtraInfo)
	}

	client, err := m.dial(base, user, pass)
	if err != nil {
		res := ontweb.RedialResult{FailReason: err.Error(), WANName: wan}
		m.finish(req, cfg, res)
		return res, err
	}

	// ctx 取消时尽量别打断重拨中间态；只在进入前检查
	select {
	case <-ctx.Done():
		res := ontweb.RedialResult{FailReason: "已取消", WANName: wan}
		m.finish(req, cfg, res)
		return res, ctx.Err()
	default:
	}

	res := client.RedialWAN(ontweb.RedialOptions{
		WANName:      wan,
		PauseSeconds: pause,
		Log: func(step string) {
			m.logs.Append(key, step)
			m.log.Info("redial", "device", key, "step", step)
		},
	})
	m.finish(req, cfg, res)
	return res, nil
}

// finish 统一收尾：告警 + Ntfy。
func (m *Manager) finish(req Request, cfg Config, res ontweb.RedialResult) {
	serial := req.Serial
	if serial == "" {
		serial = strconv.FormatInt(req.DeviceID, 10)
	}
	kind := "redial_ok"
	msg := fmt.Sprintf("重拨换 IP 成功：%s → %s（耗时 %s）", res.OldIP, res.NewIP, res.Elapsed.Round(time.Second))
	if !res.Success {
		kind = "redial_fail"
		msg = "重拨换 IP 失败：" + res.FailReason
		if res.Recovered {
			msg += "（已紧急回滚 AlwaysOn）"
		}
	}
	if m.alerts != nil {
		if err := m.alerts.RaiseRedial(req.DeviceID, serial, req.Model, kind, msg); err != nil {
			m.log.Warn("redial alert 落库失败", "err", err)
		}
	}
	if req.SkipNotify {
		return
	}
	m.maybeNtfy(cfg, req.Source, res)
}

func (m *Manager) maybeNtfy(cfg Config, src TriggerSource, res ontweb.RedialResult) {
	if !cfg.NtfyEnabled || cfg.NtfyTopic == "" {
		return
	}
	want := false
	switch {
	case !res.Success && cfg.NtfyOnFail:
		want = true
	case res.Success && src == TriggerManual && cfg.NtfyOnManual:
		want = true
	case res.Success && src == TriggerCron && cfg.NtfyOnCron:
		want = true
	case res.Success && src == TriggerQoS && cfg.NtfyOnQoS:
		want = true
	}
	if !want {
		return
	}
	n := NtfyEvent{
		Server:    cfg.NtfyServer,
		Topic:     cfg.NtfyTopic,
		Token:     cfg.NtfyToken,
		Source:    src,
		Result:    res,
		SettleSec: DefaultNtfySettleSec,
	}
	// 异步发，不阻塞调用方（网络刚换 IP 可能慢）
	go func() {
		if err := m.ntfy.Send(n); err != nil {
			m.log.Warn("ntfy 推送失败", "err", err)
		}
	}()
}

// ---- UDP QoS 探测 ----

// ProbeResult 单目标探测结果。
type ProbeResult struct {
	Target string
	Proto  string
	OK     bool
	RTT    int // ms
	Msg    string
}

// ProbeRound 一轮全部目标的探测结果。
type ProbeRound struct {
	AllFailed   bool
	AnyOK       bool
	Working     string
	Results     []ProbeResult
	At          time.Time
	Consecutive int
	Threshold   int
	StatusNote  string
}

// ProbeOne 探测单个 host:port（DNS/STUN/NTP/裸 UDP）。
func ProbeOne(target string, timeout time.Duration) ProbeResult {
	if timeout <= 0 {
		timeout = DefaultUdpTimeout
	}
	host, portStr := target, "53"
	if i := strings.LastIndex(target, ":"); i > 0 {
		host, portStr = target[:i], target[i+1:]
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		return ProbeResult{Target: target, OK: false, Msg: "端口格式错误"}
	}
	var req []byte
	var proto string
	var check func(resp []byte) bool
	switch port {
	case 53:
		proto = "DNS"
		// 标准 A 查询 baidu.com，txid 0x4a4a
		req = []byte{0x4a, 0x4a, 0x01, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00}
		for _, p := range strings.Split("baidu.com", ".") {
			req = append(req, byte(len(p)))
			req = append(req, p...)
		}
		req = append(req, 0x00, 0x00, 0x01, 0x00, 0x01)
		check = func(resp []byte) bool {
			return len(resp) >= 12 && resp[0] == 0x4a && resp[1] == 0x4a
		}
	case 3478, 3479:
		proto = "STUN"
		// RFC 5389 Binding Request
		req = []byte{0x00, 0x01, 0x00, 0x00, 0x21, 0x12, 0xa4, 0x42}
		req = append(req, []byte("123456789012")...)
		check = func(resp []byte) bool {
			return len(resp) >= 20 && resp[0] == 0x01 && resp[1] == 0x01
		}
	case 123:
		proto = "NTP"
		req = make([]byte, 48)
		req[0] = 0x1b
		check = func(resp []byte) bool { return len(resp) >= 48 }
	default:
		proto = fmt.Sprintf("UDP-%d", port)
		req = []byte("PING\n")
		check = func(resp []byte) bool { return len(resp) > 0 }
	}

	start := time.Now()
	conn, err := net.DialTimeout("udp", net.JoinHostPort(host, portStr), timeout)
	if err != nil {
		return ProbeResult{Target: target, Proto: proto, OK: false, Msg: err.Error()}
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	if _, err := conn.Write(req); err != nil {
		return ProbeResult{Target: target, Proto: proto, OK: false, Msg: err.Error()}
	}
	buf := make([]byte, 512)
	n, err := conn.Read(buf)
	rtt := int(time.Since(start).Milliseconds())
	if err != nil {
		return ProbeResult{Target: target, Proto: proto, OK: false, RTT: 0, Msg: "超时无响应 (疑似阻断/丢包)"}
	}
	if !check(buf[:n]) {
		return ProbeResult{Target: target, Proto: proto, OK: false, RTT: rtt, Msg: "回复内容异常"}
	}
	return ProbeResult{Target: target, Proto: proto, OK: true, RTT: rtt, Msg: "正常响应"}
}

// ProbeAll 探测全部目标（quickExit: 任一成功即返回）。
func ProbeAll(targets []string, timeout time.Duration, quickExit bool) ProbeRound {
	round := ProbeRound{At: time.Now(), AllFailed: true}
	for _, t := range targets {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		r := ProbeOne(t, timeout)
		round.Results = append(round.Results, r)
		if r.OK {
			round.AnyOK = true
			round.AllFailed = false
			round.Working = t
			if quickExit {
				break
			}
		}
	}
	if len(round.Results) == 0 {
		round.AllFailed = true
		round.AnyOK = false
	}
	return round
}

// ---- 后台循环：定时重拨 + QoS 监测 ----

// Start 启动后台循环（定时 + QoS），ctx 取消即退出。
func (m *Manager) Start(ctx context.Context) {
	go m.loopCron(ctx)
	go m.loopQoS(ctx)
}

// loopCron 定时重拨的周期循环。
//
// 交给 oekit/concurrency/loop：一次重拨要走完 Manual → 等待 → AlwaysOn →
// 等新 IP（约 20 秒），IntervalAfterCompletion 让跑完再计时 30 秒，不叠 tick；
// 单轮 panic 不带走循环；Wait 让停机排水等到在飞的重拨结束。
func (m *Manager) loopCron(ctx context.Context) {
	l := loop.Run(ctx, loop.Config{
		Interval:     30 * time.Second,
		IntervalMode: loop.IntervalAfterCompletion,
		Name:         "redial-cron",
	}, func(ctx context.Context) {
		m.tickCron(ctx, time.Now())
	})
	l.Wait()
}

func (m *Manager) tickCron(ctx context.Context, now time.Time) {
	cfg := m.LoadConfigCached()
	if !cfg.Enabled || !cfg.CronEnabled || cfg.PrimaryDevice == "" {
		return
	}
	if !matchCron(cfg.CronSpec, now) {
		return
	}
	minuteKey := now.Format("2006-01-02 15:04")
	m.mu.Lock()
	if m.lastCronFire[cfg.CronSpec] == minuteKey {
		m.mu.Unlock()
		return
	}
	m.lastCronFire[cfg.CronSpec] = minuteKey
	m.mu.Unlock()

	m.log.Info("定时重拨触发", "spec", cfg.CronSpec, "device", cfg.PrimaryDevice)
	pid, _ := strconv.ParseInt(cfg.PrimaryDevice, 10, 64)
	_, _ = m.Run(ctx, Request{
		DeviceID: pid,
		Source:   TriggerCron,
		WANName:  cfg.WANName,
		PauseSec: cfg.PauseSec,
	})
}

func (m *Manager) loopQoS(ctx context.Context) {
	var consecutive int
	interval := time.Duration(DefaultQoSInterval) * time.Second
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			cfg := m.LoadConfigCached()
			// 配置改了就重设 ticker 间隔
			if cfg.QoSInterval >= 5 {
				want := time.Duration(cfg.QoSInterval) * time.Second
				if want != interval {
					interval = want
					t.Reset(interval)
				}
			}
			if !cfg.Enabled || !cfg.QoSEnabled {
				consecutive = 0
				continue
			}
			if rem := m.CooldownRemaining(); rem > 0 {
				m.log.Debug("QoS 监测冷却避让", "remain", rem)
				continue
			}
			round := ProbeAll(cfg.QoSTargets, DefaultUdpTimeout, false)
			round.Threshold = cfg.QoSThreshold
			if round.AnyOK {
				if consecutive > 0 {
					m.log.Info("UDP 连通性已恢复", "working", round.Working)
					m.AppendQoSLog("recover", fmt.Sprintf("UDP 连通性已恢复（首通节点 %s）", round.Working))
				}
				consecutive = 0
				round.Consecutive = 0
				round.StatusNote = "通讯正常"
				m.logs.SetQoS(round)
				continue
			}
			consecutive++
			round.Consecutive = consecutive
			round.StatusNote = "疑似被运营商阻断"
			m.logs.SetQoS(round)
			m.log.Warn("UDP 探测全部失败", "consecutive", consecutive, "threshold", cfg.QoSThreshold)
			if consecutive < cfg.QoSThreshold {
				continue
			}
			consecutive = 0
			if cfg.PrimaryDevice == "" {
				m.log.Warn("QoS 判定阻断但未配置主重拨设备，跳过自动重拨")
				m.AppendQoSLog("trigger", "判定 UDP QoS 阻断，但未配置主重拨设备，跳过自动重拨")
				continue
			}
			targetsDesc := strings.Join(cfg.QoSTargets, ", ")
			m.AppendQoSLog("trigger", fmt.Sprintf(
				"连续 %d 次探测所有 UDP 目标均不可达，判定遭遇运营商 QoS 限制/阻断 (%s)。开始自动重拨换 IP",
				cfg.QoSThreshold, targetsDesc))
			pid, _ := strconv.ParseInt(cfg.PrimaryDevice, 10, 64)
			res, err := m.Run(ctx, Request{
				DeviceID:  pid,
				Source:    TriggerQoS,
				WANName:   cfg.WANName,
				PauseSec:  cfg.PauseSec,
				ExtraInfo: fmt.Sprintf("连续 %d 次探测所有 UDP 目标均不可达 (%s)", cfg.QoSThreshold, targetsDesc),
			})
			if err != nil {
				m.AppendQoSLog("fail", "QoS 自动重拨执行异常: "+err.Error())
			} else if res.Success {
				m.AppendQoSLog("success", fmt.Sprintf("重拨换 IP 成功：%s → %s", res.OldIP, res.NewIP))
			} else {
				m.AppendQoSLog("fail", "重拨换 IP 失败: "+res.FailReason)
			}
		}
	}
}

// TestQoS 立即探测一轮（面板按钮）。
func (m *Manager) TestQoS() ProbeRound {
	cfg := m.LoadConfigCached()
	round := ProbeAll(cfg.QoSTargets, DefaultUdpTimeout, false)
	round.Threshold = cfg.QoSThreshold
	round.Consecutive = 0
	round.StatusNote = "手动探测一轮"
	m.logs.SetQoS(round)
	return round
}

// ---- cron 解析（5 段：分 时 日 月 周）----

// matchCron 判断 now 是否命中 5 段 cron 表达式。字段支持 * , - / 与数字。
// 够用即可，不引入第三方 cron 库（单二进制零依赖）。
func matchCron(spec string, now time.Time) bool {
	fields := strings.Fields(spec)
	if len(fields) != 5 {
		return false
	}
	min, hour, dom, mon, dow := now.Minute(), now.Hour(), now.Day(), int(now.Month()), int(now.Weekday())
	return matchField(fields[0], min, 0, 59) &&
		matchField(fields[1], hour, 0, 23) &&
		matchField(fields[2], dom, 1, 31) &&
		matchField(fields[3], mon, 1, 12) &&
		matchField(fields[4], dow, 0, 6)
}

func matchField(field string, val, lo, hi int) bool {
	field = strings.TrimSpace(field)
	if field == "*" || field == "?" {
		return true
	}
	for _, part := range strings.Split(field, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		step := 1
		if i := strings.Index(part, "/"); i >= 0 {
			n, err := strconv.Atoi(part[i+1:])
			if err != nil || n <= 0 {
				return false
			}
			step = n
			part = part[:i]
		}
		lo2, hi2 := lo, hi
		if part != "*" {
			if i := strings.Index(part, "-"); i >= 0 {
				a, err1 := strconv.Atoi(part[:i])
				b, err2 := strconv.Atoi(part[i+1:])
				if err1 != nil || err2 != nil {
					return false
				}
				lo2, hi2 = a, b
			} else {
				n, err := strconv.Atoi(part)
				if err != nil {
					return false
				}
				lo2, hi2 = n, n
			}
		}
		if val >= lo2 && val <= hi2 && (val-lo2)%step == 0 {
			return true
		}
	}
	return false
}

// ---- Ntfy ----

// NtfyEvent 是一条 Ntfy 推送。
type NtfyEvent struct {
	Server    string
	Topic     string
	Token     string
	Source    TriggerSource
	Result    ontweb.RedialResult
	SettleSec int
}

// NtfySender 发 Ntfy（Markdown body，与参考实现协议一致）。
type NtfySender struct {
	log *slog.Logger
	hc  *http.Client
}

// NewNtfySender 构造。
func NewNtfySender(log *slog.Logger) *NtfySender {
	if log == nil {
		log = slog.Default()
	}
	return &NtfySender{
		log: log,
		// 与 luci-app-modem-redial 一致：自建 ntfy 常见自签证书，关闭 TLS 校验。
		// 超时收紧到 10s，失败重试 2 次。
		hc: &http.Client{
			Timeout: 10 * time.Second,
			Transport: &http.Transport{
				TLSHandshakeTimeout: 5 * time.Second,
				TLSClientConfig: &tls.Config{
					InsecureSkipVerify: true, //nolint:gosec // 自签 ntfy；与参考实现同口径
				},
			},
		},
	}
}

// Send 发送一条 Ntfy。网络刚切换时先等 settle 秒（参考实现 10s 缓冲）。
func (s *NtfySender) Send(ev NtfyEvent) error {
	if ev.SettleSec > 0 {
		time.Sleep(time.Duration(ev.SettleSec) * time.Second)
	}
	title, body, priority, tags := buildNtfyMessage(ev)
	return s.post(ev.Server, ev.Topic, ev.Token, title, body, priority, tags)
}

func (s *NtfySender) post(server, topic, token, title, body string, priority int, tags []string) error {
	server = strings.TrimRight(strings.TrimSpace(server), "/")
	topic = strings.Trim(strings.TrimSpace(topic), "/")
	if server == "" || topic == "" {
		return fmt.Errorf("ntfy 服务器或 topic 为空")
	}
	u := fmt.Sprintf("%s/%s?title=%s&priority=%d&markdown=yes&tags=%s",
		server, topic, url.QueryEscape(title), priority, url.QueryEscape(strings.Join(tags, ",")))
	// oekit retry：指数退避 + 比例抖动（固定抖动在高档占比趋零，打散不了风暴）
	return retry.Do(context.Background(), retry.Config{
		Attempts:    2,
		Delay:       3 * time.Second,
		MaxDelay:    10 * time.Second,
		Exponential: true,
		JitterRatio: 0.3,
		Retryable:   func(err error) bool { return err != nil },
	}, func(attempt int) error {
		req, err := http.NewRequest(http.MethodPost, u, strings.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "text/markdown; charset=utf-8")
		req.Header.Set("Title", title) // 简化：不强制 RFC2047，ntfy 也收 UTF-8
		req.Header.Set("Priority", strconv.Itoa(priority))
		req.Header.Set("Markdown", "yes")
		req.Header.Set("Tags", strings.Join(tags, ","))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		req.Header.Set("User-Agent", "LightCat-Redial/Ntfy")
		resp, err := s.hc.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		switch resp.StatusCode {
		case 200, 201, 204:
			return nil
		default:
			return fmt.Errorf("ntfy HTTP %d", resp.StatusCode)
		}
	})
}

func buildNtfyMessage(ev NtfyEvent) (title, body string, priority int, tags []string) {
	res := ev.Result
	ts := time.Now().Format("2006-01-02 15:04:05")
	ipChange := "*(已更换)*"
	if res.NewIP == res.OldIP {
		ipChange = "*(未更换)*"
	}
	switch {
	case !res.Success:
		title = "🚨 光猫重拨换 IP 失败"
		priority = 5
		tags = []string{"warning", "rotating_light", "x"}
		body = fmt.Sprintf(`### 🚨 光猫重拨换 IP 失败
> **重拨流程异常，请检查光猫连接或密码**

- **触发来源**: %s
- **目标 WAN**: `+"`%s`"+`
- **失败原因**: %s
- **安全状态**: %s
- **发生时间**: %s`,
			sourceLabel(ev.Source), res.WANName, res.FailReason,
			boolLine(res.Recovered, "已执行 AlwaysOn 回滚恢复", "未进入 Manual 或已恢复"),
			ts)
	case ev.Source == TriggerQoS:
		title = "🚨 UDP QoS 阻断已解除并换新 IP"
		priority = 4
		tags = []string{"rotating_light", "arrows_counterclockwise", "shield"}
		body = fmt.Sprintf(`### 🚨 UDP QoS 阻断已解除并换新 IP
> **检测到运营商 UDP QoS 阻断，已自动重新拨号换 IP 恢复！**

- **触发来源**: %s
- **重拨耗时**: `+"`%d 秒`"+`
- **重拨前 IP**: `+"`%s`"+`
- **重拨后 IP**: `+"`%s` %s"+`
- **发生时间**: %s`,
			sourceLabel(ev.Source), int(res.Elapsed.Seconds()), res.OldIP, res.NewIP, ipChange, ts)
	case ev.Source == TriggerCron:
		title = "🕒 光猫定时重拨换 IP 完成"
		priority = 2
		tags = []string{"alarm_clock", "arrows_counterclockwise"}
		body = fmt.Sprintf(`### 🕒 光猫定时重拨换 IP 完成
> **计划任务定时重拨换 IP 成功！**

- **目标 WAN**: `+"`%s`"+`
- **重拨耗时**: `+"`%d 秒`"+`
- **重拨前 IP**: `+"`%s`"+`
- **重拨后 IP**: `+"`%s` %s"+`
- **发生时间**: %s`,
			res.WANName, int(res.Elapsed.Seconds()), res.OldIP, res.NewIP, ipChange, ts)
	default:
		title = "⚡ 光猫手动重拨换 IP 完成"
		priority = 3
		tags = []string{"zap", "arrows_counterclockwise", "white_check_mark"}
		body = fmt.Sprintf(`### ⚡ 光猫手动重拨换 IP 完成
> **手动触发重拨换 IP 成功！**

- **目标 WAN**: `+"`%s`"+`
- **重拨耗时**: `+"`%d 秒`"+`
- **重拨前 IP**: `+"`%s`"+`
- **重拨后 IP**: `+"`%s` %s"+`
- **发生时间**: %s`,
			res.WANName, int(res.Elapsed.Seconds()), res.OldIP, res.NewIP, ipChange, ts)
	}
	return title, body, priority, tags
}

func sourceLabel(s TriggerSource) string {
	switch s {
	case TriggerManual:
		return "手动触发"
	case TriggerCron:
		return "定时任务"
	case TriggerQoS:
		return "QoS 阻断触发"
	default:
		return string(s)
	}
}

func boolLine(ok bool, yes, no string) string {
	if ok {
		return yes
	}
	return no
}

// ---- 日志环形缓冲 ----

// LogBuffer 是每台设备的重拨日志环 + 最近一轮 QoS 看板。
type LogBuffer struct {
	mu    sync.Mutex
	size  int
	dev   map[string][]string
	qos   ProbeRound
	qosAt time.Time
}

// NewLogBuffer 构造。
func NewLogBuffer(size int) *LogBuffer {
	if size <= 0 {
		size = 500
	}
	return &LogBuffer{size: size, dev: map[string][]string{}}
}

// Append 追加一行。
func (b *LogBuffer) Append(deviceID, line string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.dev[deviceID] = append(b.dev[deviceID], fmt.Sprintf("[%s] %s", time.Now().Format("2006-01-02 15:04:05"), line))
	if len(b.dev[deviceID]) > b.size {
		b.dev[deviceID] = b.dev[deviceID][len(b.dev[deviceID])-b.size:]
	}
}

// Reset 开始一次新任务前清空该设备日志。
func (b *LogBuffer) Reset(deviceID string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.dev[deviceID] = nil
}

// Lines 返回该设备全部日志行。
func (b *LogBuffer) Lines(deviceID string) []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]string, len(b.dev[deviceID]))
	copy(out, b.dev[deviceID])
	return out
}

// SetQoS 记录最近一轮 QoS 看板。
func (b *LogBuffer) SetQoS(r ProbeRound) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.qos = r
	b.qosAt = time.Now()
}

// QoS 返回最近一轮 QoS 看板。
func (b *LogBuffer) QoS() (ProbeRound, time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.qos, b.qosAt
}

// FormatQoS 渲染 QoS 看板文本（面板展示）。
func FormatQoS(r ProbeRound) string {
	var sb strings.Builder
	sb.WriteString("=" + strings.Repeat("=", 75) + "\n")
	sb.WriteString(fmt.Sprintf("[%s] UDP 连通性监测实时日志\n", r.At.Format("2006-01-02 15:04:05")))
	sb.WriteString(strings.Repeat("-", 76) + "\n")
	status := "✅ 通讯正常 (未遭遇 QoS 阻断)"
	if r.AllFailed {
		status = fmt.Sprintf("⚠️ 全部目标不可达！疑似遭遇运营商 UDP QoS 阻断 (连续失败: %d/%d)", r.Consecutive, r.Threshold)
	}
	if r.StatusNote != "" {
		status += " | " + r.StatusNote
	}
	sb.WriteString("当前状态: " + status + "\n")
	sb.WriteString(fmt.Sprintf("探测策略: 连续 %d 次全不通自动触发重拨换 IP\n", r.Threshold))
	sb.WriteString(strings.Repeat("-", 76) + "\n")
	sb.WriteString(fmt.Sprintf("%-24s %-8s %-10s %-6s %s\n", "目标节点", "协议", "延迟", "状态", "详情说明"))
	sb.WriteString(strings.Repeat("-", 76) + "\n")
	for _, row := range r.Results {
		rtt := "--"
		if row.OK {
			rtt = fmt.Sprintf("%d ms", row.RTT)
		}
		st := "❌ 阻断"
		if row.OK {
			st = "✅ 畅通"
		}
		sb.WriteString(fmt.Sprintf("%-24s %-8s %-10s %-6s %s\n", row.Target, row.Proto, rtt, st, row.Msg))
	}
	sb.WriteString("=" + strings.Repeat("=", 75) + "\n")
	return sb.String()
}

// MarshalJSON 让 ProbeRound 能直接进 API。
func (r ProbeRound) MarshalJSON() ([]byte, error) {
	type alias ProbeRound
	return json.Marshal(alias(r))
}
