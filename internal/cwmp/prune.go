package cwmp

import "strings"

// pruneMissingInstances 在枚举成功后，删掉「设备上已经不存在」的实例留下的残留参数。
//
// 为什么要它：设备会**整个删掉对象实例** —— 真机实测，V271-20 上关掉 MLO 后
// `LANDevice.1.WLANConfiguration.2/.3` 直接消失，枚举里只剩 1/5。而我们只做 upsert、
// 从不删除，于是面板会永远显示旧值：SSID 还叫 ASUS_..._MLO、开关还显示「开」。
//
// 三道保险，宁可少删：
//   - 枚举结果为空：设备可能不支持/超时，不动；
//   - 一个数字实例号都没解析出来：这个路径可能不是按实例组织的，不动；
//   - 数据模型根（Device. / InternetGatewayDevice.）：删错就是整库，不动。
func (s *Server) pruneMissingInstances(deviceID int64, path string, infos []ParamInfo) {
	if deviceID == 0 || strings.TrimSpace(path) == "" || len(infos) == 0 {
		return
	}
	if !strings.HasSuffix(path, ".") {
		path += "."
	}
	switch strings.ToLower(path) {
	case "internetgatewaydevice.", "device.":
		return
	}

	live := map[string]bool{}
	lowPrefix := strings.ToLower(path)
	for _, in := range infos {
		low := strings.ToLower(in.Name)
		if !strings.HasPrefix(low, lowPrefix) || len(in.Name) <= len(path) {
			continue
		}
		rest := in.Name[len(path):]
		if i := strings.IndexByte(rest, '.'); i > 0 && digitsOnly(rest[:i]) {
			live[rest[:i]] = true
		}
	}
	if len(live) > 0 {
		n, err := s.store.DeleteStaleInstances(deviceID, path, live)
		if err != nil {
			s.log.Warn("清理已消失的实例失败", "device_id", deviceID, "path", path, "err", err)
		} else if n > 0 {
			s.log.Info("设备上已不存在的实例，清掉残留参数",
				"device_id", deviceID, "path", path, "deleted", n, "live_instances", len(live))
		}
	}

	s.pruneNestedWlan(deviceID, infos)
}

// wlanInstanceOf 从参数名里解析出「最近的一棵 WLANConfiguration 子树」的前缀与实例号。
func wlanInstanceOf(name string) (prefix, inst string, ok bool) {
	const marker = ".wlanconfiguration."
	low := strings.ToLower(name)
	i := strings.LastIndex(low, marker)
	if i < 0 {
		return "", "", false
	}
	start := i + len(marker)
	if start >= len(name) {
		return "", "", false
	}
	rest := name[start:]
	j := strings.IndexByte(rest, '.')
	if j <= 0 || !digitsOnly(rest[:j]) {
		return "", "", false
	}
	return name[:start], rest[:j], true
}

// pruneNestedWlan 清理枚举结果里每棵 WLANConfiguration 子树的残留实例。
func (s *Server) pruneNestedWlan(deviceID int64, infos []ParamInfo) {
	live := map[string]map[string]bool{}
	spell := map[string]string{}
	for _, in := range infos {
		prefix, inst, ok := wlanInstanceOf(in.Name)
		if !ok {
			continue
		}
		key := strings.ToLower(prefix)
		if live[key] == nil {
			live[key] = map[string]bool{}
			spell[key] = prefix
		}
		live[key][inst] = true
	}
	for key, keep := range live {
		prefix := spell[key]
		n, err := s.store.DeleteStaleInstances(deviceID, prefix, keep)
		if err != nil {
			s.log.Warn("清理子机 WLAN 残留实例失败", "device_id", deviceID, "path", prefix, "err", err)
		} else if n > 0 {
			s.log.Info("子机 WLAN 实例已消失，清掉残留参数",
				"device_id", deviceID, "path", prefix, "deleted", n)
		}
	}
}

func digitsOnly(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
