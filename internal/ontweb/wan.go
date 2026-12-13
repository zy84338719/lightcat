// WAN 连接读写与光猫重拨（换公网 IP）—— ontweb 通道唯一的写操作。
//
// 为什么存在：华为/联通定制光猫（V271-20 等）Web 后台没有「断开/重拨」按钮，
// 只能把 WAN 的 ConnectionTrigger 在 Manual ↔ AlwaysOn 之间切一圈；运营商的
// UDP QoS 惩罚绑在当前公网 IP 上，重新拨号拿到新 IP 就解除了。参考实现是
// luci-app-modem-redial（Python），这里按同一握手与页面约定移植到 Go，
// 并沿用 profile 配方机制（页面路径/正则都是数据，换机型加配方）。
//
// 写操作边界：本文件只做「重拨」这一件事（切拨号模式 + 会话释放），不做任意
// 参数写入。紧急安全回滚保证绝不会把光猫卡在 Manual（断网）状态。
package ontweb

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// WanConn 是光猫 WAN 列表里的一条连接（getwanlist.asp 的 new WanPPP(…)）。
//
// 字段下标对齐华为 V5R023 的 WanPPP 构造实参：
//
//	0 domain, 3 ConnectionTrigger, 5 ConnectionStatus, 8 Name, 14 IPAddress
type WanConn struct {
	Domain  string // 参数域，如 InternetGatewayDevice.WANDevice.1.WANConnectionDevice.1.WANPPPConnection.1.
	Trigger string // AlwaysOn / Manual / OnDemand …
	Status  string // Connected / Connecting / Disconnected …
	Name    string // 2_INTERNET_R_VID_3961 之类
	IP      string // 公网 IP；未连上时是 0.0.0.0 或空
}

// Trigger / Status 的常见取值（展示用，不做强约束）。
const (
	TriggerAlwaysOn = "AlwaysOn"
	TriggerManual   = "Manual"
	StatusConnected = "Connected"
)

var (
	wanPPPRe = regexp.MustCompile(`new\s+WanPPP\((.*?)\)`)
	// wanASP 页里的页面操作 token（input name=onttoken / id=hwonttoken）
	ontTokenAltRe  = regexp.MustCompile(`(?i)(?:id|name)=["']?(?:hwonttoken|onttoken)["']?[^>]*value=["']?([0-9a-fA-F]+)`)
	ontTokenAltRe2 = regexp.MustCompile(`(?i)<input[^>]*name=["']?onttoken["']?[^>]*value=["']?([0-9a-fA-F]+)`)
	randTokenRe    = regexp.MustCompile(`[0-9a-fA-F]{16,}`)
)

// parseWanList 解析 getwanlist.asp 的 HTML/JS 片段（纯函数，便于测试）。
func parseWanList(page string) []WanConn {
	var out []WanConn
	for _, m := range wanPPPRe.FindAllStringSubmatch(page, -1) {
		raw := splitWanArgs(m[1])
		if len(raw) < 15 {
			continue
		}
		out = append(out, WanConn{
			Domain:  raw[0],
			Trigger: raw[3],
			Status:  raw[5],
			Name:    hexDecode(raw[8]),
			IP:      hexDecode(raw[14]),
		})
	}
	return out
}

// splitWanArgs 按逗号切 WanPPP 实参，保留引号内的逗号（名称里偶发）。
// 实参本身是带引号的字符串字面量，值里的非 ASCII 是 \xNN 转义。
func splitWanArgs(s string) []string {
	var parts []string
	var cur strings.Builder
	inStr := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		switch {
		case ch == '"' && (i == 0 || s[i-1] != '\\'):
			inStr = !inStr
			cur.WriteByte(ch)
		case ch == ',' && !inStr:
			parts = append(parts, trimWanArg(cur.String()))
			cur.Reset()
		default:
			cur.WriteByte(ch)
		}
	}
	if cur.Len() > 0 {
		parts = append(parts, trimWanArg(cur.String()))
	}
	return parts
}

func trimWanArg(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, `"'`)
	return strings.TrimSpace(s)
}

