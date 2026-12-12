// WAN 编辑 / 新增 / 删除（吸收自上游 go-acs v1.3.0）。
package web

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/zy84338719/lightcat/internal/store"
)

// wanServiceOptions 是「服务类型」（X_HW_SERVICELIST）的候选值。
var wanServiceOptions = []string{"INTERNET", "TR069", "TR069_INTERNET", "IPTV", "VOIP", "OTHER"}

// WanBindingKey 是接口绑定的一个复选框键。
type WanBindingKey struct {
	Key   string
	Label string
}

// wanBindingKeys 是华为 X_HW_LANBIND 下的绑定项（LAN 口 + SSID），按界面顺序。
var wanBindingKeys = []WanBindingKey{
	{"Lan1", "LAN1"}, {"Lan2", "LAN2"}, {"Lan3", "LAN3"}, {"Lan4", "LAN4"},
	{"SSID1", "SSID1"}, {"SSID2", "SSID2"}, {"SSID3", "SSID3"}, {"SSID4", "SSID4"},
	{"SSID5", "SSID5"}, {"SSID6", "SSID6"}, {"SSID7", "SSID7"}, {"SSID8", "SSID8"},
}

// WanFormField 是「编辑 WAN」弹窗里的一个字段。
type WanFormField struct {
	Key      string
	Label    string
	Kind     string // text | number | password | bool | select | bindgroup
	Param    string
	Value    string
	Type     string
	Options  []WifiOption
	ReadOnly bool
	Hint     string
	Bindings []WanBinding
}

// WanBinding 是接口绑定的一个复选框。
type WanBinding struct {
	Key   string
	Label string
	Param string
	Type  string
	On    bool
}

// wanFieldDef 描述「表单字段 → 设备参数叶子名」。
var wanFieldDefs = []struct {
	key, label, kind, leaf, hint string
}{
	{"enable", "启用", "bool", ".Enable", ""},
	{"name", "连接名称", "text", ".Name", "华为把 VLAN 编在名字末尾（如 _VID_14），改 VLAN 时这里会自动同步"},
	{"vlan", "VLAN 标签", "number", ".X_HW_VLAN", "0 = 不打 VLAN 标签；改完可能需要设备重新拨号"},
	{"conn_type", "连接类型", "select", ".ConnectionType", ""},
	{"service", "服务类型", "select", ".X_HW_SERVICELIST", "INTERNET / TR069 / IPTV …"},
	{"addressing", "寻址方式", "select", ".AddressingType", ""},
	{"nat", "启用 NAT", "bool", ".NATEnabled", ""},
	{"username", "PPPoE 用户名", "text", ".Username", ""},
	{"password", "PPPoE 密码", "password", ".Password", "为空表示不修改"},
	{"ip", "IP 地址", "text", ".ExternalIPAddress", "DHCP 下由服务器分配"},
	{"mask", "子网掩码", "text", ".SubnetMask", ""},
	{"gateway", "默认网关", "text", ".DefaultGateway", ""},
	{"dns", "DNS 服务器", "text", ".DNSServers", "多个地址用逗号分隔"},
	{"mtu", "MTU", "number", ".MaxMTUSize", ""},
}

