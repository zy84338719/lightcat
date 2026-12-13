package redial

// 一键升级（对齐 luci-app-modem-redial 的「检查更新 + 一键安装」）。
//
// LightCat 的产物是 GitHub Release 里的 `lightcat-<ver>-<os>-<arch>.tar.gz`
// （scripts/build-release.sh 打的），不是 IPK。流程与参考一致：
// 查最新 → 下载（带国内镜像候选）→ 校验 SHA256 → 备份旧二进制 → 换上 →
// 重启服务。起不来就回滚。

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// UpgradeRepo 是 LightCat 的 GitHub 仓库。
const UpgradeRepo = "zy84338719/lightcat"

// UpgradeStatus 是升级过程状态（面板轮询用）。
type UpgradeStatus struct {
	Stage   string `json:"stage"` // idle | check | download | install | done | error
	Message string `json:"message"`
	Success *bool  `json:"success,omitempty"`
	Error   string `json:"error,omitempty"`
	At      string `json:"at"`
}

// UpgradeOptions 控制一次升级。
type UpgradeOptions struct {
	// Tag 为空 = 升到最新 release。
	Tag string
	// BinPath 是当前二进制路径（默认 os.Executable()）。
	BinPath string
	// ServiceName 是要重启的 systemd 服务（空 = 不重启，只换文件）。
	ServiceName string
	// DryRun 只检查 / 只打印，不动文件。
	DryRun bool
	// Mirror 额外的下载镜像前缀（可空）。
	Mirrors []string
	// OnStatus 进度回调（可空）。
	OnStatus func(UpgradeStatus)
}