// WANList 拉取全部 WAN 连接。
func (c *Client) WANList() ([]WanConn, error) {
	page, err := c.doGet(c.prof.WanListPage)
	if err != nil {
		return nil, fmt.Errorf("拉 WAN 列表失败: %w", err)
	}
	rows := parseWanList(page)
	if len(rows) == 0 && strings.TrimSpace(page) != "" &&
		!strings.Contains(page, "WanPPP") {
		// 页面拿到了但既没有 WanPPP 也没有解析结果 —— 多半是登录过期或配方不对
		return nil, fmt.Errorf("WAN 列表页认不出任何连接：页面结构与内置配方不符（配方：%s，页面：%s）",
			c.prof.Name, c.prof.WanListPage)
	}
	return rows, nil
}

// FindWAN 按名称子串找 WAN（大小写不敏感），找不到返回 nil。
func FindWAN(list []WanConn, nameSubstr string) *WanConn {
	want := strings.ToUpper(strings.TrimSpace(nameSubstr))
	for i := range list {
		if want == "" || strings.Contains(strings.ToUpper(list[i].Name), want) {
			return &list[i]
		}
	}
	return nil
}

// pageToken 从页面里抠 onttoken；找不到再试 GetRandToken 兜底。
func (c *Client) pageToken(page string) string {
	if m := c.prof.tokenRe.FindStringSubmatch(page); m != nil {
		return m[1]
	}
	if m := ontTokenAltRe.FindStringSubmatch(page); m != nil {
		return m[1]
	}
	if m := ontTokenAltRe2.FindStringSubmatch(page); m != nil {
		return m[1]
	}
	return c.randToken()
}

// randToken 走 GetRandToken.asp 拿当前会话随机 token（官方 logoutfunc 路径）。
func (c *Client) randToken() string {
	if c.prof.RandTokenPath == "" {
		return ""
	}
	raw, err := c.doPost(c.prof.RandTokenPath, "application/x-www-form-urlencoded", "")
	if err != nil {
		return ""
	}
	raw = strings.TrimSpace(strings.TrimPrefix(raw, "\ufeff"))
	if m := randTokenRe.FindString(raw); m != "" {
		return m
	}
	return raw
}

// SetConnectionTrigger 切换拨号方式（Manual / AlwaysOn）。带 403 重登录重试。
func (c *Client) SetConnectionTrigger(domain, trigger string) error {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Second)
			if err := c.Login(); err != nil {
				lastErr = err
				continue
			}
		}
		// 先抓 wan.asp 拿页面 token（与参考实现一致）
		page, err := c.doGet(c.prof.WanPage)
		if err != nil {
			lastErr = err
			continue
		}
		token := c.pageToken(page)
		form := url.Values{}
		form.Set("y.ConnectionTrigger", trigger)
		if token != "" {
			form.Set("x.X_HW_Token", token)
		}
		reqURL := c.prof.SetTriggerPath
		if reqURL == "" {
			reqURL = "/complex.cgi"
		}
		// y=<domain>&RequestFile=… 的查询串与参考实现一致
		q := "?y=" + url.QueryEscape(domain) + "&RequestFile=" +
			url.QueryEscape(strings.TrimPrefix(c.prof.ConfirmWanPage, "/"))
		_, err = c.doPost(reqURL+q, "application/x-www-form-urlencoded", form.Encode())
		if err == nil {
			return nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("切换拨号方式失败（trigger=%s）", trigger)
	}
	return lastErr
}

// Logout 注销 Web 会话、释放光猫单用户登录锁。失败不报错 ——
// 华为光猫处理注销时可能直接断 TCP，会话其实已经销毁。
func (c *Client) Logout() error {
	token := c.randToken()
	form := url.Values{}
	if token != "" {
		form.Set("x.X_HW_Token", token)
	}
	path := c.prof.LogoutPath
	if path == "" {
		path = "/logout.cgi?RequestFile=html/logout.html"
	}
	_, err := c.doPost(path, "application/x-www-form-urlencoded", form.Encode())
	return err // 调用方自行决定是否忽略
}

// WanStatus 是重拨过程中的 WAN 状态快照（探测轮询用）。
type WanStatus struct {
	Status  string
	Trigger string
	IP      string
}

// WANQueryResult 是 QueryWAN 的完整结果（含名称与 domain）。
type WANQueryResult struct {
	Domain  string
	Name    string
	Status  string
	Trigger string
	IP      string
}