// WanForm 为一条 WAN 连接生成编辑表单。设备没报的字段就不出。
func WanForm(link WanLink, params []store.Param) []WanFormField {
	prefix := link.Path
	lowPrefix := strings.ToLower(prefix + ".")
	sub := make([]store.Param, 0, 64)
	for _, p := range params {
		if strings.HasPrefix(strings.ToLower(p.Name), lowPrefix) {
			sub = append(sub, p)
		}
	}
	if len(sub) == 0 {
		return nil
	}
	writableKnown := hasWritableInfo(sub)

	find := func(leaf string) (store.Param, bool) {
		want := strings.ToLower(prefix + leaf)
		for _, p := range sub {
			if strings.ToLower(p.Name) == want {
				return p, true
			}
		}
		return store.Param{}, false
	}

	out := make([]WanFormField, 0, len(wanFieldDefs))
	for _, def := range wanFieldDefs {
		p, ok := find(def.leaf)
		if !ok {
			continue
		}
		f := WanFormField{
			Key:      def.key,
			Label:    def.label,
			Kind:     def.kind,
			Param:    p.Name,
			Value:    p.Value,
			Type:     p.ValueType,
			Hint:     def.hint,
			ReadOnly: !p.Writable && writableKnown,
		}
		if def.key == "password" {
			f.Value = ""
		}
		switch def.key {
		case "conn_type":
			if src, ok := find(".PossibleConnectionTypes"); ok {
				for _, v := range strings.Split(src.Value, ",") {
					if v = strings.TrimSpace(v); v != "" {
						f.Options = append(f.Options, WifiOption{Value: v, Label: v})
					}
				}
			}
			if len(f.Options) == 0 {
				f.Options = []WifiOption{
					{Value: "IP_Routed", Label: "IP_Routed"},
					{Value: "IP_Bridged", Label: "IP_Bridged"},
				}
			}
		case "addressing":
			f.Options = []WifiOption{
				{Value: "DHCP", Label: "DHCP"},
				{Value: "Static", Label: "静态"},
			}
		case "service":
			seen := false
			for _, v := range wanServiceOptions {
				f.Options = append(f.Options, WifiOption{Value: v, Label: v})
				if v == f.Value {
					seen = true
				}
			}
			if f.Value != "" && !seen {
				f.Options = append(f.Options, WifiOption{Value: f.Value, Label: f.Value})
			}
		}
		out = append(out, f)
	}

	if bf, ok := wanBindingsField(sub, prefix); ok {
		out = append(out, bf)
	}
	return out
}

// wanBindingsField 把 X_HW_LANBIND 下的 12 个开关收成一个 bindgroup 字段。
func wanBindingsField(sub []store.Param, prefix string) (WanFormField, bool) {
	f := WanFormField{Key: "bindings", Label: "接口绑定", Kind: "bindgroup", Param: prefix + ".X_HW_LANBIND."}
	for _, b := range wanBindingKeys {
		want := strings.ToLower(prefix + ".X_HW_LANBIND." + b.Key + "Enable")
		for _, p := range sub {
			if strings.ToLower(p.Name) == want {
				f.Bindings = append(f.Bindings, WanBinding{
					Key: b.Key, Label: b.Label, Param: p.Name, Type: p.ValueType,
					On: strings.TrimSpace(p.Value) == "1",
				})
				break
			}
		}
	}
	if len(f.Bindings) == 0 {
		return WanFormField{}, false
	}
	return f, true
}

// wanVLANInName 把连接名末尾的 _VID_<n> 换掉（vlan=0 时留空）。
func wanVLANInName(name string, vlan int) string {
	re := regexp.MustCompile(`(?i)_VID_(\d*)$`)
	if !re.MatchString(name) {
		return name
	}
	suffix := "_VID_"
	if vlan > 0 {
		suffix = "_VID_" + strconv.Itoa(vlan)
	}
	return re.ReplaceAllString(name, suffix)
}

