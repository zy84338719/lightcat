// Package web 提供最小的查看界面与 JSON API。
//
// 刻意不引入任何前端构建链（无 npm/vite）：模板 + 一点原生 JS，
// 单二进制直接带着页面走。
package web

import (
	"bytes"
	"crypto/subtle"
	"embed"
	"encoding/json"
	stderrors "errors"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/oekit/pkg/errors"
	"github.com/zy84338719/lightcat/internal/i18n"
	"github.com/zy84338719/lightcat/internal/redial"
	"github.com/zy84338719/lightcat/internal/store"
)

//go:embed templates/*.html static/*
var assets embed.FS

// Controller 是 ACS 的控制能力，由 cwmp.Server 实现。
// 用接口是为了避免 web 包反向依赖 cwmp 包。
type Controller interface {
	// RequestRefresh 让设备重新上报基本信息。
	RequestRefresh(deviceID int64) error
	// FetchSubtree 枚举某个参数子树下的参数并把值取回来。
	FetchSubtree(deviceID int64, path string, exclude []string, max int) error
	// FetchWiFi 采集无线概况（看板上的 2.4G/5G 那一栏）。
	FetchWiFi(deviceID int64) error
	// FetchNames 只枚举参数名不取值（浏览参数树）。
	FetchNames(deviceID int64, path string, nextLevel bool) error
	// WakeDevice 主动唤醒设备（发 Connection Request），返回给用户看的一句话。
	WakeDevice(deviceID int64) (string, error)
	// Diagnose 下发一次 ping 诊断。iface 是可选承载接口（留空 = 设备自选）。
	Diagnose(deviceID int64, host string, count int, iface string) error
	// Reboot 下发一次重启（破坏性操作，界面上是红按钮 + 二次确认）。
	Reboot(deviceID int64) error
	// SetParameters 下发 SetParameterValues（改 WiFi 名字/密码/开关等）。
	SetParameters(deviceID int64, params []store.Param) error
	// EnqueueDownload 下发一次固件/配置文件（FR-11）。urlBase 是设备可达的
	// ACS 地址（文件 URL 用它拼）；delaySeconds 用于批量错峰。
	EnqueueDownload(deviceID, fileID int64, delaySeconds int, urlBase string) (int64, error)
	// CreateWAN 新建一条 WAN 连接（吸收自上游 go-acs）。
	CreateWAN(deviceID int64, plan store.WANPlan) error
	// DeleteWAN 删除一条 WAN 连接。
	DeleteWAN(deviceID int64, objectName string) error
	// SyncDeviceTime 按配置校准设备 NTP / 时区。
	SyncDeviceTime(deviceID int64) error
	// EnqueueConfigBackup 让设备把配置 Upload 到 ACS（备份/迁移）。
	EnqueueConfigBackup(deviceID int64, urlBase, filesDir string) (int64, error)
}

// Server 是界面服务。
type Server struct {
	store *store.Store
	ctrl  Controller
	tpls  map[string]*template.Template // 每种语言一套（`{{T "..."}}` 在解析期就绑好语言）
	opt   Options
	log   *slog.Logger
	// redial 是重拨管家（可空 = 未配置光猫地址时功能隐藏）。
	redial *redial.Manager
}

// kv 是详情页里的一行「字段 - 值」。
type kv struct {
	K string
	V string
}

// Register 把界面路由挂到 mux 上。
// Options 是 Register 的可选项。
type Options struct {
	// Auth 是面板凭据（nil = 不启用）。它是可在线更新的对象：
	// 改账号密码立即生效，只有监听端口才需要重启。
	Auth *Creds
	// Runtime 是**当前进程实际在用**的监听/账号值：设置页拿它跟“保存后使用”的值对照。
	Runtime RuntimeSettings
	// Log 用来记面板登录等安全事件（nil = 用 slog.Default()）。
	// 注意不是「nil = 不记」：Server 上的任何 s.log 调用都是无判空的，
	// 留 nil 等于埋一个只在特定路径上才触发的 nil 解引用崩溃。
	Log *slog.Logger
	// Restart 由 cmd/lightcat 注入：让面板上「立即重启服务」能真把服务重启起来。
	// nil = 没有这个能力（比如测试里），界面上会退回「自己去命令行重启」的说法。
	// 进程这一侧的事（换进程、systemd 托管、回滚）都在 cmd/lightcat 里，web 只管界面。
	Restart func() (RestartMode, error)
	// APIToken 是 /api 与 /metrics 的第二道门（FR-13）：脚本与 Prometheus 用
	// 「Authorization: Bearer <token>」访问，不需要面板登录态。空 = 关闭该通道，
	// /api 仍可用面板会话 cookie 访问。token 来自启动配置（-api-token），改它要重启。
	APIToken string
	// Redial 是重拨管家（手动/定时/QoS + Ntfy）。nil = 该功能块不出现。
	Redial *redial.Manager
}

// Version 是面板展示用的版本号。发版时改这一处。
//
// 为什么要它：出问题时用户截图里带着版本号，比口头描述「我用的是最新版」
// 可核对得多；升级前后也能一眼看出有没有换过。
const Version = "1.8.0"

// RestartMode 说明这次重启是用哪种方式完成的 —— 影响界面上怎么告诉用户
// 「接下来会发生什么」（systemd 拉起要等它几秒，自己起的新进程则是已经就绪）。
type RestartMode string

const (
	// RestartSystemd：进程干净退出，等 systemd（Restart=always）把它拉起来。
	RestartSystemd RestartMode = "systemd"
	// RestartSelf：自己起了新进程，新地址已经确认能访问。
	RestartSelf RestartMode = "self"
)