// QueryWAN 登录并查询目标 WAN 状态，结束自行 logout（释放单用户锁）。
// 面板状态卡片 / CLI --status 用这条路径。
func (c *Client) QueryWAN(nameSubstr string) (WANQueryResult, error) {
	if err := c.Login(); err != nil {
		return WANQueryResult{}, err
	}
	defer func() { _ = c.Logout() }()
	list, err := c.WANList()
	if err != nil {
		return WANQueryResult{}, err
	}
	w := FindWAN(list, nameSubstr)
	if w == nil {
		return WANQueryResult{}, fmt.Errorf("未找到包含 %q 的 WAN 连接", nameSubstr)
	}
	return WANQueryResult{
		Domain:  w.Domain,
		Name:    w.Name,
		Status:  w.Status,
		Trigger: w.Trigger,
		IP:      w.IP,
	}, nil
}

// CloseSession 显式注销（QueryWAN 已自动注销，这里给接口对齐用）。
func (c *Client) CloseSession() error { return c.Logout() }

// WanStatusByDomain 按 domain 查当前 WAN 状态。
func (c *Client) WanStatusByDomain(domain string) (WanStatus, error) {
	list, err := c.WANList()
	if err != nil {
		return WanStatus{}, err
	}
	for _, w := range list {
		if w.Domain == domain {
			return WanStatus{Status: w.Status, Trigger: w.Trigger, IP: w.IP}, nil
		}
	}
	return WanStatus{}, fmt.Errorf("domain 已不在 WAN 列表中: %s", domain)
}

// RedialLogFn 是重拨过程的进度回调（面板日志流 / CLI 输出共用）。
type RedialLogFn func(step string)

// RedialResult 是一次重拨的结果。
type RedialResult struct {
	Success    bool
	OldIP      string
	NewIP      string
	WANName    string
	Domain     string
	Elapsed    time.Duration
	FailReason string
	// Recovered 表示中途失败但紧急回滚成功（光猫没卡在 Manual）。
	Recovered bool
}

// RedialOptions 控制一次重拨。
type RedialOptions struct {
	// WANName 是目标 WAN 名称子串（如 2_INTERNET_R_VID_3961）。
	WANName string
	// PauseSeconds 是切 Manual 后等待 PPPoE 彻底下线的秒数（参考默认 3）。
	PauseSeconds int
	// WaitAttempts / WaitInterval 是切回 AlwaysOn 后等新 IP 的轮询参数。
	WaitAttempts int
	WaitInterval time.Duration
	// Log 是进度回调，可为 nil。
	Log RedialLogFn
}

