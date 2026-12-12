package web

import (
	"fmt"
	"html/template"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/zy84338719/lightcat/internal/store"
)

// 面板设置页：在线修改两个监听端口与面板账号密码。
//
// 存在 settings 表里（跟其它配置一个地方），**重启后生效** ——
// 监听端口没法在不重启的情况下安全切换（换了端口，正在访问的这个连接就断了，
// 而且 CWMP 端口一断，在线设备会报「连不上 ACS」）。所以页面上如实写明「重启后生效」，
// 并把「当前生效」与「保存后使用」两栏并排显示，避免改完不知道为什么没变。
//
// settings 键：
//
//	listen      ACS（CWMP）监听地址
//	web_listen  面板监听地址（空 = 与 ACS 同一个端口，一套路由两用）
//	web_user    面板账号（空 = 不启用账号密码保护）
//	web_pass    面板密码散列（PBKDF2，见 auth.go）
//	api_token   机器端点（/api、/metrics）的 Bearer token，面板上设置；优先于启动参数
const (
	settingListen    = "listen"
	settingWebListen = "web_listen"
	settingWebUser   = "web_user"
	settingWebPass   = "web_pass"
	settingAPIToken  = "api_token"
)

// currentAPIToken 返回当前生效的机器端点 token：面板设置（settings 表）优先，
// 没设置（或被面板清空）时回落到启动参数 -api-token。每次请求查一条主键
// SELECT，量级无感 —— 换来的是「面板上改完立即生效，不用重启」。
func currentAPIToken(st *store.Store, opt Options) string {
	if st != nil {
		if v, ok, err := st.GetSetting(settingAPIToken); err == nil && ok {
			if t := strings.TrimSpace(v); t != "" {
				return t
			}
		}
	}
	return opt.APIToken
}

// RuntimeSettings 是「当前生效」那一栏的值。
//
// 监听地址是进程启动时定的（改它必须重启），账号密码则是可在线更新的
// （Creds 每次请求都读当前值，设置页保存后立即生效）。
type RuntimeSettings struct {
	ACSListen string
	WebListen string
	// Path 是 CWMP 端点路径（默认 /acs）：设置页拿它拼一个示例 ACS 地址。
	Path string
	// ACSURL 是**设备视角可达**的 ACS 对外地址（-acs-url 配置）：
	// 下发固件时文件 URL 用它拼（CPE 自己来拉文件，面板访问地址不一定设备可达）。
	// 空 = 未配置，固件页会用面板请求的 Host 兜底并提示核实。
	ACSURL string
	// FilesDir 是固件/配置文件在磁盘上的目录（页面上传落盘、内置文件服务从这读）。
	FilesDir string
}

// settingsView 是设置页要渲染的数据。
type settingsView struct {
	Runtime RuntimeSettings
	// 面板账号（当前生效值，改完立即生效）
	WebUser string
	WebAuth bool

	// 库里存着的监听地址（保存后重启才生效）
	StoredListen    string
	StoredWebListen string
	// HasPassword 表示已经设过密码（新密码留空 = 不修改）
	HasPassword bool
	// PendingPorts 表示监听地址改过、还没重启
	PendingPorts bool
	// CanRestart 表示这个运行方式支持「立即重启服务」（cmd/lightcat 注入了重启能力）
	CanRestart bool

	// Prometheus 对接（/metrics）：给设置页展示端点、token 状态与抓取示例。
	// token 全文只放进 data-copy 属性（登录管理员才能看到这页），正文里打码。
	APITokenSet   bool
	APIToken      string
	APITokenShort string
	APITokenFrom  string // "panel"（面板设置）/ "flag"（启动参数）/ ""（未配置）
	MetricsTarget string

	Notice    string
	NoticeErr bool

	// AuthOn 决定顶栏显不显示「退出」。
	AuthOn bool

	// 语言相关的公共数据（顶栏语言切换、给 JS 的译文）。
	Lang          string
	OtherLang     string
	OtherLangName string
	I18NJSON      template.JS

	// 重拨管家配置块
	Redial redialView

	// 共享顶栏（layout.html 的 topnav）要的三样：settingsView 是 struct，
	// mergeCommon 不注入，得显式带上。
	Section    string
	CanRefresh bool
	AlertCount int
	// Version 同样要显式带（struct 不走 mergeCommon）：顶栏的品牌名后要显示版本号。
	Version string
}