// CheckUpdate 查 GitHub 最新版。
func CheckUpdate(current string) (tag, url, note string, has bool, err error) {
	u := fmt.Sprintf("https://api.github.com/repos/%s/releases/latest", UpgradeRepo)
	client := &http.Client{Timeout: 10 * time.Second}
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return "", "", "", false, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "LightCat-Redial-Updater")
	resp, err := client.Do(req)
	if err != nil {
		return "", "", "", false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", "", "", false, fmt.Errorf("GitHub API HTTP %d", resp.StatusCode)
	}
	var body struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
		Body    string `json:"body"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return "", "", "", false, err
	}
	tag = strings.TrimPrefix(strings.TrimSpace(body.TagName), "v")
	has = versionLess(current, tag)
	return tag, body.HTMLURL, body.Body, has, nil
}

func versionLess(a, b string) bool {
	parse := func(s string) []int {
		s = strings.TrimPrefix(s, "v")
		parts := strings.FieldsFunc(s, func(r rune) bool { return r == '.' || r == '-' })
		out := make([]int, 0, 4)
		for _, p := range parts {
			n, err := atoi(p)
			if err != nil {
				break
			}
			out = append(out, n)
		}
		return out
	}
	av, bv := parse(a), parse(b)
	for i := 0; i < 4; i++ {
		x, y := 0, 0
		if i < len(av) {
			x = av[i]
		}
		if i < len(bv) {
			y = bv[i]
		}
		if x != y {
			return x < y
		}
	}
	return false
}

func atoi(s string) (int, error) {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("not a number")
		}
		n = n*10 + int(r-'0')
	}
	if s == "" {
		return 0, fmt.Errorf("empty")
	}
	return n, nil
}

// Upgrade 执行一次升级。
func Upgrade(current string, opt UpgradeOptions) error {
	report := func(st UpgradeStatus) {
		st.At = time.Now().Format(time.RFC3339)
		if opt.OnStatus != nil {
			opt.OnStatus(st)
		}
	}
	fail := func(msg string) error {
		ok := false
		report(UpgradeStatus{Stage: "error", Message: msg, Success: &ok, Error: msg})
		return fmt.Errorf("%s", msg)
	}

	// 1. 检查
	report(UpgradeStatus{Stage: "check", Message: "正在检查更新…"})
	tag := strings.TrimPrefix(opt.Tag, "v")
	if tag == "" {
		var has bool
		var err error
		tag, _, _, has, err = CheckUpdate(current)
		if err != nil {
			return fail("检查更新失败：" + err.Error())
		}
		if !has {
			ok := true
			report(UpgradeStatus{Stage: "done", Message: "当前已是最新版本 " + current, Success: &ok})
			return nil
		}
	}
	if tag == strings.TrimPrefix(current, "v") {
		ok := true
		report(UpgradeStatus{Stage: "done", Message: "当前已是最新版本 " + current, Success: &ok})
		return nil
	}

	// 2. 定位资产
	goos, goarch := runtime.GOOS, runtime.GOARCH
	asset := fmt.Sprintf("lightcat-%s-%s-%s.tar.gz", tag, goos, goarch)
	// 旧包名 acs-* 兜底
	assetAlt := fmt.Sprintf("acs-%s-%s-%s.tar.gz", tag, goos, goarch)
	base := fmt.Sprintf("https://github.com/%s/releases/download/v%s/", UpgradeRepo, tag)
	downloadURL := base + asset
	checksumURL := base + "SHA256SUMS"

	if opt.DryRun {
		ok := true
		report(UpgradeStatus{Stage: "done", Message: "预演：将下载 " + asset, Success: &ok})
		return nil
	}

	// 3. 下载（镜像候选 + 直连）
	report(UpgradeStatus{Stage: "download", Message: "正在下载 " + asset + "…"})
	tmpDir, err := os.MkdirTemp("", "lightcat-upg-")
	if err != nil {
		return fail("创建临时目录失败：" + err.Error())
	}
	defer os.RemoveAll(tmpDir)

	var urls []string
	for _, m := range opt.Mirrors {
		m = strings.TrimRight(m, "/")
		if m != "" {
			urls = append(urls, m+"/"+downloadURL)
		}
	}
	urls = append(urls,
		"https://ghfast.top/"+downloadURL,
		"https://mirror.ghproxy.com/"+downloadURL,
		downloadURL,
	)
	tarPath := filepath.Join(tmpDir, "pkg.tar.gz")
	if err := downloadAny(urls, tarPath); err != nil {
		// 资产名可能是旧 acs-*
		urls2 := []string{base + assetAlt, "https://ghfast.top/" + base + assetAlt}
		if err2 := downloadAny(urls2, tarPath); err2 != nil {
			return fail("下载失败：" + err.Error())
		}
	}

	// 4. SHA256（拿得到就**必须**校验通过；SUMS 拿不到才跳过并留痕）
	if sums, err := downloadString([]string{checksumURL, "https://ghfast.top/" + checksumURL}); err == nil {
		vErr := verifySHA256(tarPath, sums, filepath.Base(tarPath))
		if vErr != nil {
			// 资产可能是旧包名
			vErr = verifySHA256(tarPath, sums, assetAlt)
		}
		if vErr != nil {
			return fail("SHA256 校验失败（下载内容可能被篡改）：" + vErr.Error())
		}
		report(UpgradeStatus{Stage: "download", Message: "SHA256 校验通过"})
	} else {
		report(UpgradeStatus{Stage: "download", Message: "SHA256SUMS 不可得，跳过校验（建议手动核对）"})
	}

	// 5. 解出二进制
	binName := "lightcat"
	if goos == "windows" {
		binName += ".exe"
	}
	newBin := filepath.Join(tmpDir, binName)
	if err := extractBinary(tarPath, binName, newBin); err != nil {
		return fail("解包失败：" + err.Error())
	}

	// 6. 备份并替换
	self := opt.BinPath
	if self == "" {
		self, err = os.Executable()
		if err != nil {
			return fail("找不到当前二进制路径：" + err.Error())
		}
		if resolved, err := filepath.EvalSymlinks(self); err == nil {
			self = resolved
		}
	}
	backup := self + ".bak"
	report(UpgradeStatus{Stage: "install", Message: "正在备份旧版本…"})
	if err := copyFile(self, backup, 0o755); err != nil {
		return fail("备份失败：" + err.Error())
	}
	report(UpgradeStatus{Stage: "install", Message: "正在安装新版本…"})
	if err := copyFile(newBin, self, 0o755); err != nil {
		_ = copyFile(backup, self, 0o755) // 回滚
		return fail("安装失败（已回滚）：" + err.Error())
	}

	// 7. 重启服务（可选）
	if opt.ServiceName != "" {
		report(UpgradeStatus{Stage: "install", Message: "正在重启服务 " + opt.ServiceName + "…"})
		if out, err := restartService(opt.ServiceName); err != nil {
			// 重启失败 → 回滚
			_ = copyFile(backup, self, 0o755)
			_, _ = restartService(opt.ServiceName)
			return fail(fmt.Sprintf("重启服务失败（已回滚）：%v %s", err, out))
		}
	}

	ok := true
	report(UpgradeStatus{Stage: "done", Message: "升级完成 → v" + tag + "（备份：" + backup + "）", Success: &ok})
	return nil
}

// restartService 重启服务：systemd 环境用 systemctl，OpenWrt 用 /etc/init.d/ 同名脚本。
// 升级的是路由器上的 lightcat-redial 时（无 systemd），后者是唯一路径。
func restartService(name string) ([]byte, error) {
	if _, err := exec.LookPath("systemctl"); err == nil {
		if out, err := exec.Command("systemctl", "restart", name).CombinedOutput(); err == nil {
			return out, nil
		}
		// systemctl 在但服务不存在（OpenWrt 上会是这种情况）→ 继续试 init.d
	}
	initd := "/etc/init.d/" + name
	if _, err := os.Stat(initd); err == nil {
		return exec.Command(initd, "restart").CombinedOutput()
	}
	return nil, fmt.Errorf("找不到服务管理器（systemctl 或 %s）", initd)
}

func downloadAny(urls []string, dest string) error {
	var last error
	client := &http.Client{Timeout: 120 * time.Second}
	for _, u := range urls {
		req, err := http.NewRequest(http.MethodGet, u, nil)
		if err != nil {
			last = err
			continue
		}
		req.Header.Set("User-Agent", "LightCat-Redial-Updater")
		resp, err := client.Do(req)
		if err != nil {
			last = err
			continue
		}
		if resp.StatusCode != 200 {
			resp.Body.Close()
			last = fmt.Errorf("HTTP %d for %s", resp.StatusCode, u)
			continue
		}
		f, err := os.Create(dest)
		if err != nil {
			resp.Body.Close()
			return err
		}
		n, err := io.Copy(f, resp.Body)
		resp.Body.Close()
		f.Close()
		if err != nil {
			last = err
			continue
		}
		if n < 1024 {
			last = fmt.Errorf("下载内容过短 (%d bytes)", n)
			continue
		}
		return nil
	}
	if last == nil {
		last = fmt.Errorf("没有可用下载源")
	}
	return last
}

func downloadString(urls []string) (string, error) {
	client := &http.Client{Timeout: 15 * time.Second}
	for _, u := range urls {
		resp, err := client.Get(u)
		if err != nil {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		if err == nil && resp.StatusCode == 200 {
			return string(b), nil
		}
	}
	return "", fmt.Errorf("下载失败")
}

func verifySHA256(file, sums, name string) error {
	want := ""
	for _, line := range strings.Split(sums, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && strings.Contains(fields[1], name) {
			want = fields[0]
			break
		}
	}
	if want == "" {
		return fmt.Errorf("SHA256SUMS 里没有 %s", name)
	}
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	got := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(got, want) {
		return fmt.Errorf("SHA256 不匹配：want %s got %s", want, got)
	}
	return nil
}

func extractBinary(tarGz, binName, dest string) error {
	f, err := os.Open(tarGz)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		base := filepath.Base(hdr.Name)
		if base != binName && base != "acs" && base != "acs.exe" {
			continue
		}
		out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, tr); err != nil {
			out.Close()
			return err
		}
		out.Close()
		return nil
	}
	return fmt.Errorf("安装包里没有 %s", binName)
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	cerr := out.Close()
	if err != nil {
		return err
	}
	return cerr
}