// RedialWAN 执行完整重拨：登录 → 找 WAN → Manual → 等待 → AlwaysOn →
// 等新 IP → 紧急回滚兜底 → 注销释放会话锁。
//
// 参考 luci-app-modem-redial 的 redial_wan()，三步流程与安全边界一致：
// 只要切过 Manual，finally 里一定会尝试强制回 AlwaysOn，绝不把光猫留在断网态。
func (c *Client) RedialWAN(opt RedialOptions) RedialResult {
	start := time.Now()
	res := RedialResult{OldIP: "未知"}
	logf := opt.Log
	if logf == nil {
		logf = func(string) {}
	}
	if opt.PauseSeconds <= 0 {
		opt.PauseSeconds = 3
	}
	if opt.WaitAttempts <= 0 {
		opt.WaitAttempts = 15
	}
	if opt.WaitInterval <= 0 {
		opt.WaitInterval = 2 * time.Second
	}

	switchedManual := false
	switchedAuto := false
	var domain string
	fail := func(reason string) RedialResult {
		res.FailReason = reason
		res.Elapsed = time.Since(start)
		// 紧急安全回滚
		if switchedManual && !switchedAuto && domain != "" {
			logf("[!] 检测到光猫处于【手动】状态，正在执行紧急安全恢复...")
			for i := 0; i < 3; i++ {
				time.Sleep(time.Second)
				if err := c.Login(); err != nil {
					logf(fmt.Sprintf("[-] 紧急恢复第 %d 次登录失败: %v", i+1, err))
					continue
				}
				if err := c.SetConnectionTrigger(domain, TriggerAlwaysOn); err == nil {
					logf("[+] 紧急恢复成功：WAN 已强行设为【自动】(AlwaysOn)！")
					switchedAuto = true
					res.Recovered = true
					break
				} else {
					logf(fmt.Sprintf("[-] 紧急恢复第 %d 次失败: %v", i+1, err))
				}
			}
		}
		logf("[*] 正在退出光猫登录后台，释放单用户会话锁...")
		_ = c.Logout()
		return res
	}

	logf(fmt.Sprintf("正在登录光猫后台 (%s) ...", c.base))
	if err := c.Login(); err != nil {
		return fail("登录光猫失败，请检查账号密码或光猫连接状态: " + err.Error())
	}
	logf("[+] 登录成功！")

	logf(fmt.Sprintf("正在查找目标 WAN 连接: %s ...", opt.WANName))
	list, err := c.WANList()
	if err != nil {
		return fail(err.Error())
	}
	target := FindWAN(list, opt.WANName)
	if target == nil {
		return fail(fmt.Sprintf("未找到包含 %q 的 WAN 连接", opt.WANName))
	}
	domain = target.Domain
	res.Domain = domain
	res.WANName = target.Name
	res.OldIP = target.IP
	if res.OldIP == "" {
		res.OldIP = "未知"
	}
	logf(fmt.Sprintf("[+] 找到目标连接: %s (当前IP: %s, 模式: %s)", target.Name, res.OldIP, target.Trigger))

	logf("[步骤 1/3] 正在将拨号方式切换为【手动】(Manual)，断开当前连接...")
	if err := c.SetConnectionTrigger(domain, TriggerManual); err != nil {
		return fail("切换【手动】拨号方式失败: " + err.Error())
	}
	switchedManual = true
	logf("[+] 切换为【手动】成功，PPPoE 正在下线...")

	logf(fmt.Sprintf("[步骤 2/3] 等待 %d 秒 ...", opt.PauseSeconds))
	time.Sleep(time.Duration(opt.PauseSeconds) * time.Second)

	logf("[步骤 3/3] 正在将拨号方式切换回【自动】(AlwaysOn)，触发重新拨号...")
	if err := c.SetConnectionTrigger(domain, TriggerAlwaysOn); err != nil {
		logf("[-] 首次切换【自动】失败，正在尝试重新建立会话重试...")
		time.Sleep(time.Second)
		_ = c.Login()
		if err2 := c.SetConnectionTrigger(domain, TriggerAlwaysOn); err2 != nil {
			return fail("切换【自动】拨号方式失败: " + err2.Error())
		}
	}
	switchedAuto = true
	logf("[+] 切换为【自动】成功，等待光猫获取新 IP...")

	var newIP string
	for attempt := 1; attempt <= opt.WaitAttempts; attempt++ {
		time.Sleep(opt.WaitInterval)
		st, err := c.WanStatusByDomain(domain)
		if err != nil {
			logf(fmt.Sprintf("    - 探测 %02d 出错: %v", attempt, err))
			continue
		}
		logf(fmt.Sprintf("    - 探测 %02d: 状态=%s, 模式=%s, IP=%s", attempt, st.Status, st.Trigger, st.IP))
		if st.Status == StatusConnected && st.IP != "" && st.IP != "0.0.0.0" {
			newIP = st.IP
			break
		}
	}

	res.Elapsed = time.Since(start)
	if newIP == "" {
		return fail("超时未检测到连接完全上线并获取有效公网 IP")
	}
	res.NewIP = newIP
	res.Success = true
	logf(strings.Repeat("-", 60))
	logf("[✓] 重新拨号成功！")
	logf(fmt.Sprintf("    - 重拨前 IP: %s", res.OldIP))
	logf(fmt.Sprintf("    - 重拨后 IP: %s", res.NewIP))
	if res.NewIP == res.OldIP {
		logf("[!] 本次重拨获取的 IP 与原 IP 相同（局端分配策略），如需换段可适当延长断开时间。")
	} else {
		logf("[✓] 成功获取到全新的公网 IP！")
	}
	logf("[*] 正在退出光猫登录后台，释放单用户会话锁...")
	_ = c.Logout()
	logf("[*] 重拨换IP流程结束。")
	return res
}

// FormatWanStatus 把英文状态翻成中文（面板展示口径与参考实现一致）。
func FormatWanStatus(status string) string {
	switch status {
	case StatusConnected:
		return "已连接"
	case "Connecting":
		return "连接中"
	case "Disconnected", "Disconnecting":
		return "已断开"
	case "":
		return "未知"
	default:
		return status
	}
}

// FormatTrigger 把拨号模式翻成中文。
func FormatTrigger(t string) string {
	switch t {
	case TriggerAlwaysOn:
		return "自动拨号"
	case TriggerManual:
		return "手动拨号"
	case "OnDemand":
		return "按需拨号"
	case "":
		return "未知"
	default:
		return t
	}
}

// ParseInt 是给调用方的小工具（配置串 → int，带默认）。
func ParseInt(s string, def int) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return def
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return def
	}
	return n
}