// Register 把面板路由挂到 mux 上。
func Register(mux *http.ServeMux, st *store.Store, ctrl Controller, opt Options) (*Server, error) {
	// 每种语言各解析一套模板：文案通过 {{T "..."}} 在解析期就绑定了语言，
	// 模板里不用每次渲染都做一次查找（也避免在模板里出现 call 之类的噪音）。
	tpls := make(map[string]*template.Template, len(i18n.Langs))
	for _, lang := range i18n.Langs {
		l := lang
		tpl, err := template.New("").Funcs(template.FuncMap{
			"icon":           icon,
			"fmtTime":        formatTime,
			"fmtTimeShort":   formatTimeShort,
			"uptime":         formatUptime,
			"dataModelLabel": dataModelLabel,
			"T": func(key string, args ...any) string {
				return i18n.T(l, key, args...)
			},
			// TS 翻译**后端拼出来的**字符串（任务结果、提示语、分组名…）：
			// 先精确查表，再用占位符做正则匹配，认不出就原样返回。
			"TS": func(text string) string {
				return i18n.TSmart(l, text)
			},
		}).ParseFS(assets, "templates/*.html")
		if err != nil {
			return nil, errors.Wrap(err, fmt.Sprintf("解析模板失败（%s）", l))
		}
		tpls[l] = tpl
	}

	// 兜底一个 logger：Server 上的 s.log.* 调用都不判空，留 nil 会在某个
	// 日志路径上变成 nil 解引用崩溃（单测只传 Options{} 时最容易踩到）。
	if opt.Log == nil {
		opt.Log = slog.Default()
	}
	s := &Server{store: st, ctrl: ctrl, tpls: tpls, opt: opt, log: opt.Log, redial: opt.Redial}

	// 面板这一套路由统一走鉴权（CWMP 那套在 main 里单独挂，不受影响）。
	// Guard 每次请求都读一遍当前凭据，所以设置页改完密码后立刻按新的校验。
	guard := func(h http.HandlerFunc) http.HandlerFunc {
		if opt.Auth == nil {
			return h
		}
		g := opt.Auth.Guard(h)
		return func(w http.ResponseWriter, r *http.Request) { g.ServeHTTP(w, r) }
	}

	// /api 与 /metrics 的第二道门：面板登录态（人）**或** Bearer API token
	//（脚本 / Prometheus）。token 比对用常量时间，防时序侧信道；没配 token
	// 就只剩登录态那道门，行为与从头一致。token 面板上可配（settings 表，
	// 优先于启动参数），每请求动态读 —— 改完立即生效。
	//
	// 配了 token 就必须校验，**不**因为面板账号没启用而放行：那会让「配了
	// token」看起来有防护、实际 /api 全网可读（含序列号、IP、全部参数）。
	// 没配 token 时才按「面板未开鉴权 = 本来就公开」处理，与部署时不开账号
	// 的既有语义一致。
	apiGuard := func(h http.HandlerFunc) http.HandlerFunc {
		inner := guard(h)
		return func(w http.ResponseWriter, r *http.Request) {
			cur := currentAPIToken(st, opt)
			if cur == "" {
				inner.ServeHTTP(w, r) // 没配 token：维持原有口径（面板开着就要登录态）
				return
			}
			// 配了 token 就必须校验：登录态或 Bearer 二者其一。
			//
			// 这里不能用 opt.Auth.LoggedIn(r) 判断「是否已登录」：面板未启用账号
			// 时它恒返回 true（Creds.Enabled 为假即视为已登录），分支永远进不去，
			// 于是「配了 token」实际不生效。改成直接看 cookie 是否能验签通过。
			if opt.Auth != nil && opt.Auth.LoggedInCookie(sessionCookieOf(r)) {
				h.ServeHTTP(w, r)
				return
			}
			if tok := bearerToken(r); tok != "" &&
				subtle.ConstantTimeCompare([]byte(tok), []byte(cur)) == 1 {
				h.ServeHTTP(w, r)
				return
			}
			writeJSONUnauthorized(w, "需要 Bearer token 或面板登录")
		}
	}

	// 登录页与退出登录不鉴权（否则进不去 / 出不来）
	mux.HandleFunc("GET /login", s.handleLoginPage)
	mux.HandleFunc("POST /login", s.handleLoginSubmit)
	mux.HandleFunc("POST /logout", s.handleLogout)
	mux.HandleFunc("GET /logout", s.handleLogout)

	// 静态资源**不在这里挂**：它已经改成 Hertz 原生路由（见 static.go 的
	// RegisterStaticRoutes），压得住 NewHertzEngine 的 "/*any" 兜底。
	// 这里保留一条兜底会让「原生路由没注册」这种错配悄悄变成「还能用」，
	// 正好丢掉 static_test.go 里那条反向验证；静态资源也不鉴权（登录页本身
	// 要用 style.css，而且里面没有业务数据），所以兜底不给它补鉴权。
	// 页面用 data-URI 图标，但浏览器仍会惯例性探测 /favicon.ico：给它同一个 SVG，
	// 免得每次都落进样式化 404 + WARN 日志噪音
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Header().Set("Cache-Control", "max-age=86400")
		_, _ = w.Write([]byte(faviconSVG))
	})

	mux.HandleFunc("GET /{$}", guard(s.handleIndex))
	mux.HandleFunc("GET /inventory", guard(s.handleInventory))
	mux.HandleFunc("GET /alerts", guard(s.handleAlerts))
	mux.HandleFunc("GET /presets", guard(s.handlePresets))
	mux.HandleFunc("POST /presets", guard(s.handlePresetCreate))
	mux.HandleFunc("POST /presets/{id}/toggle", guard(s.handlePresetToggle))
	mux.HandleFunc("POST /presets/{id}/delete", guard(s.handlePresetDelete))
	mux.HandleFunc("GET /firmware", guard(s.handleFirmware))
	mux.HandleFunc("POST /firmware/upload", guard(s.handleFirmwareUpload))
	mux.HandleFunc("POST /firmware/deploy", guard(s.handleFirmwareDeploy))
	mux.HandleFunc("POST /firmware/{id}/delete", guard(s.handleFirmwareDelete))
	// 取件端点**不鉴权**：设备没有面板登录态，靠随机名 + 库内登记放行（见 firmware.go）
	mux.HandleFunc("GET /files/{name}", FirmwareFileHandler(st, opt.Runtime.FilesDir))
	// 设备 Upload（配置备份）：CPE 把配置 POST 到这里
	mux.HandleFunc("POST /files/upload/{key}", ConfigUploadHandler(st, opt.Runtime.FilesDir, opt.Log))
	mux.HandleFunc("GET /settings", guard(s.handleSettings))
	mux.HandleFunc("GET /help", guard(s.handleHelp))
	mux.HandleFunc("POST /settings", guard(s.handleSettingsSave))
	// 监控对接的两份配置下载（与设置页同一套鉴权：登录管理员才能拿到，
	// 文件里会带上当前生效的 API Token）
	mux.HandleFunc("GET /settings/prometheus.yml", guard(s.handlePrometheusConfig))
	mux.HandleFunc("GET /settings/grafana-dashboard.json", guard(s.handleGrafanaDashboard))
	// 改完监听地址后「立即重启服务」：确认过才走这里（改端口必须重启才生效）
	mux.HandleFunc("POST /settings/restart", guard(s.handleSettingsRestart))
	mux.HandleFunc("GET /devices/{id}", guard(s.handleDevice))
	mux.HandleFunc("POST /devices/{id}/refresh", guard(s.handleRefresh))
	mux.HandleFunc("POST /devices/{id}/note", guard(s.handleDeviceNote))
	mux.HandleFunc("POST /devices/{id}/tags", guard(s.handleDeviceTags))
	mux.HandleFunc("POST /devices/{id}/diagnose", guard(s.handleDiagnose))
	mux.HandleFunc("POST /devices/{id}/wake", guard(s.handleWake))
	mux.HandleFunc("POST /devices/{id}/reboot", guard(s.handleReboot))
	mux.HandleFunc("POST /devices/{id}/delete", guard(s.handleDeviceDelete))
	mux.HandleFunc("POST /devices/{id}/fetch", guard(s.handleFetch))
	mux.HandleFunc("POST /devices/{id}/wifi", guard(s.handleWifi))
	mux.HandleFunc("GET /devices/{id}/wifi/{inst}", guard(s.handleWifiEdit))
	mux.HandleFunc("POST /devices/{id}/wifi/{inst}", guard(s.handleWifiSave))
	// WAN 增删改（吸收自上游 go-acs）
	mux.HandleFunc("POST /devices/{id}/wan", guard(s.handleWanSave))
	mux.HandleFunc("POST /devices/{id}/wan/add", guard(s.handleWanAdd))
	mux.HandleFunc("POST /devices/{id}/wan/delete", guard(s.handleWanDelete))
	// 配置备份（TR-069 Upload，设备把配置推到 ACS）
	mux.HandleFunc("POST /devices/{id}/config/backup", guard(s.handleConfigBackup))
	// 重拨管家（换公网 IP）
	mux.HandleFunc("POST /devices/{id}/redial", guard(s.handleRedial))
	mux.HandleFunc("GET /devices/{id}/redial/log", guard(s.handleRedialLog))
	mux.HandleFunc("POST /devices/{id}/redial/log/clear", guard(s.handleRedialClear))
	mux.HandleFunc("GET /devices/{id}/redial/status", guard(s.handleDeviceStatus))
	mux.HandleFunc("POST /devices/{id}/redial/status", guard(s.handleRefreshStatus))
	mux.HandleFunc("GET /api/qos", apiGuard(s.handleQoSBoard))
	mux.HandleFunc("POST /api/qos/test", apiGuard(s.handleQoSTest))
	mux.HandleFunc("GET /api/qos/log", apiGuard(s.handleQoSLog))
	mux.HandleFunc("POST /api/qos/log/clear", apiGuard(s.handleQoSLogClear))
	mux.HandleFunc("POST /settings/ntfy/test", guard(s.handleTestNtfy))
	mux.HandleFunc("GET /api/update/check", apiGuard(s.handleCheckUpdate))
	mux.HandleFunc("POST /api/update", apiGuard(s.handleUpgrade))
	// /api 与 /metrics：面板登录态或 Bearer API token 二者其一（见 apiGuard）
	mux.HandleFunc("GET /api/devices", apiGuard(s.apiDevices))
	mux.HandleFunc("GET /api/devices/{id}", apiGuard(s.apiDevice))
	// CSV 导出（报表 / 外部系统对接）：与面板同一套鉴权（登录态或 Bearer token）
	mux.HandleFunc("GET /api/devices.csv", apiGuard(s.apiDevicesCSV))
	mux.HandleFunc("GET /api/devices/{id}/optical.csv", apiGuard(s.apiDeviceOpticalCSV))
	mux.HandleFunc("GET /api/alerts", apiGuard(s.apiAlerts))
	mux.HandleFunc("GET /api/presets", apiGuard(s.apiPresets))
	mux.HandleFunc("GET /api/files", apiGuard(s.apiFiles))
	mux.HandleFunc("POST /api/devices/{id}/fetch", apiGuard(s.apiFetch))
	mux.HandleFunc("POST /api/devices/{id}/names", apiGuard(s.apiFetchNames))
	mux.HandleFunc("POST /api/devices/{id}/wifi", apiGuard(s.apiWifi))
	mux.HandleFunc("GET /metrics", apiGuard(s.handleMetrics))
	// POST-only 路由的 GET 孪生：显式回 405（HTTP 语义 + 既有契约「重启接口只认 POST」），
	// 而不是被下面的 404 兜底吞掉。已有 GET 注册的路径（/presets、/devices/{id}/wifi/{inst}
	// 等）不在此列。
	methodNotAllowed := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Allow", "POST")
		http.Error(w, "405: 这个端点只收 POST", http.StatusMethodNotAllowed)
	}
	for _, p := range []string{
		"/settings/restart",
		"/devices/{id}/refresh", "/devices/{id}/note", "/devices/{id}/tags",
		"/devices/{id}/diagnose", "/devices/{id}/wake", "/devices/{id}/reboot",
		"/devices/{id}/delete", "/devices/{id}/fetch", "/devices/{id}/wifi",
		"/presets/{id}/toggle", "/presets/{id}/delete",
		"/firmware/upload", "/firmware/{id}/delete", "/firmware/deploy",
	} {
		mux.HandleFunc("GET "+p, methodNotAllowed)
	}
	// 面板的样式化 404 兜底。两个讲究：
	//  1. 按**全方法**注册 "/"（而不是 "GET /"）：Go 1.22 mux 的冲突规则里，
	//     「方法更少 + 路径更泛」对上「方法更全 + 路径更具体」（共用端口模式的
	//     "/acs"）算不可比 → 注册期直接 panic；全方法注册则 "/" 严格更泛，
	//     所有更具体的路由都正常优先，非 GET 在 handler 里回落裸 404。
	//  2. 共用端口且 -path=/ 时 CWMP 已经注册了 "/"，再注册就是重复模式 ——
	//     先用一个不可能命中真实路由的探测请求查一下：已有兜底就跳过
	//     （那种拓扑下面板首页仍由 "GET /{$}" 精确接管，行为与从前一致）。
	probe, _ := http.NewRequest(http.MethodGet, "/zzz-lightcat-notfound-probe", nil)
	if _, pattern := mux.Handler(probe); pattern == "" {
		mux.HandleFunc("/", s.handleNotFoundAny)
	}
	return s, nil
}