// handleSettings 渲染设置页。
func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	v := settingsView{
		Runtime:         s.opt.Runtime,
		StoredListen:    s.opt.Runtime.ACSListen,
		StoredWebListen: s.opt.Runtime.WebListen,
		Notice:          strings.TrimSpace(r.URL.Query().Get("msg")),
		NoticeErr:       r.URL.Query().Get("err") == "1",
	}
	if s.opt.Auth != nil {
		v.WebUser, _ = s.opt.Auth.Get()
		v.WebAuth = s.opt.Auth.Enabled()
	}
	if x, ok, err := s.store.GetSetting(settingListen); err == nil && ok && strings.TrimSpace(x) != "" {
		v.StoredListen = strings.TrimSpace(x)
	}
	if x, ok, err := s.store.GetSetting(settingWebListen); err == nil && ok {
		v.StoredWebListen = strings.TrimSpace(x)
	}
	if x, ok, err := s.store.GetSetting(settingWebPass); err == nil && ok {
		v.HasPassword = strings.TrimSpace(x) != ""
	}
	v.PendingPorts = v.StoredListen != v.Runtime.ACSListen ||
		v.StoredWebListen != v.Runtime.WebListen
	v.CanRestart = s.opt.Restart != nil
	v.AuthOn = s.authEnabled()
	v.Section = "settings"
	v.Version = Version
	v.Redial = s.buildRedialView("")

	// /metrics 抓取目标：/metrics 挂在面板监听上（单端口时与 ACS 同端口）。
	// 监听形如 ":17550" 时补上本机地址；已经带了主机就原样展示。
	v.MetricsTarget = s.metricsTarget()
	v.APIToken = currentAPIToken(s.store, s.opt)
	v.APITokenSet = v.APIToken != ""
	if v.APITokenSet {
		if len(v.APIToken) > 12 {
			v.APITokenShort = v.APIToken[:6] + "…" + v.APIToken[len(v.APIToken)-4:]
		} else {
			v.APITokenShort = "…"
		}
		if x, ok, err := s.store.GetSetting(settingAPIToken); err == nil && ok && strings.TrimSpace(x) != "" {
			v.APITokenFrom = "panel"
		} else {
			v.APITokenFrom = "flag"
		}
	}
	if n, err := s.store.CountAlerts(); err == nil {
		v.AlertCount = n
	}
	lang := s.langOf(w, r)
	common := s.pageCommon(lang)
	v.Lang = lang
	v.OtherLang = common["OtherLang"].(string)
	v.OtherLangName = common["OtherLangName"].(string)
	v.I18NJSON = common["I18NJSON"].(template.JS)
	s.renderLang(w, r, "settings.html", v)
}