// handleWanAdd 处理「新增 WAN」。
func (s *Server) handleWanAdd(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		s.handleNotFound(w, r)
		return
	}
	back := "/devices/" + strconv.FormatInt(id, 10)
	if _, err := s.store.GetDevice(id); err != nil {
		s.handleNotFound(w, r)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "表单解析失败", http.StatusBadRequest)
		return
	}
	fail := func(msg string) {
		http.Redirect(w, r, back+"?msg="+url.QueryEscape(msg)+"&err=1", http.StatusSeeOther)
	}

	kind := strings.TrimSpace(r.FormValue("kind"))
	switch kind {
	case "ip_routed", "ip_bridged", "ppp_routed", "ppp_bridged":
	default:
		fail("连接类型不合法")
		return
	}
	service := strings.ToUpper(strings.TrimSpace(r.FormValue("service")))
	if service == "" {
		service = "INTERNET"
	}
	okSvc := false
	for _, v := range wanServiceOptions {
		if v == service {
			okSvc = true
		}
	}
	if !okSvc {
		fail("服务类型不合法")
		return
	}
	vlan, err := strconv.Atoi(strings.TrimSpace(r.FormValue("vlan")))
	if err != nil {
		vlan = 0
	}
	if vlan < 0 || vlan > 4094 {
		fail("VLAN 必须是 0–4094 的整数")
		return
	}
	addr := strings.TrimSpace(r.FormValue("addressing"))
	if addr != "Static" {
		addr = "DHCP"
	}
	bindings := map[string]bool{}
	for _, b := range wanBindingKeys {
		bindings[b.Key] = r.FormValue("bind_"+b.Key) != ""
	}
	plan := store.WANPlan{
		Kind:       kind,
		Service:    service,
		VLAN:       vlan,
		Name:       strings.TrimSpace(r.FormValue("name")),
		Addressing: addr,
		Username:   strings.TrimSpace(r.FormValue("username")),
		Password:   r.FormValue("password"),
		NAT:        r.FormValue("nat") != "",
		Bindings:   bindings,
	}
	if s.ctrl == nil {
		http.Error(w, "未接入控制接口", http.StatusInternalServerError)
		return
	}
	if err := s.ctrl.CreateWAN(id, plan); err != nil {
		fail("新建失败：" + err.Error())
		return
	}
	msg := fmt.Sprintf("已开始新建 WAN（%s / %s / VLAN %d）：建对象 → 建连接 → 下发参数，结果在下面的任务列表里。",
		kind, service, vlan)
	http.Redirect(w, r, back+"?msg="+url.QueryEscape(msg), http.StatusSeeOther)
}

// handleWanDelete 处理「删除这条 WAN」。
func (s *Server) handleWanDelete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		s.handleNotFound(w, r)
		return
	}
	back := "/devices/" + strconv.FormatInt(id, 10)
	if _, err := s.store.GetDevice(id); err != nil {
		s.handleNotFound(w, r)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "表单解析失败", http.StatusBadRequest)
		return
	}
	path := strings.TrimSpace(r.FormValue("path"))
	if path == "" {
		http.Redirect(w, r, back+"?msg="+url.QueryEscape("缺少要删除的连接路径")+"&err=1", http.StatusSeeOther)
		return
	}
	if !strings.HasSuffix(path, ".") {
		path += "."
	}
	if s.ctrl == nil {
		http.Error(w, "未接入控制接口", http.StatusInternalServerError)
		return
	}
	if err := s.ctrl.DeleteWAN(id, path); err != nil {
		http.Redirect(w, r, back+"?msg="+url.QueryEscape("删除失败："+err.Error())+"&err=1", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, back+"?msg="+url.QueryEscape("已开始删除该 WAN 连接，结果在任务列表里"), http.StatusSeeOther)
}

// WanFormView 是详情页「编辑 WAN」弹窗里的一块（一条连接 + 它的字段）。
type WanFormView struct {
	Link   WanLink
	Fields []WanFormField
}