// handleHelp 渲染使用帮助页：首次接入步骤、各页面职责、常见问题。
//
// 为什么要它：面板用户里相当一部分是第一次部署的运维，光看「还没有设备接入」
// 不知道下一步该做什么 —— 缺的是「怎么让设备上来」这段知识。放在页面上比让
// 人去翻 README 有效得多，也是产品完整度最直接的体现。
func (s *Server) handleHelp(w http.ResponseWriter, r *http.Request) {
	path := s.opt.Runtime.Path
	if path == "" {
		path = "/acs"
	}
	s.renderLang(w, r, "help.html", map[string]any{
		"Section":    "",
		"ACSPath":    path,
		"CanRefresh": false,
	})
}

// handleNotFoundAny 是 "/" 兜底的入口：GET/HEAD 给样式化 404 页；
// 其余方法维持裸 404（设备/脚本打到陌生路径不该拿到一坨 HTML）。
func (s *Server) handleNotFoundAny(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.NotFound(w, r)
		return
	}
	s.handleNotFound(w, r)
}

// handleNotFound 渲染样式化 404 页（带顶栏，能点回设备列表）——
// 面板里所有「链接过期/敲错地址」的落点统一长一个样，不再吐裸文本。
// 机器端点（/api、/metrics）仍回 JSON，抓取器不该拿到一坨 HTML。
func (s *Server) handleNotFound(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/metrics" {
		writeJSONError(w, fmt.Errorf("端点不存在"), http.StatusNotFound)
		return
	}
	s.renderLangStatus(w, r, http.StatusNotFound, "notfound.html", map[string]any{})
}

// redirectDeviceNotice 带着提示条回到设备详情页。面板动作的反馈统一走这个模式
// （?msg=…[&err=1] → 详情页顶部的 notice 条），不再用 http.Error 裸文本页。
func redirectDeviceNotice(w http.ResponseWriter, r *http.Request, id int64, msg string, isErr bool) {
	u := "/devices/" + strconv.FormatInt(id, 10) + "?msg=" + url.QueryEscape(msg)
	if isErr {
		u += "&err=1"
	}
	http.Redirect(w, r, u, http.StatusSeeOther)
}

