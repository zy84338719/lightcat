// 设备固件包识别与指纹探测（借鉴 HWFW / ung220z-tool 的「先看清这是什么」能力，
// 只做识别与元数据，不做固件改包、不做凭据提取）。
//
// 用途：
//   - 面板上传固件时自动填型号 / 版本，少手输、少选错；
//   - ontweb 接入前判断固件家族，配方选错时错误信息更准。

package ontweb

import (
	"bytes"
	"encoding/binary"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// FirmwareInfo 是从升级包里读出的元数据。
type FirmwareInfo struct {
	// Model / Version 是能识别出来的就填，识别不出留空（宁缺毋编）。
	Model   string
	Version string
	// Family：huawei / unknown
	Family string
	// Raw 是识别到的原始串（诊断用）。
	Raw string
}

var (
	// 华为升级包里常见的版本串：V5R023C10S326 之类
	fwVerRe = regexp.MustCompile(`V\dR\d{3}[A-Z]?\d*[A-Z]?\d*`)
	// 型号：V271-20 / HN8145X6 / EG8145… / HS8xxx（词尾可能是 _ 或 .，不能用 \b）
	fwModelRe = regexp.MustCompile(`(?i)(^|[^A-Za-z0-9])(V\d{3}-\d{2}|HN\d{4}[A-Z0-9-]*|EG\d{4}[A-Z0-9-]*|HS\d{4}[A-Z0-9-]*)`)
)

// SniffFirmware 从升级包字节里猜型号 / 版本。
//
// 不解析完整华为容器格式（那是 HWFW 的活）：只在文件头 4KB 里找可打印串。
// 真机固件里版本串通常就在头部，够面板自动填了。
func SniffFirmware(data []byte, filename string) FirmwareInfo {
	info := FirmwareInfo{Family: "unknown"}
	head := data
	if len(head) > 4096 {
		head = head[:4096]
	}
	// 也看文件名（很多下载包名里就带版本）
	if v := fwVerRe.FindString(filename); v != "" {
		info.Version = v
	}
	if ms := fwModelRe.FindStringSubmatch(filename); len(ms) > 2 {
		info.Model = strings.ToUpper(strings.TrimSpace(ms[2]))
	}
	// 头部可打印串
	text := printableASCII(head, 8)
	if v := fwVerRe.FindString(text); v != "" && info.Version == "" {
		info.Version = v
		info.Raw = v
	}
	if ms := fwModelRe.FindStringSubmatch(text); len(ms) > 2 && info.Model == "" {
		info.Model = strings.ToUpper(strings.TrimSpace(ms[2]))
		if info.Raw == "" {
			info.Raw = ms[2]
		}
	}
	// 华为升级包魔数启发：头里有 HUAWEI / ECHO / ONT 字样
	upper := strings.ToUpper(text)
	if strings.Contains(upper, "HUAWEI") || strings.Contains(upper, "ECHO") ||
		strings.Contains(upper, "OPTIX") || bytes.Contains(head, []byte{0x48, 0x57}) {
		info.Family = "huawei"
	}
	// 裸 ELF / squashfs 多半是通用固件，不是华为 ONT 升级包
	if len(data) >= 4 && data[0] == 0x7f && data[1] == 'E' {
		info.Family = "linux-image"
	}
	if len(data) >= 4 && binary.BigEndian.Uint32(data[:4]) == 0x73717368 {
		info.Family = "squashfs"
	}
	return info
}

func printableASCII(b []byte, minRun int) string {
	var sb strings.Builder
	run := 0
	for _, c := range b {
		if c >= 0x20 && c < 0x7f {
			sb.WriteByte(c)
			run++
			continue
		}
		if run >= minRun {
			sb.WriteByte('\n')
		}
		run = 0
	}
	return sb.String()
}

// FamilyInfo 是 Web 指纹探测结果（借鉴 ontkit probe 的「先识别家族」思路）。
type FamilyInfo struct {
	Family   string // huawei-ssmp / zte-gch / fiberhome / unknown
	Server   string
	Title    string
	HasCU    bool // 有没有 /cu.html（联通定制管理员入口）
	Hint     string
}

// ProbeFamily 探测 Web 管理页固件家族（只读首页 / Server 头，不开任何后门）。
//
// 华为 V271-20 / 联通定制：`/` 是普通用户，`/cu.html` 是管理员入口
// （ung220z-tool 对联通 WO-27s 的实测结论，同一套华为 ssmp 握手）。
func ProbeFamily(base string) FamilyInfo {
	if !strings.Contains(base, "://") {
		base = "http://" + base
	}
	base = strings.TrimRight(base, "/")
	client := &http.Client{Timeout: 8 * time.Second}
	out := FamilyInfo{Family: "unknown"}

	if resp, err := client.Get(base + "/cu.html"); err == nil {
		defer resp.Body.Close()
		buf := make([]byte, 2048)
		n, _ := resp.Body.Read(buf)
		page := string(buf[:n])
		if resp.StatusCode == 200 && (strings.Contains(page, "login.cgi") ||
			strings.Contains(page, "GetRandCount") || strings.Contains(page, "X_HW_Token")) {
			out.HasCU = true
			out.Family = "huawei-ssmp"
			out.Hint = "检测到 /cu.html 管理员入口（联通定制常见）；可用 CUAdmin 尝试登录"
		}
	}
	if resp, err := client.Get(base + "/"); err == nil {
		defer resp.Body.Close()
		out.Server = resp.Header.Get("Server")
		buf := make([]byte, 2048)
		n, _ := resp.Body.Read(buf)
		page := string(buf[:n])
		if m := regexp.MustCompile(`(?i)<title>([^<]+)</title>`).FindStringSubmatch(page); m != nil {
			out.Title = strings.TrimSpace(m[1])
		}
		switch {
		case strings.Contains(page, "GetRandCount") || strings.Contains(page, "X_HW_Token") ||
			strings.Contains(page, "asp/GetRand"):
			if out.Family == "unknown" {
				out.Family = "huawei-ssmp"
				out.Hint = "华为 ssmp 握手（GetRandCount + login.cgi）"
			}
		case strings.Contains(page, "telnet.gch") || strings.Contains(out.Server, "mini_httpd"):
			out.Family = "zte-gch"
			out.Hint = "疑似中兴 / 九联 .gch 框架（本项目不支持该家族的写通道）"
		case strings.Contains(strings.ToLower(out.Server), "fiberhome"):
			out.Family = "fiberhome"
			out.Hint = "烽火设备（本项目暂不支持）"
		}
	}
	return out
}