// handleSettingsSave 保存设置（校验完再写库）。
// 同一路径接两块表单：主设置（监听/账号/Token）与重拨管家。主设置要求
// acs_listen 必填；只提交重拨表单时（带 redial_* 字段且没有 acs_listen）
// 只写重拨配置，不碰监听地址。
func (s *Server) handleSettingsSave(w http.ResponseWriter, r *http.Request) {
	back := "/settings"
	fail := func(msg string) {
		http.Redirect(w, r, back+"?msg="+url.QueryEscape(msg)+"&err=1", http.StatusSeeOther)
	}

	// 只存重拨配置的轻量提交
	if strings.TrimSpace(r.FormValue("acs_listen")) == "" && r.FormValue("redial_only") == "1" {
		s.saveRedialSettings(r)
		http.Redirect(w, r, back+"?msg="+url.QueryEscape("重拨配置已保存，立即生效"), http.StatusSeeOther)
		return
	}

	listen, err := normalizeListen(strings.TrimSpace(r.FormValue("acs_listen")))
	if err != nil {
		fail("ACS 监听地址不对：" + err.Error())
		return
	}
	if listen == "" {
		fail("ACS 监听地址不能为空")
		return
	}
	webListen, err := normalizeListen(strings.TrimSpace(r.FormValue("web_listen")))
	if err != nil {
		fail("面板监听地址不对：" + err.Error())
		return
	}

	authOn := r.FormValue("auth") == "1"
	// 保存前的状态：用来决定提示怎么写（改了什么才说什么）
	wasAuth := s.opt.Auth != nil && s.opt.Auth.Enabled()
	prevListen, _, _ := s.store.GetSetting(settingListen)
	prevWebListen, _, _ := s.store.GetSetting(settingWebListen)
	user := strings.TrimSpace(r.FormValue("web_user"))
	pass := r.FormValue("web_pass")
	pass2 := r.FormValue("web_pass2")
	storedPass := ""
	if x, ok, err := s.store.GetSetting(settingWebPass); err == nil && ok {
		storedPass = strings.TrimSpace(x)
	}
	hasPass := storedPass != ""

	if authOn {
		if !validPanelUser(user) {
			fail("面板账号要 2–32 位，只能用字母、数字与 . _ - @")
			return
		}
		if pass == "" && !hasPass {
			fail("启用了账号密码保护，就得设一个密码")
			return
		}
		if pass != "" && len(pass) < 6 {
			fail("密码至少 6 位")
			return
		}
		if pass != pass2 {
			fail("两次输入的密码不一样")
			return
		}
	} else if pass != "" && pass != pass2 {
		fail("两次输入的密码不一样")
		return
	}

	if err := s.store.SetSetting(settingListen, listen); err != nil {
		fail("保存失败：" + err.Error())
		return
	}
	if err := s.store.SetSetting(settingWebListen, webListen); err != nil {
		fail("保存失败：" + err.Error())
		return
	}
	if authOn {
		if err := s.store.SetSetting(settingWebUser, user); err != nil {
			fail("保存失败：" + err.Error())
			return
		}
		if pass != "" {
			hash, err := HashPassword(pass)
			if err != nil {
				fail("密码散列失败：" + err.Error())
				return
			}
			if err := s.store.SetSetting(settingWebPass, hash); err != nil {
				fail("保存失败：" + err.Error())
				return
			}
		}
	} else {
		// 关掉保护：把账号清空即可（散列留着不碍事，想彻底清可以自己删掉 web_pass）
		if err := s.store.SetSetting(settingWebUser, ""); err != nil {
			fail("保存失败：" + err.Error())
			return
		}
		user = ""
	}

	credsChanged := user != s.runtimeUser() || pass != "" || (!authOn && wasAuth)
	portsChanged := strings.TrimSpace(prevListen) != listen ||
		strings.TrimSpace(prevWebListen) != webListen

	// 账号密码**立即生效**（不用重启）：直接更新内存里那份凭据。
	if s.opt.Auth != nil {
		switch {
		case !authOn:
			s.opt.Auth.Set("", "")
		case pass != "":
			hash := ""
			if saved, ok, err := s.store.GetSetting(settingWebPass); err == nil && ok {
				hash = strings.TrimSpace(saved)
			}
			s.opt.Auth.Set(user, hash)
		default:
			// 只改了账号、没改密码：散列保持库里那份
			s.opt.Auth.Set(user, storedPass)
		}
		// Set() 会让 epoch 自增（旧登录态全部失效）——包括当前这一个浏览器，
		// 所以这里给当前会话补发一张新票，免得管理员改完密码反而被踢去登录页。
		if authOn {
			s.opt.Auth.setCookie(w, r)
		}
	}

	// API Token：留空 = 不修改；勾选「清除」= 删掉面板设置的值（回落到启动参数）。
	// 写进 settings 表，两个鉴权口每请求动态读取 —— 立即生效，不用重启。
	tokenClear := r.FormValue("api_token_clear") == "1"
	newToken := strings.TrimSpace(r.FormValue("api_token"))
	tokenChanged := false
	if newToken != "" && tokenClear {
		fail("API Token 要么填新值、要么勾选清除，不能同时")
		return
	}
	if newToken != "" {
		if len(newToken) < 16 {
			fail("API Token 太短：至少 16 位（点「生成」可以现场造一个）")
			return
		}
		if strings.ContainsAny(newToken, " \t\r\n") {
			fail("API Token 不能包含空白字符")
			return
		}
		if err := s.store.SetSetting(settingAPIToken, newToken); err != nil {
			fail("保存失败：" + err.Error())
			return
		}
		tokenChanged = true
	} else if tokenClear {
		if err := s.store.SetSetting(settingAPIToken, ""); err != nil {
			fail("保存失败：" + err.Error())
			return
		}
		tokenChanged = true
	}

	// 重拨管家配置（独立表单 redial_only=1 提交；主表单不带 redial_*，不能误清）
	if r.FormValue("redial_only") == "1" {
		s.saveRedialSettings(r)
	}

	// 提示只说「改了哪一类、什么时候生效」——新地址就在上面输入框里，不重复念一遍
	var parts []string
	switch {
	case authOn && credsChanged:
		parts = append(parts, "账号密码已生效")
	case !authOn && wasAuth:
		parts = append(parts, "已关闭账号密码保护")
	case !authOn:
		parts = append(parts, "账号密码保护保持关闭")
	}
	if portsChanged {
		parts = append(parts, "监听地址重启服务后生效")
	}
	if tokenChanged {
		parts = append(parts, "API Token 已生效")
	}
	msg := "已保存。"
	if len(parts) > 0 {
		msg = "已保存。" + strings.Join(parts, "；") + "。"
	}
	http.Redirect(w, r, back+"?msg="+url.QueryEscape(msg), http.StatusSeeOther)
}

// normalizeListen 规整监听地址：接受 "9090"、":9090"、"0.0.0.0:9090"、"[::1]:9090"。
// 空串表示「与 ACS 同一个端口」（面板监听才允许，调用方判断）。
func normalizeListen(v string) (string, error) {
	if v == "" {
		return "", nil
	}
	if !strings.Contains(v, ":") {
		v = ":" + v
	}
	host, port, err := net.SplitHostPort(v)
	if err != nil {
		return "", fmt.Errorf("要写成 [主机]:端口，例如 :9090（%v）", err)
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return "", fmt.Errorf("端口要在 1–65535 之间")
	}
	if host != "" {
		if ip := net.ParseIP(host); ip == nil && host != "localhost" {
			return "", fmt.Errorf("主机部分要写 IP（或留空表示所有网卡）")
		}
	}
	return net.JoinHostPort(host, port), nil
}

// runtimeUser 返回当前在用的面板账号（没启用就是空串）。
func (s *Server) runtimeUser() string {
	if s.opt.Auth == nil {
		return ""
	}
	u, _ := s.opt.Auth.Get()
	return u
}