// faviconSVG 与模板 <head> 里 data-URI 的图标同源（顶栏品牌标志同一幅画）。
const faviconSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><rect width="64" height="64" rx="15" fill="#4da3ff"/><path d="M15 41a24 24 0 0 1 34 0" stroke="white" stroke-width="5" fill="none" stroke-linecap="round"/><path d="M22 48a14 14 0 0 1 20 0" stroke="white" stroke-width="5" fill="none" stroke-linecap="round"/><circle cx="32" cy="54" r="3.5" fill="white"/></svg>`

// bearerToken 取「Authorization: Bearer <token>」里的 token（没有就返回空）。
func bearerToken(r *http.Request) string {
	if tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
		return strings.TrimSpace(tok)
	}
	return ""
}

// sessionCookieOf 取会话 cookie 的原始值（验签交给 Creds）。
func sessionCookieOf(r *http.Request) string {
	if ck, err := r.Cookie(PanelCookieName); err == nil {
		return ck.Value
	}
	return ""
}

// writeJSONUnauthorized 机器端点统一的无凭据响应：JSON，不是登录页跳转 ——
// 抓取器与脚本拿到 HTML 没法判断是「被拒了」还是「服务坏了」。
func writeJSONUnauthorized(w http.ResponseWriter, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusUnauthorized)
	_ = json.NewEncoder(w).Encode(map[string]any{"code": CodeUnauthorized, "error": msg})
}

// renderStatus 同 renderLang，但可以指定 HTTP 状态码（登录失败要回 401）。
func (s *Server) renderStatus(w http.ResponseWriter, r *http.Request, status int, name string, data any) {
	lang := s.langOf(w, r)
	tpl := s.tpls[lang]
	if tpl == nil {
		tpl = s.tpls[i18n.Default]
	}
	var buf bytes.Buffer
	if err := tpl.ExecuteTemplate(&buf, name, data); err != nil {
		http.Error(w, "模板渲染失败: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// 面板页面是实时数据（在线状态、任务进度），禁掉浏览器缓存 —— 否则改了界面/参数，
	// 打开还是旧的，很容易误判成「没生效」。
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

// render 把模板先渲染到内存、成功后再写出。
//
// 为什么不直接 ExecuteTemplate(w, ...)：模板执行到一半出错时，那样会把**半个页面**
// 发出去，错误文本还会混进 HTML 里（踩过：模板里调了一个签名不对的方法，
// 页面被截断、尾巴上多出一行 `template: ...: invalid function signature`）。
// 缓冲一下，出错就干干净净回 500。
// langOf 定这次请求用哪种语言，顺带把选择记进 cookie。
//
// 优先级：?lang=xx（点语言切换按钮）→ cookie → Accept-Language → 默认中文。
func (s *Server) langOf(w http.ResponseWriter, r *http.Request) string {
	if q := i18n.Normalize(r.URL.Query().Get("lang")); q != "" {
		http.SetCookie(w, &http.Cookie{
			Name: "acs_lang", Value: q, Path: "/",
			MaxAge: 365 * 24 * 3600, SameSite: http.SameSiteLaxMode,
		})
		return q
	}
	if ck, err := r.Cookie("acs_lang"); err == nil {
		if l := i18n.Normalize(ck.Value); l != "" {
			return l
		}
	}
	if l := i18n.Pick(r.Header.Get("Accept-Language")); l != "" {
		return l
	}
	return i18n.Default
}

// pageCommon 是所有页面都要的语言相关数据：当前语言、语言列表、切换器用得到的东西，
// 以及给前端 JS 用的一份译文（分页按钮那些文案在 app.js 里）。
func (s *Server) pageCommon(lang string) map[string]any {
	js := map[string]string{}
	for _, k := range jsKeys {
		js[k] = i18n.T(lang, k)
	}
	common := map[string]any{
		"I18NJSON":      i18nJSON(js),
		"Lang":          lang,
		"Langs":         i18n.Langs,
		"LangNames":     i18n.LangNames,
		"OtherLang":     otherLang(lang),
		"OtherLangName": i18n.LangNames[otherLang(lang)],
		"I18N":          js,
		// 版本号进公共数据：顶栏右下角全站可见（layout.html 的 topnav），
		// 任何页面截图都自带版本，出问题时报障能直接对上。
		"Version": Version,
		// 共享顶栏（layout.html 的 topnav）的兜底值：Section 空 = 不高亮任何栏目，
		// CanRefresh 假 = 不出自动刷新按钮；页面自己给了就以页面的为准（mergeCommon 语义）
		"Section":    "",
		"CanRefresh": false,
	}
	// 告警徽标全顶栏统一显示（此前只有概览页有）：一次 COUNT，读失败就不出数字
	if s.store != nil {
		if n, err := s.store.CountAlerts(); err == nil {
			common["AlertCount"] = n
		}
	}
	return common
}

// i18nJSON 把译文打成可以直接嵌进 <script> 的 JSON 字面量。
func i18nJSON(m map[string]string) template.JS {
	b, err := json.Marshal(m)
	if err != nil {
		return template.JS("{}")
	}
	return template.JS(b)
}

func otherLang(lang string) string {
	if lang == i18n.LangEN {
		return i18n.LangZH
	}
	return i18n.LangEN
}

// jsKeys 是 app.js 里用到的文案（服务端按语言注入到 window.I18N，
// 前端 t("原文") 查表；查不到就原样用中文）。
var jsKeys = []string{
	"自动刷新 %ds：关", "自动刷新 %ds：开",
	"🌙 切换到夜间", "☀ 切换到日间",
	"看到第几页 / 每页多少条",
	"‹ 上一页", "下一页 ›", "全部",
	"每页 %d 条", "共 %d 条 · 第 %d / %d 页", "共 %d 条",
}

// mergeCommon 把公共数据合进页面自己的数据里（页面数据优先）。
func mergeCommon(data map[string]any, common map[string]any) map[string]any {
	for k, v := range common {
		if _, ok := data[k]; !ok {
			data[k] = v
		}
	}
	return data
}

func (s *Server) render(w http.ResponseWriter, name string, data any) {
	s.renderLang(w, nil, name, data)
}

// renderLang 按请求语言渲染（需要拿到 r 才能协商语言；老调用点走 render 默认中文）。
func (s *Server) renderLang(w http.ResponseWriter, r *http.Request, name string, data any) {
	s.renderLangStatus(w, r, http.StatusOK, name, data)
}

// renderLangStatus 同 renderLang，但允许指定响应状态码（样式化 404 页用）。
func (s *Server) renderLangStatus(w http.ResponseWriter, r *http.Request,
	status int, name string, data any) {
	lang := i18n.Default
	if r != nil {
		lang = s.langOf(w, r)
	}
	tpl := s.tpls[lang]
	if tpl == nil {
		tpl = s.tpls[i18n.Default]
	}
	// 语言相关的公共数据（当前语言、切换器、给 JS 的译文）统一在这里并进去，
	// 各页面自己的数据优先。
	if m, ok := data.(map[string]any); ok {
		data = mergeCommon(m, s.pageCommon(lang))
	}
	var buf bytes.Buffer
	if err := tpl.ExecuteTemplate(&buf, name, data); err != nil {
		http.Error(w, "模板渲染失败: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// 面板页面是实时数据（在线状态、任务进度），禁掉浏览器缓存 —— 否则改了界面/参数，
	// 打开还是旧的，很容易误判成「没生效」。
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if _, err := w.Write(buf.Bytes()); err != nil {
		// 客户端断了，没什么可做的
		_ = err
	}
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	all, err := s.store.ListDevices()
	if err != nil {
		http.Error(w, "读取设备列表失败: "+err.Error(), http.StatusInternalServerError)
		return
	}
	stats, err := s.store.Stats()
	if err != nil {
		http.Error(w, "读取统计失败: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// 无线概况 + 主机光功率：一次查询拿全（两者都只能按名字子串筛，合并省一次扫描）
	wifiParams, opticalParams, err := s.store.SummaryParams()
	if err != nil {
		wifiParams, opticalParams = map[int64][]store.Param{}, map[int64][]store.Param{}
	}
	// 收光 / 发光：只在**列表里真有设备报过**这两列时才显示
	// （跟 FTTR / WAN 区块一个规矩：设备不报就不摆空列）
	aliases, err := s.store.EnabledAliases()
	if err != nil {
		aliases = nil
	}
	opticalByDevice := map[int64]HostOptical{}
	hasOptical := false
	for id, ps := range opticalParams {
		o := hostOpticalFrom(aliases, ps)
		if !o.Has() {
			continue
		}
		opticalByDevice[id] = o
		hasOptical = true
	}
	// 历史兜底：ontweb 通道的设备拿不到 PON 口的 TR-181 参数域（普通账号边界），
	// 参数认不出光读数，但光模块页面解析的读数已在 optical_history —— 用最近一次
	// 历史补上概览列（同一套换算口径；rx 没有就空着，宁缺毋编不变）。
	for _, d := range all {
		if _, ok := opticalByDevice[d.ID]; ok {
			continue
		}
		if smp, ok, err := s.store.LastOpticalSample(d.ID); err == nil && ok {
			o := HostOptical{}
			if smp.RxDbm.Valid {
				o.Rx = fmt.Sprintf("%.2f dBm", smp.RxDbm.Float64)
			}
			if smp.TxDbm.Valid {
				o.Tx = fmt.Sprintf("%.2f dBm", smp.TxDbm.Float64)
			}
			if o.Has() {
				opticalByDevice[d.ID] = o
				hasOptical = true
			}
		}
	}

	// 搜索：服务端过滤（结果可以分享 URL，也不依赖 JS）。
	// 搜序列号 / 备注 / 名称 / 产品类 / OUI / SSID。
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	// 在线状态筛选：all / online（含探测中）/ offline / probing。
	// 跟搜索一样走服务端过滤，URL 可以直接分享。
	state := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("state")))
	switch state {
	case "online", "offline", "probing":
	default:
		state = "all"
	}
	// 标签筛选：同样服务端过滤、URL 可分享。tagSet == nil 表示没按标签筛。
	tagFilter := strings.TrimSpace(r.URL.Query().Get("tag"))
	var tagSet map[int64]bool
	if tagFilter != "" {
		if set, err := s.store.DevicesWithTag(tagFilter); err == nil {
			tagSet = set
		} else {
			tagSet = map[int64]bool{}
		}
	}
	devices := make([]*store.Device, 0, len(all))
	wifiByDevice := map[int64][]WifiBand{}
	// 「无线终端」列跟详情页用同一套口径：主机 + **归属本机**的子光猫上的已连终端之和
	// （条目数之外残留的行不算，见 BuildClientTree）。
	// 子机归属先算一次（同一台子机可能被多台主机上报，详见 FttrOwnership）。
	clientCounts := map[int64]int{}
	var apSerials []string
	for _, ps := range wifiParams {
		for _, p := range ps {
			if isFttrSerialParam(p.Name) && strings.TrimSpace(p.Value) != "" {
				apSerials = append(apSerials, strings.TrimSpace(p.Value))
			}
		}
	}
	fttrOwners, _ := s.store.FttrOwnership(apSerials)
	fttrSerial := map[int64]map[int]string{}
	for dev, ps := range wifiParams {
		for _, p := range ps {
			if !isFttrSerialParam(p.Name) {
				continue
			}
			inst, ok := fttrParamInstance(p.Name)
			if !ok {
				continue
			}
			if fttrSerial[dev] == nil {
				fttrSerial[dev] = map[int]string{}
			}
			fttrSerial[dev][inst] = strings.TrimSpace(p.Value)
		}
	}
	for _, d := range all {
		// 先算无线概况：按 SSID 搜索要用到它，表格里的「无线终端」也跟详情页同一口径
		myParams := fttrOwnedParams(d.ID, wifiParams[d.ID], fttrOwners, fttrSerial[d.ID])
		bands := WifiOverview(myParams)
		tree := BuildClientTree(myParams, nil)
		n := 0
		for _, g := range tree.Groups() {
			n += len(g.Clients)
		}
		// 筛掉的不进任何一份数据 —— 否则「按离线筛选」时下面的 WiFi 概览
		// 还会把在线设备的频段列出来
		if !deviceMatchesState(d, state) || !deviceMatches(d, bands, q) {
			continue
		}
		if tagSet != nil && !tagSet[d.ID] {
			continue
		}
		if len(bands) > 0 {
			wifiByDevice[d.ID] = bands
		}
		clientCounts[d.ID] = n
		devices = append(devices, d)
	}

	// FTTR 子设备数：数 X_HW_APDevice.{i}. 的实例号。概览页名字旁给个徽标，
	// 完整的子设备区块仍在详情页 —— 这里只是让「这台是 FTTR 主机」在列表里看得见。
	fttrCounts := map[int64]int{}
	for id, ps := range wifiParams {
		seen := map[string]bool{}
		for _, p := range ps {
			if i := strings.Index(p.Name, "X_HW_APDevice."); i >= 0 {
				rest := p.Name[i+len("X_HW_APDevice."):]
				if j := strings.Index(rest, "."); j > 0 {
					seen[rest[:j]] = true
				}
			}
		}
		if len(seen) > 0 {
			fttrCounts[id] = len(seen)
		}
	}

	// 首页行摘要（吸收自上游 go-acs）：WAN 业务/条数、LAN 口、MAC、运行时长、PON。
	// 用 IndexExtras 轻量查询，不把每台设备几千个参数读出来。
	ponType := map[int64]string{}
	wanBrief := map[int64]WanBrief{}
	if extras, err := s.store.IndexExtras(); err == nil {
		for id, ps := range extras {
			if t := PONTypeOf(ps); t != "" {
				ponType[id] = t
			}
			wanBrief[id] = WanBriefOf(ps)
		}
	}

	data := map[string]any{
		"Devices":      devices,
		"Stats":        stats,
		"WiFi":         wifiByDevice,
		"ClientCounts": clientCounts,
		"Optical":      opticalByDevice,
		"HasOptical":   hasOptical,
		"FTTR":         fttrCounts,
		"PONType":      ponType,
		"WanBrief":     wanBrief,
		"Query":        q,
		"State":        state,
		"AuthOn":       s.authEnabled(),
		"Total":        len(all),
		// 筛选条上的数字（在线含探测中，探测中是它的子集）
		"OnlineCount":  stats.Online,
		"OfflineCount": stats.Devices - stats.Online,
		"ProbingCount": stats.Probing,
		"Path":         r.URL.Path,
		// 删除设备等操作会带着提示回到首页
		"Notice":    strings.TrimSpace(r.URL.Query().Get("msg")),
		"NoticeErr": r.URL.Query().Get("err") == "1",
	}
	// 顶栏告警徽标由 pageCommon 统一提供（所有页面一致），这里只管本页数据
	data["TagFilter"] = tagFilter
	// 标签筛选 chips 与「收光最弱」榜：读失败就少显示一块，不打挂首页
	if tags, err := s.store.AllTags(); err == nil {
		data["AllTags"] = tags
	}
	if worst, err := s.store.WorstRx(5); err == nil {
		data["WorstRx"] = worst
	}
	// 最近告警（最多 5 条）：概览页直接看得见，不用专门点进告警页
	if recent, err := s.store.ListAlerts(5); err == nil && len(recent) > 0 {
		data["RecentAlerts"] = alertRows(recent, s.onlineByDevice())
	}
	data["Section"] = "devices"
	data["CanRefresh"] = true
	s.renderLang(w, r, "index.html", data)
}

// deviceMatches 判断设备是否命中搜索词。q 为空则全部命中。
//
// 搜的是「人能一眼看到的那些」：序列号、备注、名称/型号/厂商、产品类、OUI，
// 以及它广播的 SSID（按 SSID 找设备很常用）。
// deviceMatchesState 按在线状态筛设备。state 取值见 handleIndex。
func deviceMatchesState(d *store.Device, state string) bool {
	switch state {
	case "online":
		return d.Online
	case "offline":
		return !d.Online
	case "probing":
		return d.Probing()
	default:
		return true
	}
}

func deviceMatches(d *store.Device, bands []WifiBand, q string) bool {
	if q == "" {
		return true
	}
	q = strings.ToLower(q)
	hay := []string{
		d.SerialNumber, d.Note, d.DisplayName(), d.Manufacturer,
		d.ModelName, d.ProductClass, d.OUI,
	}
	for _, b := range bands {
		hay = append(hay, b.SSID, b.Band)
	}
	for _, h := range hay {
		if h != "" && strings.Contains(strings.ToLower(h), q) {
			return true
		}
	}
	return false
}

// diagTaskKind 是 ping 诊断的任务类型，必须与 cwmp.TaskDiagnostics 一致。
const diagTaskKind = "Diagnostics"

// handleWake 主动唤醒设备（发 Connection Request），让排队的任务立刻下发。
func (s *Server) handleWake(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	back := "/devices/" + strconv.FormatInt(id, 10)
	if s.ctrl == nil {
		http.Redirect(w, r, back+"?msg="+url.QueryEscape("未接入控制接口")+"&err=1", http.StatusSeeOther)
		return
	}
	msg, err := s.ctrl.WakeDevice(id)
	if err != nil {
		http.Redirect(w, r, back+"?msg="+url.QueryEscape(err.Error())+"&err=1", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, back+"?msg="+url.QueryEscape(msg), http.StatusSeeOther)
}

// handleDiagnose 下发一次 ping 诊断。
func (s *Server) handleDiagnose(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	back := "/devices/" + strconv.FormatInt(id, 10)
	if err := r.ParseForm(); err != nil {
		http.Redirect(w, r, back+"?msg="+url.QueryEscape("表单解析失败")+"&err=1", http.StatusSeeOther)
		return
	}
	host := strings.TrimSpace(r.Form.Get("host"))
	count, _ := strconv.Atoi(strings.TrimSpace(r.Form.Get("count")))
	// 承载接口：可选。留空 = 由设备自己选出口；填了就让设备从那个接口出去
	// （真机上有的设备自己选的出口没有路由，见 cwmp.diagPayload.Interface）。
	iface := strings.TrimSpace(r.Form.Get("interface"))
	if s.ctrl == nil {
		http.Redirect(w, r, back+"?msg="+url.QueryEscape("未接入控制接口")+"&err=1", http.StatusSeeOther)
		return
	}
	if err := s.ctrl.Diagnose(id, host, count, iface); err != nil {
		http.Redirect(w, r, back+"?msg="+url.QueryEscape(err.Error())+"&err=1", http.StatusSeeOther)
		return
	}
	// 顺手主动唤醒一次：商用 ACS 就是这么做到“点完几秒出结果”的。
	// 唤醒失败也不影响正事（任务仍然会在下一次周期上报时下发），所以只把它当提示。
	msg := "诊断已入队，会在设备下次上报时下发"
	if wakeMsg, werr := s.ctrl.WakeDevice(id); werr == nil {
		msg = "诊断已入队。" + wakeMsg
	} else {
		msg += "（主动唤醒没成功：" + werr.Error() + "）"
	}
	http.Redirect(w, r, back+"?msg="+url.QueryEscape(msg), http.StatusSeeOther)
}

// handleReboot 下发重启。
//
// 界面上这个按钮是红色的、且带二次确认（form 上的 data-confirm，见 app.js）；
// 后端这里不依赖确认框，只负责“不重复下发”和把结果说清楚。
func (s *Server) handleReboot(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	back := "/devices/" + strconv.FormatInt(id, 10)
	if s.ctrl == nil {
		http.Redirect(w, r, back+"?msg="+url.QueryEscape("未接入控制接口")+"&err=1", http.StatusSeeOther)
		return
	}
	if err := s.ctrl.Reboot(id); err != nil {
		http.Redirect(w, r, back+"?msg="+url.QueryEscape(err.Error())+"&err=1", http.StatusSeeOther)
		return
	}
	// 跟诊断一样：顺手主动唤醒一次。设备在周期上报的话等最多 120 秒，
	// 唤醒一下就能立刻下发。（唤醒失败不影响正事，只当提示）
	msg := "重启指令已入队，会在设备下次上报时下发"
	if wakeMsg, werr := s.ctrl.WakeDevice(id); werr == nil {
		msg = "重启指令已入队。" + wakeMsg + "；设备会断开重连，几分钟后回来"
	} else {
		msg += "（主动唤醒没成功：" + werr.Error() + "）"
	}
	http.Redirect(w, r, back+"?msg="+url.QueryEscape(msg), http.StatusSeeOther)
}

// handleDeviceDelete 删掉一台设备的本地记录（详情页上的红色按钮 + 二次确认）。
//
// 删完回首页：设备详情页已经不存在了，留在原地会变成 404。
// 提示里必须说清“只删本地记录”：设备如果还配着本 ACS 的地址，下次上报会重新纳管。
func (s *Server) handleDeviceDelete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	d, err := s.store.GetDevice(id)
	if err != nil {
		http.Redirect(w, r, "/?msg="+url.QueryEscape("设备不存在，可能已经被删了")+"&err=1", http.StatusSeeOther)
		return
	}
	name := d.DisplayName()
	if err := s.store.DeleteDevice(id); err != nil {
		http.Redirect(w, r, "/devices/"+strconv.FormatInt(id, 10)+"?msg="+
			url.QueryEscape("删除失败："+err.Error())+"&err=1", http.StatusSeeOther)
		return
	}
	msg := "已删除「" + name + "」（只删本地记录：参数 / 任务 / 上报历史）。" +
		"设备若还配着本 ACS 地址，下次上报会重新纳管。"
	http.Redirect(w, r, "/?msg="+url.QueryEscape(msg), http.StatusSeeOther)
}

// handleDeviceNote 保存设备备注。
func (s *Server) handleDeviceNote(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if _, err := s.store.GetDevice(id); err != nil {
		http.NotFound(w, r)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "表单解析失败", http.StatusBadRequest)
		return
	}
	note := strings.TrimSpace(r.FormValue("note"))
	// 备注是给人看的，限长主要是防止把整篇文章塞进来
	if runes := []rune(note); len(runes) > 200 {
		note = string(runes[:200])
	}
	if err := s.store.SetDeviceNote(id, note); err != nil {
		redirectDeviceNotice(w, r, id, "保存备注失败: "+err.Error(), true)
		return
	}
	redirectDeviceNotice(w, r, id, "备注已保存", false)
}

func (s *Server) handleDevice(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		s.handleNotFound(w, r)
		return
	}
	d, err := s.store.GetDevice(id)
	if err != nil {
		s.handleNotFound(w, r)
		return
	}
	params, err := s.store.ListParams(id)
	if err != nil {
		http.Error(w, "读取参数失败: "+err.Error(), http.StatusInternalServerError)
		return
	}
	tasks, err := s.store.ListTasks(id, 100)
	if err != nil {
		http.Error(w, "读取任务失败: "+err.Error(), http.StatusInternalServerError)
		return
	}
	// Inform 记录很多（设备每 120 秒一条，一天就 720 条），
	// 一次多取一些给前端分页用
	informs, err := s.store.ListInforms(id, 100)
	if err != nil {
		http.Error(w, "读取上报记录失败: "+err.Error(), http.StatusInternalServerError)
		return
	}
	pending, _ := s.store.PendingTaskCount(id)

	wifiParams, err := s.store.WifiParamsFor(id)
	if err != nil {
		wifiParams = map[int64][]store.Param{}
	}

	// 厂商私有参数 → 面板字段的映射（光模块读数用）。
	// 读不到就退回叶子名启发式，页面上少几行，不影响别的。
	aliases, err := s.store.EnabledAliases()
	if err != nil {
		aliases = nil
	}

	var diag *store.Task
	diagHost := ""
	diagIface := ""
	for _, t := range tasks {
		if t.Kind == diagTaskKind {
			diag = t // tasks 按 ID 倒序，第一条就是最近一次
			var p struct {
				Host      string `json:"host"`
				Interface string `json:"interface"`
			}
			if json.Unmarshal([]byte(t.Payload), &p) == nil {
				diagHost = p.Host
				diagIface = p.Interface
			}
			break
		}
	}

	// FTTR 子设备：**探测不到就整块不显示**（不是显示一个空区块）
	fttr, hasFttr := FttrOverview(params)
	// WAN 连接：同样，没这类参数就不渲染
	wan, hasWan := WanOverview(params)
	// 以太网口（TR-098 / TR-181）：没这类参数就不渲染
	lanEth, hasLanEth := LanEthOverview(params)
	// WAN 编辑表单：每条连接一块字段（设备没报的字段不出）
	wanForms := make([]WanFormView, 0, len(wan))
	for _, link := range wan {
		if fs := WanForm(link, params); len(fs) > 0 {
			wanForms = append(wanForms, WanFormView{Link: link, Fields: fs})
		}
	}

	// 关联终端树：主机 + 各子设备。真机上主机自己一台终端都没有，终端全在子光猫上，
	// 所以「终端数」必须把子设备算进来，而且要点得开、能看出是谁连的。
	clients := BuildClientTree(params, fttr)
	bandClients, subClients := BuildClientViews(clients, fttr)
	subClientsBy := map[int]SubClientsView{}
	for _, v := range subClients {
		subClientsBy[v.Instance] = v
	}
	// 无线概况：终端列改成「主机 + 子机」的合计
	wifiBands := WifiOverview(wifiParams[id])
	WireBandClients(wifiBands, clients)

	// 光功率趋势：历史少于 2 个点时整块不渲染（不摆空壳）。
	optHist, _ := s.store.OpticalHistory(id, 200)
	charts := map[string]string{}
	if len(optHist) >= 2 {
		for name, pick := range opticalPickers() {
			if pts := sparkPoints(optHist, pick); pts != "" {
				charts[name] = pts
			}
		}
	}
	// Web 适配通道接入的设备（ontweb）：只读。重启 / 唤醒 / 采集这类要设备配合的
	// 操作在真 TR-069 接入前永远排着队执行不了 —— 界面上说清楚并禁用，不误导。
	webOnly := strings.HasPrefix(d.UserAgent, "lightcat-ontweb")

	// 最近告警（有就显示，最多 5 条；全量在顶栏「告警」页）
	devAlerts, _ := s.store.ListDeviceAlerts(id, 5)

	data := map[string]any{
		"Device":     d,
		"TagsStr":    strings.Join(d.Tags, ", "),
		"Section":    "devices",
		"CanRefresh": true,
		"WebOnly":    webOnly,
		"Alerts":     alertRows(devAlerts, s.onlineByDevice()),
		"ChartRX":    charts["rx"],
		// RxUnavailable：没有收光趋势图时，说明是「这台设备的采集通道没有收光参数」
		// 而不是「没采到」。不传的话模板分不出这两者，只能把图整块藏掉。
		"RxUnavailable":      hostOpticalFrom(aliases, params).RxUnavailable() && !histHasRx(optHist),
		"ChartTX":            charts["tx"],
		"ChartTemp":          charts["temp"],
		"ChartN":             len(optHist),
		"Fttr":               fttr,
		"HasFttr":            hasFttr,
		"FttrOnline":         fttrOnlineCount(fttr),
		"FttrHasOptical":     fttrHasOptical(fttr),
		"Wan":                wan,
		"HasWan":             hasWan,
		"WanConnected":       wanConnCount(wan),
		"WanForms":           wanForms,
		"WanBindingKeys":     wanBindingKeys,
		"LanEth":             lanEth,
		"HasLanEth":          hasLanEth,
		"LanEthUp":           lanEthUpCount(lanEth),
		"Redial":             s.buildRedialView(strconv.FormatInt(id, 10)),
		"Diag":               diag,
		"DiagHost":           diagHost,
		"DiagIface":          diagIface,
		"DiagIfaces":         diagInterfaceOptions(wan),
		"DiagRunning":        diag != nil && (diag.Status == store.TaskRunning || diag.Status == store.TaskPending),
		"Notice":             strings.TrimSpace(r.URL.Query().Get("msg")),
		"NoticeErr":          r.URL.Query().Get("err") == "1",
		"Basic":              basicInfo(d, params, aliases),
		"Params":             params,
		"Tasks":              tasks,
		"TaskHistoryLimit":   s.store.TaskHistoryLimit(),
		"InformHistoryLimit": s.store.InformHistoryLimit(),
		"Informs":            informs,
		"Pending":            pending,
		"WiFi":               wifiBands,
		"BandClients":        bandClients,
		"SubClients":         subClientsBy,
		"SubClientsList":     subClients,
		"Path":               "/devices/" + strconv.FormatInt(id, 10),
		"AuthOn":             s.authEnabled(),
		// 表单默认值：按设备的数据模型根猜一个 WiFi 路径（只是默认值，用户可改）
		"DefaultPath": defaultFetchPath(d),
	}
	s.renderLang(w, r, "device.html", data)
}

func (s *Server) handleRefresh(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	// 入队失败要**带反馈**（OEK-4）：以前这里 `_ =` 吞掉后照样跳"成功"，
	// 设备不存在 / 库在关停期时，运维点「刷新」看着像生效了，其实什么都没下发。
	if s.ctrl != nil {
		if err := s.ctrl.RequestRefresh(id); err != nil {
			s.log.Warn("手动刷新设备信息失败", "device_id", id, "err", err)
			redirectDeviceNotice(w, r, id, "刷新请求没能入队："+err.Error(), true)
			return
		}
	}
	http.Redirect(w, r, "/devices/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

// handleWifiEdit 展示某个频段的无线编辑表单。
func (s *Server) handleWifiEdit(w http.ResponseWriter, r *http.Request) {
	id, inst, ok := s.deviceAndInst(w, r)
	if !ok {
		return
	}
	d, err := s.store.GetDevice(id)
	if err != nil {
		s.handleNotFound(w, r)
		return
	}
	wifiParams, _ := s.store.WifiParamsFor(id)
	all := wifiParams[id]

	bands := WifiOverview(all)
	var band *WifiBand
	for i := range bands {
		if bands[i].Instance == inst {
			band = &bands[i]
		}
	}
	if band == nil {
		s.handleNotFound(w, r)
		return
	}

	tasks, _ := s.store.ListTasks(id, 8)
	data := map[string]any{
		"Device":  d,
		"Section": "devices",
		"Band":    band,
		"Fields":  WifiForm(inst, all),
		"Tasks":   tasks,
		"Queued":  r.URL.Query().Get("queued"),
		"Path":    "/devices/" + strconv.FormatInt(id, 10) + "/wifi/" + strconv.Itoa(inst),
	}
	s.renderLang(w, r, "wifi_edit.html", data)
}

// handleWifiSave 处理无线编辑表单的提交：把真正变了的字段拼成 SetParameterValues 入队。
//
// 只下发「变过的」字段，有两个好处：
//   - 不会把没动过的参数重新写一遍（少一次风险）；
//   - 密码留空就真的不碰（很多 CPE 不返回明文密码，本来就无法“改成一样”）。
func (s *Server) handleWifiSave(w http.ResponseWriter, r *http.Request) {
	id, inst, ok := s.deviceAndInst(w, r)
	if !ok {
		return
	}
	back := "/devices/" + strconv.FormatInt(id, 10) + "/wifi/" + strconv.Itoa(inst)

	if err := r.ParseForm(); err != nil {
		http.Error(w, "表单解析失败", http.StatusBadRequest)
		return
	}

	wifiParams, _ := s.store.WifiParamsFor(id)
	fields := WifiForm(inst, wifiParams[id])

	var sets []store.Param
	for _, f := range fields {
		if f.ReadOnly {
			continue
		}
		var newVal string
		switch f.Kind {
		case "bool":
			if r.Form.Get("h_"+f.Key) == "" {
				continue // 这个字段没渲染出来
			}
			if r.Form.Get(f.Key) != "" {
				newVal = "1"
			} else {
				newVal = "0"
			}
		case "password":
			newVal = strings.TrimSpace(r.Form.Get(f.Key))
			if newVal == "" {
				continue // 留空 = 不修改
			}
		default:
			v, present := r.Form[f.Key]
			if !present {
				continue
			}
			newVal = strings.TrimSpace(v[0])
		}
		if newVal == f.Value {
			continue // 没变不下发
		}
		sets = append(sets, store.Param{Name: f.Param, Value: newVal, ValueType: f.Type})
	}

	// 高级：直接指定任意参数
	if name := strings.TrimSpace(r.FormValue("adv_name")); name != "" {
		val := r.FormValue("adv_value")
		typ := r.FormValue("adv_type")
		if typ == "" {
			// 拿设备上已经知道的类型；不知道就按 string
			if known, found, err := s.store.GetParam(id, name); err == nil && found && known.ValueType != "" {
				typ = known.ValueType
			} else {
				typ = "string"
			}
		}
		sets = append(sets, store.Param{Name: name, Value: val, ValueType: typ})
	}

	if len(sets) == 0 {
		http.Redirect(w, r, back+"?queued=none", http.StatusSeeOther)
		return
	}
	if s.ctrl == nil {
		http.Error(w, "未接入控制接口", http.StatusInternalServerError)
		return
	}
	if err := s.ctrl.SetParameters(id, sets); err != nil {
		http.Error(w, "入队失败: "+err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, back+"?queued="+strconv.Itoa(len(sets)), http.StatusSeeOther)
}

// deviceAndInst 解析路径里的设备 ID 与无线实例号。
func (s *Server) deviceAndInst(w http.ResponseWriter, r *http.Request) (int64, int, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return 0, 0, false
	}
	inst, err := strconv.Atoi(r.PathValue("inst"))
	if err != nil {
		http.NotFound(w, r)
		return 0, 0, false
	}
	return id, inst, true
}

// handleWifi 处理界面上的「重新采集无线概况」按钮。
func (s *Server) handleWifi(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if s.ctrl != nil {
		if err := s.ctrl.FetchWiFi(id); err != nil {
			s.log.Warn("无线概况重新采集失败", "device_id", id, "err", err)
			redirectDeviceNotice(w, r, id, "采集请求没能入队："+err.Error(), true)
			return
		}
	}
	http.Redirect(w, r, "/devices/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

func (s *Server) apiWifi(w http.ResponseWriter, r *http.Request) {
	id, err := ParseDeviceID(r.PathValue("id"))
	if err != nil {
		writeJSONOrError(w, nil, err)
		return
	}
	payload, err2 := s.APIWifi(id)
	writeJSONOrError(w, payload, err2)
}

// handleFetch 处理界面上的「读取参数子树」表单。
func (s *Server) handleFetch(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "表单解析失败", http.StatusBadRequest)
		return
	}
	path := strings.TrimSpace(r.FormValue("path"))
	exclude := splitList(r.FormValue("exclude"))
	max := 0
	if n, err := strconv.Atoi(strings.TrimSpace(r.FormValue("max"))); err == nil {
		max = n
	}
	if path != "" && s.ctrl != nil {
		if err := s.ctrl.FetchSubtree(id, path, exclude, max); err != nil {
			s.log.Warn("读取参数子树失败", "device_id", id, "path", path, "err", err)
			redirectDeviceNotice(w, r, id, "读取请求没能入队："+err.Error(), true)
			return
		}
	}
	http.Redirect(w, r, "/devices/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

// apiFetchNames 是给脚本用的：POST /api/devices/{id}/names，只枚举参数名不取值。
//
//	{"path":"InternetGatewayDevice.","next_level":true}
//
// 用途是浏览参数树：先把某层有哪些对象列出来，再决定往哪个子树里钻。
// 真机上盲猜路径代价很高（猜错一次就是一整轮上报周期），所以这个能力很有用。
func (s *Server) apiFetchNames(w http.ResponseWriter, r *http.Request) {
	id, err := ParseDeviceID(r.PathValue("id"))
	if err != nil {
		writeJSONOrError(w, nil, err)
		return
	}
	payload, err2 := s.APIFetchNames(id, r.Body)
	writeJSONOrError(w, payload, err2)
}

// apiFetch 是给脚本用的：POST /api/devices/{id}/fetch
//
//	{"path":"InternetGatewayDevice.LANDevice.1.WLANConfiguration.","exclude":["AssociatedDevice"],"max":200}
func (s *Server) apiFetch(w http.ResponseWriter, r *http.Request) {
	id, err := ParseDeviceID(r.PathValue("id"))
	if err != nil {
		writeJSONOrError(w, nil, err)
		return
	}
	payload, err2 := s.APIFetch(id, r.Body)
	writeJSONOrError(w, payload, err2)
}

// splitList 把逗号/换行分隔的输入拆成列表。
func splitList(s string) []string {
	var out []string
	for _, part := range strings.FieldsFunc(s, func(c rune) bool {
		return c == ',' || c == '\n' || c == ' '
	}) {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func (s *Server) apiDevices(w http.ResponseWriter, r *http.Request) {
	devices, err := s.store.ListDevices()
	if err != nil {
		writeJSONError(w, err, http.StatusInternalServerError)
		return
	}
	// ?tag= 与面板同款筛选（脚本/自动化按标签圈设备）
	if tag := strings.TrimSpace(r.URL.Query().Get("tag")); tag != "" {
		set, err := s.store.DevicesWithTag(tag)
		if err != nil {
			writeJSONError(w, err, http.StatusInternalServerError)
			return
		}
		filtered := make([]*store.Device, 0, len(set))
		for _, d := range devices {
			if set[d.ID] {
				filtered = append(filtered, d)
			}
		}
		devices = filtered
	}
	writeJSON(w, map[string]any{"data": devices, "count": len(devices)})
}

func (s *Server) apiDevice(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSONError(w, fmt.Errorf("设备 ID 非法"), http.StatusBadRequest)
		return
	}
	d, err := s.store.GetDevice(id)
	if err != nil {
		writeJSONError(w, fmt.Errorf("设备不存在"), http.StatusNotFound)
		return
	}
	params, _ := s.store.ListParams(id)
	tasks, _ := s.store.ListTasks(id, 50)
	pending, _ := s.store.PendingTaskCount(id)
	informs, _ := s.store.ListInforms(id, 20)
	writeJSON(w, map[string]any{
		"device":        d,
		"params":        params,
		"tasks":         tasks,
		"pending_tasks": pending,
		"informs":       informs,
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

// constantTimeEq 常量时间比较（token 比对防时序侧信道，两个壳共用）。
func constantTimeEq(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// writeJSONOrError 把服务层的 (payload, error) 翻译成 net/http 响应：
// APIError 带状态码与业务码，其余错误一律 500。
func writeJSONOrError(w http.ResponseWriter, payload any, err error) {
	if err != nil {
		var ae *APIError
		if stderrors.As(err, &ae) {
			writeJSONErrorCode(w, ae.Err, ae.Status, ae.Code)
			return
		}
		writeJSONErrorCode(w, err, http.StatusInternalServerError, CodeInternal)
		return
	}
	writeJSON(w, payload)
}

// writeJSONError 是最常见的「未知错误」出口：状态 500 + CodeInternal。
func writeJSONError(w http.ResponseWriter, err error, status int) {
	writeJSONErrorCode(w, err, status, codeForStatus(status))
}

// writeJSONErrorCode 写 JSON 错误体：{"code": <业务码>, "error": "<文案>"}。
//
// code 是给机器分支用的稳定契约，error 是给人看的文案（会改、会本地化，
// 不该被拿来当契约）。新增 code 字段属于**加法**，既有只读 error 的调用方不受影响。
func writeJSONErrorCode(w http.ResponseWriter, err error, status, bizCode int) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"code":  bizCode,
		"error": err.Error(),
	})
}

// basicInfo 组装详情页顶部「最基本的设备信息」。
// 数据模型根未知时不做猜测，直接按已有参数原样展示。
func basicInfo(d *store.Device, params []store.Param, aliases []store.ParamAlias) []kv {
	idx := make(map[string]string, len(params))
	for _, p := range params {
		idx[p.Name] = p.Value
	}
	get := func(names ...string) string {
		for _, n := range names {
			if v, ok := idx[n]; ok && v != "" {
				return v
			}
		}
		return ""
	}

	root := d.DataModelRoot
	if root == "" {
		root = "InternetGatewayDevice."
	}

	out := []kv{
		{"厂商", d.Manufacturer},
		{"型号", d.ModelName},
		{"序列号", d.SerialNumber},
		{"OUI", d.OUI},
		{"ProductClass", d.ProductClass},
		{"软件版本", d.SoftwareVersion},
		{"硬件版本", d.HardwareVersion},
		{"Spec 版本", d.SpecVersion},
		{"ProvisioningCode", d.ProvisioningCode},
		{"运行时长", formatUptime(get(root + "DeviceInfo.UpTime"))},
		{"外网 IP", d.ExternalIP},
		{"上报周期", intervalText(d.PeriodicInterval)},
		{"ConnectionRequestURL", d.ConnRequestURL},
		{"数据模型", dataModelLabel(d.DataModelRoot)},
		{"最近事件", d.LastEvents},
		{"最后上报", formatTime(d.LastInformAt)},
		{"最后启动", formatTime(d.LastBootAt)},
		{"来源 IP", d.SourceIP},
		{"User-Agent", d.UserAgent},
	}

	// 空值不展示，避免一屏的 "-"
	kept := out[:0]
	for _, x := range out {
		if strings.TrimSpace(x.V) != "" && x.V != "-" {
			kept = append(kept, x)
		}
	}

	// 光模块读数（收光 / 发光 / 温度 / 电压 / 偏流）：单独放在最后。
	//
	// 显示口径：**只要这台设备报过其中任意一项，就把这几行都列出来**，没报的那几项写 -。
	// 一项都不报就整组不显示 —— 跟 FTTR / WAN 区块一个规矩，不给没有光口的设备
	// 摆五行动 `-` 的空壳。
	//
	// 取值走映射表（各家私有参数名 + 原始值换算），没登记过的机型退回叶子名启发式。
	fields := ResolvePanelFields(aliases, params)
	anyReported := false
	for _, f := range fields {
		if strings.TrimSpace(f.Value) != "" {
			anyReported = true
			break
		}
	}
	if anyReported {
		for _, f := range fields {
			kept = append(kept, kv{f.Field.Label, orDash(f.Value)})
		}
	}
	return kept
}

// orDash 空值显示成 "-"（如实呈现：没读到就是没读到，不编数）。
func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}

// defaultFetchPath 给「读取参数子树」表单一个合理的默认值。
// 只是提示性的默认值，用户可以在界面上改。
func defaultFetchPath(d *store.Device) string {
	root := d.DataModelRoot
	if root == "" {
		root = "InternetGatewayDevice."
	}
	if root == "Device." {
		return "Device.WiFi."
	}
	return root + "LANDevice.1.WLANConfiguration."
}

func intervalText(sec int) string {
	if sec <= 0 {
		return ""
	}
	return (time.Duration(sec) * time.Second).String()
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.Local().Format("2006-01-02 15:04:05")
}

// formatTimeShort 只给时分秒，用在表格里节省宽度。
func formatTimeShort(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.Local().Format("15:04:05")
}

// formatUptime 把 TR-069 的秒数格式化成人看的。
// 直接接受字符串，因为 CPE 上报的 UpTime 就是字符串。
// dataModelLabel 把设备的数据模型根写成使用者看得懂的名字。
// 认不出来就原样显示 —— 不硬猜（有的设备根路径是厂商私有的）。
func dataModelLabel(root string) string {
	switch {
	case strings.HasPrefix(root, "InternetGatewayDevice."):
		return "TR-098"
	case strings.HasPrefix(root, "Device."):
		return "TR-181"
	}
	return root
}

func formatUptime(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	sec, err := strconv.ParseInt(v, 10, 64)
	if err != nil || sec < 0 {
		return v
	}
	d := sec / 86400
	h := (sec % 86400) / 3600
	m := (sec % 3600) / 60
	switch {
	case d > 0:
		return fmt.Sprintf("%d 天 %d 小时 %d 分", d, h, m)
	case h > 0:
		return fmt.Sprintf("%d 小时 %d 分", h, m)
	default:
		return fmt.Sprintf("%d 分 %d 秒", m, sec%60)
	}
}

// histHasRx 表示历史里出现过收光读数 —— 出现过就说明这条通道给过收光，
// 「读不到」只是这一轮没采到，不该按能力缺失显示。
func histHasRx(hist []store.OpticalSample) bool {
	for _, s := range hist {
		if s.RxDbm.Valid {
			return true
		}
	}
	return false
}
