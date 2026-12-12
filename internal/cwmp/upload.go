package cwmp

// 设备配置备份（TR-069 Upload）—— 借鉴 GenieACS / 固件工具链的「把设备配置
// 拉回 ACS」能力，用于换机迁移、故障留档、配置 diff。
//
// 与 Download 相反：Download 是设备**拉**文件，Upload 是设备**推**文件到我们
// 指定的 URL。FileType=3 Vendor Configuration File 时，华为/多数 ONT 会把自己
// 的配置库打包 POST 过来。
//
// 流程：
//   1. 面板点「备份配置」→ EnqueueConfigBackup
//   2. 下发 Upload{FileType=3, URL=http://acs/files/upload/<key>}
//   3. 设备 POST 文件 → 文件落 files-dir
//   4. 设备发 TransferComplete(CommandKey) 结案
//
// 边界：设备不支持 Upload 时会回 Fault，任务如实失败；配置包不进固件库 UI
// （类型是 config 备份，放在 backups/ 子目录，避免和可下发的固件混在一起）。

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/zy84338719/lightcat/internal/store"
)

// uploadPayload 是 Upload 任务载荷。
type uploadPayload struct {
	FileType   string `json:"file_type"` // TR-069 标准值
	URL        string `json:"url"`
	Username   string `json:"username"`
	Password   string `json:"password"`
	FileSize   int64  `json:"file_size"` // 0 = 设备自定
	CommandKey string `json:"command_key"`
	// SaveAs 是 ACS 侧落盘文件名前缀（备份用途）。
	SaveAs string `json:"save_as"`
}

// UploadBody 构造 Upload 请求（设备把文件 POST 到 URL）。
func UploadBody(commandKey, fileType, url, username, password string, fileSize int64) string {
	var b strings.Builder
	b.WriteString(`<cwmp:Upload>`)
	b.WriteString(`<CommandKey>` + esc(commandKey) + `</CommandKey>`)
	b.WriteString(`<FileType>` + esc(fileType) + `</FileType>`)
	b.WriteString(`<URL>` + esc(url) + `</URL>`)
	b.WriteString(`<Username>` + esc(username) + `</Username>`)
	b.WriteString(`<Password>` + esc(password) + `</Password>`)
	b.WriteString(`<FileSize>` + fmt.Sprint(fileSize) + `</FileSize>`)
	b.WriteString(`</cwmp:Upload>`)
	return b.String()
}

// EnqueueConfigBackup 入队一次「备份设备配置」。
//
// urlBase 是设备可达的 ACS 地址（与固件下发同一套 -acs-url）；
// filesDir 是文件库目录，备份落在 filesDir/backups/。
func (s *Server) EnqueueConfigBackup(deviceID int64, urlBase, filesDir string) (int64, error) {
	if open, err := s.store.FindOpenTask(deviceID, TaskUpload); err == nil && open != nil {
		return 0, fmt.Errorf("已有配置备份任务在执行（task %d）", open.ID)
	}
	if open, err := s.store.FindOpenTask(deviceID, TaskDownload); err == nil && open != nil {
		// 避免和固件下发抢 TransferComplete 语义
		_ = open
	}
	key := newRPCID()
	if urlBase == "" {
		return 0, fmt.Errorf("缺少设备可达的 ACS 地址（-acs-url）")
	}
	urlBase = strings.TrimRight(urlBase, "/")
	upURL := urlBase + "/files/upload/" + key

	payload, _ := json.Marshal(uploadPayload{
		FileType:   "3 Vendor Configuration File",
		URL:        upURL,
		CommandKey: key,
		SaveAs:     "config-" + time.Now().Format("20060102-150405"),
	})
	id, err := s.store.EnqueueTask(&store.Task{
		DeviceID:    deviceID,
		Kind:        TaskUpload,
		Payload:     string(payload),
		CommandKey:  key,
	})
	if err != nil {
		return 0, err
	}
	s.log.Info("入队配置备份", "device_id", deviceID, "task_id", id, "url", upURL)
	return id, nil
}

// FirmwareUploadHandler 接收设备 Upload 的配置/文件。
//
// 路由：POST /files/upload/{key}。key 是 CommandKey，用来关联回任务。
// 只在备份目录落盘，不做任何执行。
func FirmwareUploadHandler(st *store.Store, filesDir string, log interface {
	Info(msg string, args ...any)
	Warn(msg string, args ...any)
}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "405: only POST", http.StatusMethodNotAllowed)
			return
		}
		key := strings.TrimPrefix(r.URL.Path, "/files/upload/")
		key = strings.TrimSpace(key)
		if key == "" {
			http.Error(w, "missing key", http.StatusBadRequest)
			return
		}
		// 限长防滥用
		body, err := io.ReadAll(io.LimitReader(r.Body, 32<<20))
		if err != nil {
			http.Error(w, "read failed", http.StatusBadRequest)
			return
		}
		if len(body) == 0 {
			http.Error(w, "empty body", http.StatusBadRequest)
			return
		}
		backupDir := filepath.Join(filesDir, "backups")
		if err := os.MkdirAll(backupDir, 0o755); err != nil {
			http.Error(w, "mkdir failed", http.StatusInternalServerError)
			return
		}
		name := "config-" + time.Now().Format("20060102-150405") + "-" + key[:min(8, len(key))]
		// 设备可能带 filename
		if fn := r.Header.Get("X-Filename"); fn != "" {
			fn = filepath.Base(fn)
			if fn != "" && fn != "." && fn != "/" {
				name = fn
			}
		}
		// 扩展名：内容魔数判 zip / xml
		if len(body) >= 2 && body[0] == 'P' && body[1] == 'K' {
			name += ".zip"
		} else if strings.HasPrefix(strings.TrimSpace(string(body[:min(200, len(body))])), "<?xml") ||
			strings.HasPrefix(strings.TrimSpace(string(body[:min(200, len(body))])), "<DB") {
			name += ".xml"
		} else {
			name += ".bin"
		}
		dest := filepath.Join(backupDir, name)
		if err := os.WriteFile(dest, body, 0o600); err != nil {
			http.Error(w, "write failed", http.StatusInternalServerError)
			return
		}
		if st != nil {
			if t, err := st.FindTaskByCommandKey(key); err == nil && t != nil {
				_ = st.SetTaskResult(t.ID, "设备已推送配置 "+name+"（"+fmt.Sprint(len(body))+" bytes）")
			}
		}
		if log != nil {
			log.Info("收到设备配置备份", "key", key, "bytes", len(body), "file", dest)
		}
		w.WriteHeader(http.StatusOK)
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