// handleWanSave 处理「编辑 WAN」弹窗的提交：只把真正变了的字段拼成 SetParameterValues。
//
// 和 WiFi 编辑一个规矩：没变的字段不下发。WAN 比 WiFi 更要紧 —— 改错可能直接断网，
// 少写一个参数就少一分风险。
func (s *Server) handleWanSave(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		s.handleNotFound(w, r)
		return
	}
	back := "/devices/" + strconv.FormatInt(id, 10)
	if _, err := s.store.GetDevice(id); err != nil {
		s.handleNotFound(w, r)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "表单解析失败", http.StatusBadRequest)
		return
	}

	params, err := s.store.ListParams(id)
	if err != nil {
		http.Error(w, "读取参数失败: "+err.Error(), http.StatusInternalServerError)
		return
	}
	wan, _ := WanOverview(params)

	var sets []store.Param
	bad := ""
	for i, link := range wan {
		idx := strconv.Itoa(i)
		if r.Form.Get("conn_"+idx) == "" {
			continue
		}
		fields := WanForm(link, params)
		byKey := make(map[string]WanFormField, len(fields))
		for _, f := range fields {
			byKey[f.Key] = f
		}

		var changed []store.Param
		changedKey := map[string]bool{}
		for _, f := range fields {
			if f.Kind == "bindgroup" {
				for _, b := range f.Bindings {
					k := "c" + idx + "_bind_" + b.Key
					if r.Form.Get("h_"+k) == "" {
						continue
					}
					on := r.Form.Get(k) != ""
					if on == b.On {
						continue
					}
					v := "0"
					if on {
						v = "1"
					}
					changed = append(changed, store.Param{Name: b.Param, Value: v, ValueType: b.Type})
					changedKey["bindings"] = true
				}
				continue
			}
			if f.ReadOnly {
				continue
			}
			formKey := "c" + idx + "_" + f.Key
			var v string
			switch f.Kind {
			case "bool":
				if r.Form.Get("h_"+formKey) == "" {
					continue
				}
				if r.Form.Get(formKey) != "" {
					v = "1"
				} else {
					v = "0"
				}
			case "password":
				raw, ok := r.Form[formKey]
				if !ok {
					continue
				}
				v = strings.TrimSpace(raw[0])
				if v == "" {
					continue
				}
			default:
				raw, ok := r.Form[formKey]
				if !ok {
					continue
				}
				v = strings.TrimSpace(raw[0])
			}

			switch f.Key {
			case "vlan":
				n, err := strconv.Atoi(v)
				if err != nil || n < 0 || n > 4094 {
					bad = "VLAN 必须是 0–4094 的整数"
				}
			case "mtu":
				n, err := strconv.Atoi(v)
				if err != nil || n < 68 || n > 9000 {
					bad = "MTU 超出合理范围（68–9000）"
				}
			case "conn_type", "addressing", "service":
				if v != "" && !hasOption(f.Options, v) {
					bad = "「" + f.Label + "」只能从设备给的可选值里选"
				}
			}
			if bad != "" {
				break
			}
			if v == f.Value {
				continue
			}
			changed = append(changed, store.Param{Name: f.Param, Value: v, ValueType: f.Type})
			changedKey[f.Key] = true
		}
		if bad != "" {
			break
		}

		// VLAN 与连接名联动：华为连接名末尾带 _VID_<n>，只改 VLAN 不改名字会名不副实。
		if changedKey["vlan"] && !changedKey["name"] {
			if nf, ok := byKey["name"]; ok && !nf.ReadOnly {
				vlan := 0
				for _, p := range changed {
					if p.Name == byKey["vlan"].Param {
						vlan, _ = strconv.Atoi(p.Value)
					}
				}
				if newName := wanVLANInName(nf.Value, vlan); newName != nf.Value {
					changed = append(changed, store.Param{Name: nf.Param, Value: newName, ValueType: nf.Type})
				}
			}
		}
		sets = append(sets, changed...)
	}

	if bad != "" {
		http.Redirect(w, r, back+"?msg="+url.QueryEscape(bad)+"&err=1", http.StatusSeeOther)
		return
	}
	if len(sets) == 0 {
		http.Redirect(w, r, back+"?msg="+url.QueryEscape("没有检测到改动，未下发任何参数。"), http.StatusSeeOther)
		return
	}
	if s.ctrl == nil {
		http.Error(w, "未接入控制接口", http.StatusInternalServerError)
		return
	}
	if err := s.ctrl.SetParameters(id, sets); err != nil {
		http.Redirect(w, r, back+"?msg="+url.QueryEscape("入队失败："+err.Error())+"&err=1", http.StatusSeeOther)
		return
	}
	msg := fmt.Sprintf("已入队 %d 个 WAN 参数的修改（SetParameterValues）；任务会主动唤醒设备下发，结果在下面的任务列表里。", len(sets))
	http.Redirect(w, r, back+"?msg="+url.QueryEscape(msg), http.StatusSeeOther)
}
