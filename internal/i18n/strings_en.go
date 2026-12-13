package i18n

// 英文译文。key 就是中文原文（见 i18n.go 的说明）。
//
// 这条防线保证不漏翻：TestEveryUsedKeyTranslated 会把模板与 app.js 里用到的
// 每个 key 都核对一遍，少一条就报出来。
func init() {
	Register(map[string]string{
		// ---- 整句带参数的计数（这样英文语序才对）----
		"共 %d 台":             "%d devices",
		"匹配 %d / %d 台":       "Matched %d / %d devices",
		"共 %d 条连接，已连接 %d 条。": "%d connections, %d online.",
		"共 %d 台子设备，在线 %d 台。": "%d sub-devices, %d online.",
		"共 %d 台终端":           "%d clients in total",
		"%d 台":               "%d clients",
		"主机 %s 台 · 子设备 %s 台": "%s host clients · %s sub-device clients",
		"主机 %d 台 · 子设备 %d 台": "%d host clients · %d sub-device clients",
		"参数（%d）":             "Parameters (%d)",
		"最近 %d 条":            "last %d",
		"采集 %s":              "collected %s",
		"已入队 %d 个参数的修改（SetParameterValues）。": "Queued %d parameter change(s) (SetParameterValues).",

		// ---- 后端拼出来的文案：提示语 / 动作结果 ----
		"未接入控制接口":             "Control interface not available",
		"表单解析失败":              "Could not parse the form",
		"设备不存在，可能已经被删了":       "Device not found (it may have been deleted)",
		"设备不存在":               "Device not found",
		"设备 ID 非法":            "Invalid device ID",
		"诊断已入队，会在设备下次上报时下发":   "Diagnostics queued; it is sent on the device's next report",
		"诊断已入队。":              "Diagnostics queued. ",
		"重启指令已入队，会在设备下次上报时下发": "Reboot queued; it is sent on the device's next report",
		"重启指令已入队。":            "Reboot queued. ",
		"；设备会断开重连，几分钟后回来":     "; the device reconnects in a few minutes",
		"（主动唤醒没成功：%s）":        " (wake-up failed: %s)",
		"已删除「%s」（只删本地记录：参数 / 任务 / 上报历史）。设备若还配着本 ACS 地址，下次上报会重新纳管。": "Deleted “%s” (local records only: parameters / tasks / inform history). If it still points at this ACS it is onboarded again on the next report.",
		"保存备注失败: %s":                     "Saving the note failed: %s",
		"已保存。":                           "Saved.",
		"监听地址重启服务后生效":                    "Listen addresses take effect after a restart",
		"账号密码已生效":                        "Credentials are now in effect",
		"已关闭账号密码保护":                      "Login protection disabled",
		"账号密码保护保持关闭":                     "Login protection stays disabled",
		"两次输入的密码不一样":                     "The two passwords do not match",
		"启用了账号密码保护，就得设一个密码":              "Set a password when enabling login protection",
		"密码至少 6 位":                       "Password must be at least 6 characters",
		"面板账号要 2–32 位，只能用字母、数字与 . _ - @": "Username must be 2–32 chars: letters, digits and . _ - @",
		"端口要在 1–65535 之间":                "Port must be between 1 and 65535",
		"要写成 [主机]:端口，例如 :9090（%v）":       "Use [host]:port, e.g. :9090 (%v)",
		"ACS 监听地址不能为空":                   "CWMP listen address cannot be empty",
		"面板监听地址不对：%s":                    "Invalid panel listen address: %s",
		"ACS 监听地址不对：%s":                  "Invalid CWMP listen address: %s",
		"path 不能为空":                      "path cannot be empty",
		"主机部分要写 IP（或留空表示所有网卡）":           "The host part must be an IP (empty = all interfaces)",
		"密码散列失败：%s":                      "Password hashing failed: %s",
		"保存失败：%s":                        "Save failed: %s",
		"入队失败: %s":                       "Queueing failed: %s",
		"删除失败：%s":                        "Delete failed: %s",
		"唤醒失败：%s":                        "Wake-up failed: %s",
		"读取参数失败: %s":                     "Reading parameters failed: %s",
		"读取任务失败: %s":                     "Reading tasks failed: %s",
		"读取上报记录失败: %s":                   "Reading inform history failed: %s",
		"任务会在设备下次 Inform 时下发；只采集 SSID/开关/信道/标准/加密/终端数等摘要字段": "Delivered on the device's next Inform. Collects a summary only (SSIDs, on/off, channel, standard, security, client counts).",
		"任务会在设备下次 Inform 时下发；枚举和取值在同一个会话里连着做":               "Delivered on the device's next Inform. Enumeration and value reads happen in the same session.",
		"只枚举名字不取值；任务会在设备下次 Inform 时下发":                      "Names only (no values); delivered on the device's next Inform.",

		// ---- 无线字段与选项（wifi.go）----
		"启用无线 SSID":        "Wi-Fi SSID enabled",
		"射频开关":             "Radio enabled",
		"开启自动信道":           "Auto channel",
		"无线信道":             "Channel",
		"信道带宽":             "Channel bandwidth",
		"加密方式":             "Security mode",
		"加密算法":             "Cipher",
		"无线标准":             "Wi-Fi standard",
		"发射功率":             "Transmit power",
		"无线密码":             "Wi-Fi password",
		"不加密":              "Open (no security)",
		"WPA/WPA2-PSK（混合）": "WPA/WPA2-PSK (mixed)",
		"为空表示不修改。设备一般不返回明文密码，这里为空是正常的。": "Empty means unchanged. Devices normally do not return the plaintext password, so an empty value is expected.",
		"实例 %s": "Instance %s",
		"（当前）":  " (current)",

		// ---- 终端与 FTTR（clients.go / fttr.go）----
		"主机":              "Host",
		"子机 %s":           "Sub-device %s",
		"子机 %s（%s）":       "Sub-device %s (%s)",
		"无线组网（信号 %s）":     "Wi-Fi backhaul (signal %s)",
		"无线组网":            "Wi-Fi backhaul",
		"光纤组网":            "Optical backhaul",
		"有线组网":            "Wired backhaul",
		"设备上报：%s":         "Device reports: %s",
		"支持 %s":           "supports %s",
		"上行 %s":           "uplink %s",
		"信号 %d%%（%d/4 格）": "signal %d%% (%d/4 bars)",
		"设备没有上报信号":        "Signal not reported",
		"设备自报质量 %s":       "reported quality %s",
		"在线 %s":           "online %s",

		// ---- 任务结果（cwmp，显示时按这条表翻译）----
		"设置参数成功": "Parameters set",
		"设置成功":   "Set successfully",
		"设置成功；%d 个参数设备未回读，无法核对：%s": "Set successfully; %d parameter(s) were not read back: %s",
		"已采集 %d 个参数":        "Collected %d parameter(s)",
		"已枚举 %d 个参数":        "Enumerated %d parameter(s)",
		"已收到响应":             "Response received",
		"设备已接受重启指令，正在重启…":   "Device accepted the reboot and is restarting…",
		"设备接受了写入，但读回未生效：%s": "Device accepted the write but the read-back did not match: %s",
		"设备拒绝写入（错误码 %s）":    "Device rejected the write (code %s)",
		"设备未在 5 分钟内回报诊断结果（可能不支持 ping 诊断）": "The device did not report diagnostics within 5 minutes (ping diagnostics may be unsupported)",
		"设备这次会话没有应答，已退回待办重发":              "No answer in this session; the task was queued again",
		"诊断已下发，等设备回报结果…":                  "Diagnostics sent, waiting for the device…",
		"诊断进行中…":        "Diagnostics in progress…",
		"诊断失败（设备状态 %s）": "Diagnostics failed (device state %s)",
		"PING 目标 %s：发送包 %d，成功 %d，失败 %d；最小/平均/最大延时 = %s/%s/%s ms": "Ping %s: sent %d, ok %d, failed %d; min/avg/max = %s/%s/%s ms",
		"（全部失败且延时为 0：设备可能根本没有可用的出网路径，可试试指定承载接口）":                 "(all failed with zero latency: the device may have no usable WAN path; try specifying the interface)",
		"；承载接口 %s":       "; interface %s",
		"%s：期望 %q，读回 %q": "%s: expected %q, got %q",
		"%s：读回里没有这个参数":   "%s: not present in the read-back",
		"构造报文失败: %s":     "Building the request failed: %s",
		"外网 IP":          "External IP",
		"最后启动":           "Last boot",
		"最近事件":           "Last events",
		"上报周期":           "Periodic interval",
		"Spec 版本":        "Spec version",
		"硬件版本":           "Hardware version",
		"厂商":             "Manufacturer",
		"运行时长":           "Uptime",

		// 时长/间隔这类由 Go 拼出来的值
		"%d 分 %d 秒":       "%dm %ds",
		"%d 小时 %d 分":      "%dh %dm",
		"%d 天 %d 小时 %d 分": "%dd %dh %dm",
		"%d 秒":            "%ds",
		"%d 分钟":           "%d min",
		// ping 结果：设备可能只报一部分参数，句尾还会拼上承载接口与「全部失败」的提示
		"PING 目标 %s：发送包 %d，成功 %d，失败 %d；最小/平均/最大延时 = %s/%s/%s ms；承载接口 %s":                                       "Ping %s: sent %d, ok %d, failed %d; min/avg/max = %s/%s/%s ms; interface %s",
		"PING 目标 %s：发送包 %d，成功 %d，失败 %d；最小/平均/最大延时 = %s/%s/%s ms（全部失败且延时为 0：设备可能根本没有可用的出网路径，可试试指定承载接口）":         "Ping %s: sent %d, ok %d, failed %d; min/avg/max = %s/%s/%s ms (all failed with zero latency: the device may have no usable WAN path; try specifying the interface)",
		"PING 目标 %s：发送包 %d，成功 %d，失败 %d；最小/平均/最大延时 = %s/%s/%s ms；承载接口 %s（全部失败且延时为 0：设备可能根本没有可用的出网路径，可试试指定承载接口）": "Ping %s: sent %d, ok %d, failed %d; min/avg/max = %s/%s/%s ms; interface %s (all failed with zero latency: the device may have no usable WAN path; try specifying the interface)",
		"；承载接口 %s（全部失败且延时为 0：设备可能根本没有可用的出网路径，可试试指定承载接口）":                                                       "; interface %s (all failed with zero latency: the device may have no usable WAN path; try specifying the interface)",

		// ---- 通用 / 顶栏 ----
		"LightCat 光猫管家": "LightCat ONT Manager",
		"设置":            "Settings",
		"主题":            "Theme",
		"切换日间 / 夜间模式":   "Toggle light / dark mode",
		"切换界面语言":        "Switch language",
		"退出登录":          "Sign out",
		"退出":            "Sign out",
		// 样式化 404 与动作反馈（面板一致性：不再吐裸文本）
		"页面不存在 · LightCat 光猫管家":     "Not found · LightCat ONT Manager",
		"没有找到这个页面——链接可能过期了，或页面已挪走。": "This page doesn't exist — the link may be stale, or the page has moved.",
		"备注已保存":  "Note saved",
		"保存备注失败": "Failed to save the note",
		"已更新标签":  "Tags updated",
		"保存标签失败": "Failed to save tags",
		"每 5 秒自动刷新本页（在线状态、任务进度会自己变）": "Auto-refresh this page every 5s (online state and tasks change by themselves)",
		"自动刷新 5s：关":  "Auto-refresh 5s: off",
		"自动刷新 %ds：关": "Auto-refresh %ds: off",
		"自动刷新 %ds：开": "Auto-refresh %ds: on",
		"🌙 切换到夜间":    "🌙 Night mode",
		"☀ 切换到日间":    "☀ Day mode",

		// ---- 概览 ----
		"设备列表 · LightCat 光猫管家": "Devices · LightCat ONT Manager",
		"设备列表":                 "Devices",
		"概览":                   "Overview",
		"已纳管设备":                "Managed devices",
		"在线":                   "Online",
		"离线":                   "Offline",
		"探测中":                  "Probing",
		"未知":                   "Unknown",
		"台正在探测":                "%d probing",
		"筛选":                   "Filter",
		"全部":                   "All",
		"搜索：序列号 / 备注 / 名称 / 产品类 / OUI / SSID": "Search: serial / note / name / product class / OUI / SSID",
		"搜索":   "Search",
		"清除":   "Clear",
		"匹配":   "Matched",
		"名称":   "Name",
		"状态":   "Status",
		"备注":   "Note",
		"序列号":  "Serial number",
		"软件版本": "Software version",
		"数据模型": "Data model",
		"最后上报": "Last inform",
		"参数":   "Parameters",
		"无线终端": "Wi-Fi clients",
		"超过 %d 秒周期的 2 倍没上报，已主动探测 %d 次": "No inform for 2× the %ds period; probed %d time(s)",
		"设备离线，等它恢复上报后再说":               "Device offline — wait until it reports again",
		"重新采集":      "Re-collect",
		"采集 WiFi":   "Collect WiFi",
		"没有匹配「":     "No devices matching “",
		"的设备。":      "”.",
		"清除搜索":      "Clear search",
		"当前没有在线的设备": "No devices are online",
		"当前没有离线的设备": "No devices are offline",
		"没有正在探测的设备": "No devices are being probed",
		"看全部":       "Show all",
		"看全部设备":     "Show all devices",
		"标签":        "Tags",
		"按标签筛选":     "Filter by this tag",
		"当前标签下没有设备": "No devices carry this tag",
		"该标签下没有设备":  "No devices carry this tag",
		"收光最弱":      "Weakest RX power",
		"按每台设备最近一次收光读数，从低到高（没有收光数据的不参与）。": "By each device's latest RX reading, lowest first (devices without RX data are excluded).",
		"导出 CSV": "Export CSV",
		"导出当前筛选结果为 CSV（UTF-8 带 BOM，Excel 直接打开）": "Export the current selection as CSV (UTF-8 with BOM; opens cleanly in Excel)",
		"还没有设备接入。":                "No devices yet. ",
		"还没有设备接入":                 "No devices have joined yet",
		"去设置":                     "Open settings",
		"把 CPE 的 ACS URL 指到本服务的":  "Point the CPE's ACS URL to ",
		"或根路径":                    " (or just the root path)",
		"设备下次 Inform 就会出现在这里。":    " and it will show up here on its next Inform.",
		"点 SSID 或频段可以修改该频段的无线设置。": "Click an SSID or band to edit that radio's Wi-Fi settings.",
		"当前只显示匹配「":                "Showing only devices matching “",
		"的设备）":                    "”",
		"当前只显示筛选出来的设备）":           "Showing only the filtered devices",
		"设备":              "Devices",
		"还没有采集到 WiFi 信息。": "Wi-Fi data has not been collected yet.",
		"设备首次纳管或上报":       "It is collected automatically when a device is first onboarded",
		"时会自动采集；":         " or reports in;",
		"也可以点上面列表里的「采集 WiFi」，或在设备详情页点「重新采集无线概况」。": " or click “Collect WiFi” above, or “Re-collect Wi-Fi overview” on the device page.",

		// ---- 设备详情：操作 ----
		"操作":    "Actions",
		"已采集参数": "Parameters collected",
		"待办任务":  "Pending tasks",
		"任务在设备下次上报时下发（离线时会排队等待）。":                             "Tasks are delivered on the device's next report (they queue while it is offline).",
		"设备当前离线，需要它配合的操作都不可用；它恢复上报后按钮会自动恢复。删除设备只是删本地记录，随时可用。": "The device is offline, so actions that need it are disabled until it reports again. Deleting only removes the local record and is always available.",
		"重新获取设备信息": "Refresh device info",
		"设备离线：它下次上报时才会收到指令，等它回来再点": "Device offline: it would only get the command on its next report",
		"立即唤醒设备": "Wake device now",
		"让设备立刻回连一次，不用等下次上报":           "Make the device connect back now instead of waiting for the next period",
		"设备离线：唤醒命令发不出去（离线判定本来就会自动探测）": "Device offline: the wake-up cannot be sent (offline detection probes it anyway)",
		"重启设备": "Reboot device",
		"设备离线：重启命令发不出去": "Device offline: the reboot command cannot be sent",
		"确定要重启「%s」吗？设备会立刻断开重启，重启期间无法上网（通常几分钟），重连后 TR-069 会自动接回来。": "Reboot “%s”? It will disconnect immediately and be offline for a few minutes; it reconnects to TR-069 automatically.",
		"删除设备": "Delete device",
		"确定要从本 ACS 删除「%s」吗？只会删掉这里的记录（参数、任务、上报历史），不会动设备本身；如果设备还配着本 ACS 地址，下次上报会重新纳管。": "Delete “%s” from this ACS? Only the local records (parameters, tasks, inform history) are removed; the device itself is untouched and will be onboarded again if it still points here.",
		"例如：3 楼会议室 / 张工负责 / 测试机": "e.g. 3F meeting room / owned by Zhang / test unit",
		"保存备注": "Save note",
		"备注保存在本系统内，不会下发到设备；概览页会显示并参与搜索。": "Notes stay in this system, are never sent to the device, and show up (and are searchable) on the overview page.",
		"例如：机房A, 批次2, GPON": "e.g. Room-A, Batch-2, GPON",
		"保存标签":              "Save tags",
		"逗号分隔，最多 16 个；用于概览页分组筛选。标签只存本系统，不会下发到设备。": "Comma-separated, up to 16; used for group filtering on the overview page. Tags stay in this system and are never sent to the device.",
		"导出历史 CSV": "Export history CSV",
		"导出光功率历史为 CSV（UTF-8 带 BOM，Excel 直接打开）": "Export the optical history as CSV (UTF-8 with BOM; opens cleanly in Excel)",

		// ---- 设备详情：WAN ----
		"连接":       "Connection",
		"共":        "Total ",
		"条连接，已连接":  " connections, ",
		"条。":       " up.",
		"掩码":       "Mask",
		"网关":       "Gateway",
		"寻址 / NAT": "Addressing / NAT",
		"业务":       "Service",
		"时长":       "Uptime",
		"采集":       "Collected",

		// ---- 设备详情：基本信息 / FTTR ----
		"基本信息":        "Basic info",
		"子设备":         "Sub-devices",
		"台子设备，在线":     " sub-devices, ",
		"台。":          " online.",
		"实例":          "Instance",
		"型号":          "Model",
		"终端":          "Clients",
		"信道":          "Channel",
		"组网":          "Backhaul",
		"信号":          "Signal",
		"光功率":         "Optical power",
		"查看这台子设备上的终端": "Show clients on this sub-device",
		"设备未上报光功率":    "Optical power not reported",
		"已探测到设备有子设备对象，但还没采集到内容 —— 等设备下次上报。": "Sub-device objects were detected but not collected yet — waiting for the next report.",

		// ---- 设备详情：诊断 ----
		"网络诊断（Ping）":           "Network diagnostics (ping)",
		"或域名，例如 www.baidu.com": " or a domain, e.g. www.baidu.com",
		"个包":                   " packets",
		"承载接口（留空":              "Interface (empty",
		"设备自选）":                " = device picks)",
		"诊断":                   "Run diagnostics",
		"设备离线：诊断要设备自己发包，等它回来再点": "Device offline: diagnostics are sent by the device itself",
		"设备离线，等它恢复上报后再诊断":       "Device offline — run diagnostics after it reports again",
		"任务":           "Task",
		"于":            " started ",
		"发起":           "",
		"承载接口":         "interface ",
		"诊断进行中，等设备回报…": "Diagnostics running, waiting for the device…",
		"还没有结果）":       "no result yet)",
		"还没跑过诊断。填个 IP 或域名，点「诊断」就行。": "No diagnostics yet. Enter an IP or domain and click “Run diagnostics”.",

		// ---- 设备详情：无线 ----
		"无线（WiFi）": "Wi-Fi",
		"重新采集无线概况": "Re-collect Wi-Fi overview",
		"频段":       "Band",
		"射频":       "Radio",
		"标准":       "Standard",
		"加密":       "Security",
		"开":        "on",
		"关":        "off",
		"超期未上报，已主动探测 %d 次；最近一次 %s": "No report for 2× its period; probed %d time(s), last at %s",
		"主机 %s 台":  "%s host clients",
		"主机 0 台":   "0 host clients",
		"子设备 %d 台": "%d sub-device clients",
		"修改":       "Edit",
		"设备一般不返回明文无线密码，该字段为空属正常。点「终端」数字可以看到已连终端。":     "Devices normally do not return the plaintext Wi-Fi password, so an empty field is expected. Click the client count to see connected clients.",
		"还没采集到 WiFi 信息。点上面的按钮入队一次采集，设备下次 Inform 时下发。": "Wi-Fi data has not been collected yet. Click the button above to queue a collection; it is delivered on the next Inform.",

		// ---- 设备详情：参数 ----
		"高级：读取参数子树":                                              "Advanced: read a parameter subtree",
		"如 InternetGatewayDevice.LANDevice.1.WLANConfiguration.": "e.g. InternetGatewayDevice.LANDevice.1.WLANConfiguration.",
		"排除（逗号分隔，可留空）":                                           "Exclude (comma separated, may be empty)",
		"上限":                                                     "Limit",
		"入队读取":                                                   "Queue read",
		"参数（":                                                    "Parameters (",
		"按参数名过滤，如 DeviceInfo 或 SSID":                             "Filter by parameter name, e.g. DeviceInfo or SSID",
		"参数名":                                                    "Name",
		"值":                                                      "Value",
		"类型":                                                     "Type",
		"可写":                                                     "Writable",
		"更新":                                                     "Updated",
		"是":                                                      "yes",
		"否":                                                      "no",
		"还没有采集到参数。等设备下次上报或点上面的「重新获取设备信息」。": "No parameters collected yet. Wait for the next report or click “Refresh device info” above.",

		// ---- 设备详情：任务 / 上报记录 ----
		"任务历史":  "Task history",
		"最近":    "Last ",
		"条":     " rows",
		"结果":    "Result",
		"创建":    "Created",
		"完成":    "Finished",
		"暂无任务":  "No tasks yet",
		"上报记录":  "Inform history",
		"时间":    "Time",
		"事件":    "Event",
		"参数条数":  "Parameters",
		"重试":    "Retries",
		"来源 IP": "Source IP",
		"已恢复":   "Recovered",
		// 收光读不到时区分「设备/通道不支持」与「这一轮没采到」——
		// 混成一个 "-" 会被读成「收光正常」，而收光过低告警其实永远不触发。
		"不支持": "n/a",
		"本采集通道不提供收光功率读数": "This collection channel provides no RX power reading",
		"本采集通道不提供收光功率读数（非采样失败）：收光过低告警在这台设备上不会触发":                           "This channel provides no RX power reading (not a sampling failure): the low-RX alert can never fire for this device",
		"这不是采样失败：这台设备的采集通道压根没有收光参数，因此收光过低告警不会触发。需要 TR-069 纳管才能读到 RXPower。": "Not a sampling failure: this device's collection channel exposes no RX parameter at all, so the low-RX alert cannot fire. RXPower is only readable over TR-069.",
		"trace": "trace",
		// 上报记录里的 trace_id 列：点一下复制整条日志链的检索键
		"点击复制": "Click to copy",
		"暂无记录": "No records yet",

		// ---- 终端弹窗 ----
		"关闭":      "Close",
		"终端 ·":    "Clients ·",
		"台 · 子设备": " clients · ",
		"台 ·":     " sub-device clients ·",
		"台":       " clients",
		"台终端":     " clients",
		"主机名：":    "Hostname: ",
		"地址：":     "Address: ",
		"设备未上报":   "Not reported",
		"没有终端":    "No clients",

		// ---- 登录页 ----
		"登录 · LightCat 光猫管家": "Sign in · LightCat ONT Manager",
		"请登录后使用面板":           "Sign in to use the panel",
		"账号":                 "Username",
		"密码":                 "Password",
		"登录":                 "Sign in",
		"账号密码在「设置」页里改；忘了的话，用": "Change the credentials on the Settings page; if you forgot them, start once with ",
		"起一次就能进来。":            " to get back in.",

		// ---- 设置页 ----
		"设置 · LightCat 光猫管家": "Settings · LightCat ONT Manager",
		"监听（CWMP）":           "CWMP listen",
		"面板监听":               "Panel listen",
		"与 ACS 同一端口":         "Same port as ACS",
		"访问控制":               "Access control",
		"已启用":                "Enabled",
		"未启用":                "Disabled",
		"监听地址已保存，重启服务后生效。": "Listen addresses saved; they take effect after a restart.",
		"监听地址":    "Listen address",
		"账号密码保护":  "Login protection",
		"启用":      "Enabled",
		"新密码":     "New password",
		"留空表示不修改": "Leave empty to keep current",
		"至少 6 位":  "At least 6 characters",
		"确认密码":    "Confirm password",
		"保存":      "Save",

		// ---- 设备详情页：主机收光 / 发光（基本信息里那两行）----
		"收光":    "Rx power",
		"发光":    "Tx power",
		"光模块温度": "Optical module temperature",
		"光模块电压": "Optical module voltage",
		"光模块偏流": "Optical module bias current",

		// ---- 设备详情页：光功率趋势图与 Web 只读提示 ----
		"光功率趋势":     "Optical trend",
		"收光功率趋势":    "Rx power trend",
		"发光功率趋势":    "Tx power trend",
		"光模块温度趋势":   "Optical module temperature trend",
		"最近 %d 次采集": "last %d samples",
		"Web 适配通道只读：该操作需真 TR-069 接入": "Read-only web adapter channel: needs real TR-069",
		"该设备经 Web 适配通道接入（只读）：信息、光功率、终端都来自光猫 Web 界面；重启 / 唤醒 / 改配置需要设备配合的操作要等真 TR-069 接入后才可用。": "This device is connected through the read-only web adapter channel: info, optical readings and clients come from the ONT's own web UI. Reboot / wake / config changes need real TR-069 and stay disabled until it is connected.",

		// ---- 告警页与告警区块 ----
		"告警 · LightCat 光猫管家": "Alerts · LightCat ONT Manager",
		"告警":                 "Alerts",
		"阈值告警记录（收光过低 / 过温 / 光口异常 / 离线）": "Threshold alert log (low Rx / overheat / optical port / offline)",
		"收光过低 / 光模块过温 / 光口异常 / 设备离线时自动记录；同设备同类告警有冷却窗口，持续越限不会重复轰炸。阈值用启动参数配置（-alert-rx-low / -alert-temp-high / -alert-offline），配了 -alert-webhook 会另推一份 JSON。": "Recorded automatically on low Rx power / module overheat / optical port down / device offline. Same-kind alerts have a cooldown window, so a persistent breach won't spam. Thresholds are set via startup flags (-alert-rx-low / -alert-temp-high / -alert-offline); with -alert-webhook a JSON copy is pushed.",
		"内容":     "Details",
		"推送":     "Push",
		"已推送":    "Pushed",
		"还没有告警。": "No alerts yet.",
		"还没有告警":  "No alerts",
		"收光过低 / 光模块过温 / 光口异常 / 设备离线时会自动记录在这里。": "Low RX power, module overheating, optical port faults and offline devices are recorded here automatically.",
		"最近告警":   "Recent alerts",
		"查看全部告警": "View all alerts",
		// 告警类型与消息（后端拼出来，走 TS 智能翻译；数字已预格式化成 %s）
		"收光过低":  "Low Rx power",
		"光模块过温": "Module overheat",
		"光口异常":  "Optical port down",
		"设备离线":  "Device offline",
		"收光功率 %s dBm，低于阈值 %s dBm": "Rx power %s dBm, below threshold %s dBm",
		"光模块温度 %s ℃，高于阈值 %s ℃":    "Module temperature %s ℃, above threshold %s ℃",
		"光口状态异常：%s":               "Optical port state abnormal: %s",
		"设备判定离线（多次探测无响应）":         "Device marked offline (no response after repeated probes)",

		// ---- 预设页 ----
		"预设 · LightCat 光猫管家": "Presets · LightCat ONT Manager",
		"预设":                 "Presets",
		"预设：事件/条件命中时自动下发参数": "Presets: auto-apply parameters on event/condition",
		"「什么事件 / 什么条件下，自动对设备做哪串操作」——设备上报命中时，动作在同一次会话里按序下发，不用等下一轮周期。编辑预设会清掉它的触发记录（改过的预设重新生效一次）。": "\"Which actions to apply automatically on which event/condition\" — when a device Inform matches, actions are delivered in order within the same session. Editing a preset clears its fire records, so the changed preset takes effect again.",
		"触发":         "Trigger",
		"条件":         "Condition",
		"动作":         "Actions",
		"删除":         "Delete",
		"已停用":        "Disabled",
		"每台一次":       "once per device",
		"确定删除这条预设吗？": "Delete this preset?",
		"还没有预设。下面建一条：比如「首次纳管时把周期上报间隔写成 300 秒」。": "No presets yet. Create one below, e.g. \"set PeriodicInformInterval to 300 on first provision\".",
		"新建预设":              "New preset",
		"例如：纳管即配好周期上报":      "e.g. provision periodic inform on first contact",
		"触发事件":              "Trigger events",
		"首次纳管":              "First provision",
		"条件（可选）":            "Condition (optional)",
		"参数名后缀，如 ModelName": "parameter name suffix, e.g. ModelName",
		"比较值（exists 不用填）":   "value (not needed for exists)",
		"每行一个动作：SET 参数名=值（可用 |类型 指定 unsignedInt 等）；GET 参数名。# 开头是注释。": "One action per line: SET name=value (optional |type such as unsignedInt); GET name. Lines starting with # are comments.",
		"每台设备只触发一次": "Fire only once per device",
		"创建预设":      "Create preset",
		// 预设的后端提示与摘要（走 TS 智能翻译）
		"写 %d 项（%s）": "write %d param(s) (%s)",
		"读 %d 项":     "read %d param(s)",
		"预设「%s」已创建，设备下次上报时生效": "Preset \"%s\" created; it takes effect on the device's next Inform",
		"预设已启用":   "Preset enabled",
		"预设已停用":   "Preset disabled",
		"预设已删除":   "Preset deleted",
		"预设名不能为空": "Preset name is required",
		"至少要选一个触发条件（事件码或「首次纳管」）":        "Pick at least one trigger (event code or \"First provision\")",
		"至少要有一个动作（SET 参数名=值 或 GET 参数名）": "At least one action is required (SET name=value or GET name)",

		// ---- 固件页 ----
		"固件 · LightCat 光猫管家": "Firmware · LightCat ONT Manager",
		"固件":                 "Firmware",
		"固件与文件":              "Firmware & files",
		"固件与文件：上传并下发到设备": "Firmware & files: upload and deploy to devices",
		"上传的固件/配置文件存在服务端文件库里；「下发」给设备入队一条 Download 任务，设备下次会话收到指令后**自己来拉文件**（内置文件服务），传完以 TransferComplete 回报成败，任务历史里能看到结果。": "Uploaded firmware/config files live in the server-side file library. \"Deploy\" queues a Download task; on its next session the device pulls the file itself (built-in file service) and reports the outcome via TransferComplete — check the task history for results.",
		"未配置 -acs-url：下发时文件地址会按面板当前访问地址拼，设备不一定可达。生产部署建议配置设备视角的 ACS 对外地址（如 http://10.0.0.1:7547）。":                         "-acs-url is not set: deploy URLs fall back to the panel's host, which the device may not be able to reach. For production, configure the ACS address as seen by devices (e.g. http://10.0.0.1:7547).",
		"版本":   "Version",
		"适用型号": "Model",
		"大小":   "Size",
		"上传时间": "Uploaded",
		"通用":   "Any",
		"确定删除这份文件吗？已在排队/进行中的下载会失败。": "Delete this file? Queued/running downloads will fail.",
		"文件库是空的，先上传一份固件。":           "The library is empty; upload a firmware image first.",
		"上传文件":                "Upload file",
		"文件":                  "File",
		"如 V5R023C10S200（可空）": "e.g. V5R023C10S200 (optional)",
		"如 V271-20（空 = 通用）":   "e.g. V271-20 (empty = any)",
		"上传":                  "Upload",
		"下发到设备":               "Deploy to device",
		"确定给这台设备下发这份文件吗？固件下发成功后设备通常会自动重启。": "Deploy this file to the device? After a successful firmware transfer the device usually reboots itself.",
		"延迟（秒）": "Delay (s)",
		"批量升级时错峰用（DelaySeconds）；0 = 设备收到指令就拉。": "For staggering bulk upgrades (DelaySeconds); 0 = fetch immediately.",
		"下发": "Deploy",
		"有文件、也有纳管设备时才能下发。": "Deploy needs at least one file and one managed device.",
		// 固件后端提示（走 TS 智能翻译）
		"Web 内容":               "Web content",
		"配置文件":                 "Configuration file",
		"已上传 %s（%s，SHA256 %s）": "Uploaded %s (%s, SHA256 %s)",
		"已删除「%s」":              "Deleted \"%s\"",
		"已入队下载任务 #%d；设备下次会话收到指令后自己来拉文件":              "Download task #%d queued; the device pulls the file on its next session",
		"（注意：未配置 -acs-url，URL 按面板访问地址拼的 %s，请确认设备可达）": "(note: -acs-url not set; URL built from the panel host %s — make sure the device can reach it)",
		"下发失败: %s":            "Deploy failed: %s",
		"设备或文件 ID 非法":         "Invalid device or file ID",
		"延迟秒数要在 0 ~ 86400 之间": "Delay must be within 0–86400 seconds",

		// ---- 无线编辑页 ----
		"无线设置 ·": "Wi-Fi settings ·",
		"无线设置":   "Wi-Fi settings",
		"没有检测到改动，未下发任何参数。": "No changes detected, nothing was sent.",
		"已入队": "Queued ",
		"个参数的修改（SetParameterValues）。":     " parameter change(s) (SetParameterValues).",
		"设备下次 Inform 或连接时会下发；下发成功后会自动把参数": "They are delivered on the device's next Inform/connection, and the values are then read back",
		"读回核对": " and verified",
		"下面的任务列表里能看到结果。": "the result shows up in the task list below.",
		"已关闭":     "Disabled",
		"只读":      "read-only",
		"为空表示不修改": "empty = unchanged",
		"提交":      "Submit",
		"这台设备还没有采集到可编辑的无线参数。": "No editable Wi-Fi parameters collected for this device yet.",
		"先点":             "Open the ",
		"设备详情页":          "device page",
		"的「重新采集无线概况」。":   " and click “Re-collect Wi-Fi overview”.",
		"高级：直接设置任意参数":    "Advanced: set any parameter directly",
		"可直接指定表单里没有的参数。": "For parameters that are not in the form above.",
		"自动）":            "auto)",
		"最近任务":           "Recent tasks",

		// ---- app.js（分页等）----
		"看到第几页 / 每页多少条":        "Current page / rows per page",
		"‹ 上一页":                "‹ Prev",
		"下一页 ›":                "Next ›",
		"每页 %d 条":              "%d / page",
		"共 %d 条 · 第 %d / %d 页": "%d rows · page %d / %d",
		"共 %d 条":               "%d rows",

		// ---- 设置页：改完监听地址后的「立即重启服务」----
		"重启中 · LightCat 光猫管家": "Restarting · LightCat ONT Manager",
		"正在重启服务":              "Restarting the service",
		"重启只断几秒；新端口起不来会自动退回旧地址。设备侧配的 ACS 地址若也改了，记得同步改。": "The restart only takes a few seconds, and the old address is restored automatically if the new port fails to come up. If you changed the ACS address on the devices too, remember to update it there.",
		"确定现在重启服务吗？重启期间面板会短暂断开。":                        "Restart the service now? The panel will be briefly offline during the restart.",
		"立即重启服务":     "Restart the service now",
		"也可以稍后自己重启。": "You can also restart it yourself later.",
		"重启用你自己平时的办法：systemctl restart acs 或脚本里的 restart。": "Restart it the way you usually do: systemctl restart acs, or the restart command in your script.",
		"回到设备列表": "Back to the device list",
		"服务已重启，面板地址没有变化，直接刷新即可。": "The service has restarted and the panel address is unchanged — just refresh.",
		"服务已重启，面板已迁到新地址：":        "The service has restarted; the panel has moved to:",
		"秒后自动跳转；没跳的话点上面那个地址。":    "seconds until the automatic redirect; click the address above if it doesn't happen.",
		"若新地址一时打不开，稍等几秒再刷新一次。":   "If the new address doesn't open at once, wait a few seconds and refresh.",
		"现在就过去": "Go there now",
		"新进程已经起来，新地址可以访问了。":           "The new process is up and the new address is reachable.",
		"服务已退出，正在由 systemd 拉起（通常几秒）。": "The process has exited; systemd is starting it again (usually a few seconds).",

		// ---- 自动重启失败时的提示（后端拼出来的，走 TSmart）----
		"这个运行方式不支持自动重启，请手动重启服务": "This run mode doesn't support automatic restart; please restart the service manually",
		"重启失败：%s，服务仍在原地址运行":     "Restart failed: %s; the service is still running on the old address",
		"%s 用不了：%s": "%s can't be used: %s",
		"起新进程失败：%s": "Couldn't start the new process: %s",
	})
}

// 概览页/详情页前端增强（可排序表头、来源 IP 列、FTTR 徽章、最近告警、
// 复制按钮、详情页子导航）新增的词条。
func init() {
	Register(map[string]string{
		"%d 台离线":        "%d offline",
		"%d 台 FTTR 子设备": "%d FTTR sub-devices",
		"最近一次上报的事件码":    "Event codes from the latest Inform",
		"复制":            "Copy",
		"复制序列号":         "Copy serial number",
	})
}

// 设备清单页与设置页 Prometheus 对接区块新增的词条。
func init() {
	Register(map[string]string{
		"清单":                   "Inventory",
		"设备清单":                 "Device inventory",
		"设备清单 · LightCat 光猫管家": "Device inventory · LightCat",
		"全部设备资产：在线 / 离线 / 历史纳管，含 WAN 口 IP":           "All device assets: online, offline and previously provisioned, with WAN IP",
		"全部设备资产：在线的、离线的、历史上纳管过的都在，直到手动删除才消失。点表头可排序。": "Every device asset lives here: online, offline and previously provisioned, kept until manually deleted. Click a column header to sort.",
		"导出为 CSV（UTF-8 带 BOM，Excel 直接打开）":            "Export as CSV (UTF-8 with BOM, opens directly in Excel)",
		"Prometheus 监控对接": "Prometheus integration",
		"抓取端点":            "Scrape endpoint",
		"复制抓取端点":          "Copy scrape endpoint",
		"复制 API Token":    "Copy API token",
		"用启动参数 -api-token 配置；配了之后脚本与 Prometheus 用 Bearer 方式携带。": "Configure with the -api-token flag; scripts and Prometheus then send it as a Bearer token.",
		"Prometheus 抓取配置示例（把 127.0.0.1 换成面板实际可达的地址）：":           "Sample Prometheus scrape config (replace 127.0.0.1 with the panel's reachable address):",
		"暴露的指标（全部是当前存量 gauge）：":                                 "Exposed metrics (all are current-stock gauges):",
		"指标":      "Metric",
		"含义":      "Description",
		"已纳管设备总数": "Total managed devices",
		"在线设备数":   "Devices online",
		"正在探测的设备数（超期未上报）":      "Devices being probed (missed their inform period)",
		"已入库参数行数":              "Stored parameter rows",
		"待办任务数（排队等设备会话）":       "Pending tasks (waiting for a device session)",
		"已下发等待设备应答的任务数":        "Tasks delivered, awaiting the device's response",
		"失败任务数":                "Failed tasks",
		"Inform 记录条数（按保留上限裁剪）": "Inform records (capped by retention limit)",
		"告警记录条数":               "Alert records",
		"光功率历史行数":              "Optical history rows",
	})
}

func init() {
	Register(map[string]string{
		"已配置": "Configured",
		"未配置": "Not configured",
	})
}

func init() {
	Register(map[string]string{
		// ---- 设置页：API Token 面板配置 + 监控配置下载 ----
		"Prometheus / API Token": "Prometheus / API token",
		"留空表示不启用":                "Leave empty to keep disabled",
		"生成":                     "Generate",
		"生成 36 位随机密钥填入":          "Generate a 36-char random key into the field",
		"清除已保存的 Token（回落到启动参数 -api-token 的值）":                          "Clear the saved token (falls back to the -api-token startup value)",
		"Token 给 /api/* 与 /metrics 用（Bearer 方式）；保存在本机数据库，改完立即生效，不用重启。": "The token authenticates /api/* and /metrics (Bearer scheme). It is stored in the local database and takes effect immediately — no restart needed.",
		"来源：面板":   "set from the panel",
		"来源：启动参数": "set by the startup flag",
		"在上面表单里设置，或用启动参数 -api-token；配了之后脚本与 Prometheus 用 Bearer 方式携带。": "Set it in the form above, or via the -api-token startup flag; scripts and Prometheus then send it as a Bearer token.",
		"配置下载":               "Config downloads",
		"下载 Prometheus 抓取配置": "Download Prometheus scrape config",
		"下载 Grafana 面板 JSON": "Download Grafana dashboard JSON",
		"抓取配置里已带上当前 Token（若有），改了 Token 记得重新下载；Grafana 导入：Dashboards → Import，选这份 JSON，数据源选你的 Prometheus。": "The scrape config embeds the current token (if any) — re-download after changing it. Grafana: Dashboards → Import, pick this JSON and choose your Prometheus datasource.",
		"API Token 要么填新值、要么勾选清除，不能同时":        "API token: either enter a new value or tick clear — not both",
		"API Token 太短：至少 16 位（点「生成」可以现场造一个）": "API token is too short: at least 16 characters (click Generate to make one)",
		"API Token 不能包含空白字符":                 "API token must not contain whitespace",
		"API Token 已生效":                      "API token is now in effect",
	})
}

func init() {
	Register(map[string]string{
		"API Token": "API token",
	})
}

// 帮助页（/help）的文案。之前这一页不存在，英文模式下会整页露中文 ——
// i18n 表的覆盖缺口和产品功能缺口是一回事：功能做了，词条没跟上。
func init() {
	Register(map[string]string{
		"使用帮助 · LightCat 光猫管家": "Help · LightCat",
		"这是什么":                 "What this is",
		"第一次接入设备":              "Adding your first device",
		"页面怎么用":                "How the pages work",
		"常见问题":                 "Common questions",
		"版本与反馈":                "Version & feedback",
		"当前版本":                 "Current version",
		"确认本服务已经启动":            "Make sure the service is running",
		"启动后终端会打印 ACS 的监听地址（默认 :7547）与面板地址。面板首页现在应该还没有设备，这是正常的。": "On startup the terminal prints the ACS listen address (default :7547) and the panel URL. The panel shows no devices yet — that is expected.",
		"把光猫的 ACS URL 指向本服务":          "Point the ONT's ACS URL at this service",
		"在光猫的 TR-069 配置里把 ACS URL 填成": "In the ONT's TR-069 settings, set the ACS URL to ",
		"（或根路径": " (or the root path",
		"）。ACS URL 末尾的 IP 必须是光猫能访问到的地址，":  "). The IP in the ACS URL must be reachable **from the ONT**,",
		"不要填 127.0.0.1 —— 那是光猫自己，不是你的面板。": "do not use 127.0.0.1 — that is the ONT itself, not your panel.",
		"等设备主动 Inform": "Wait for the device to Inform",
		"设备上线后会自动上报。周期通常是几分钟到一天不等（取决于设备配置），也可以在设备详情页点「采集」主动催一次。": "Once the device is up it reports on its own. The interval is usually minutes to a day (device-configured); you can also trigger it from the device page with “Collect”.",
		"上报后设备就会出现在「设备列表」里。": "The device then appears in the device list.",
		"没有超管账号？用 Web 适配通道":  "No superuser account? Use the Web adapter",
		"LightCat 是光猫（ONU）的纳管与运维面板：它实现 TR-069 / CWMP 协议，让光猫主动上报参数与任务结果，把散落在各处的「设备信息、无线终端、光功率、固件升级、告警」收进一个界面。": "LightCat is a management and operations panel for ONTs. It implements TR-069 / CWMP so the ONT reports parameters and task results on its own, gathering device info, wireless clients, optical power, firmware upgrades and alerts into one place.",
		"支持两条接入通道：有运营商超管时走标准 CWMP；没有超管时，用光猫的普通账号经 Web 适配通道（ontweb）纳管，同样只读、不改设备配置。":                            "There are two onboarding paths: with a carrier superuser account use standard CWMP; without one, manage the ONT through its ordinary account via the Web adapter (ontweb) — read-only either way.",
		"普通账号也能纳管：跑一次一次性采集，或配 -ontweb-* 让服务端定时采。":                                                             "An ordinary account works too: run a one-off collection, or configure -ontweb-* for scheduled polling.",
		"日常运维的主页面：在线状态、光功率、参数数一目了然。点表头可排序，搜索框支持序列号 / 备注 / 名称 / SSID。":                                         "The main operations page: online state, optical power and parameter counts at a glance. Click a column header to sort; search covers serial / note / name / SSID.",
		"资产盘点视角：不筛选、不裁列，历史上纳管过的设备都在，连低频字段（WAN 口 IP、首次纳管时间）也列出来。":                                              "An asset-inventory view: no filters, no trimmed columns. Every device ever managed is here, including low-traffic fields (WAN IP, first-seen time).",
		"收光过低、光模块过温、光口异常、设备离线的记录，配了 webhook 还会额外推送一份。":                                                        "Records of low RX power, overheating, optical port faults and offline devices; with a webhook configured a copy is also pushed.",
		"「事件 + 条件命中时自动下发参数」：比如设备重连后自动把 5G 名字改回来。":                                                             "“Event + condition → set parameters automatically”, e.g. restore the 5G SSID after a device reboots.",
		"上传固件/配置文件并下发到设备；设备自己来拉 URL，支持批量错峰。":                                                                  "Upload firmware or config files and push them to devices; the ONT fetches the URL itself, with staggered scheduling for batches.",
		"监听端口、面板账号密码、API Token；还能一键下载 Prometheus 抓取配置与 Grafana 看板。":                                           "Listen ports, panel credentials, API token; one-click download of the Prometheus scrape config and the Grafana dashboard.",
		"先确认光猫的 ACS URL 指向的是面板所在机器的可达地址（不是 127.0.0.1）；再看 ACS 侧有没有收到 Inform —— 面板开着自动刷新时状态会自己变。":               "First check that the ONT's ACS URL points at an address reachable from the panel host (not 127.0.0.1); then check whether the ACS side received an Inform — with auto-refresh on, the state updates by itself.",
		"设备没出现在列表里？": "A device is not showing up?",
		"这一台还没采到光功率。点设备详情页的「采集」下发一次读取任务，设备下次 Inform 时结果会回来。不同厂商的参数路径差异很大，认不出来时可以在「设置」里配映射表。":                                                                   "No optical reading for this device yet. Use “Collect” on the device page to queue a read; results come back on its next Inform. Vendor parameter paths differ widely — add a mapping in Settings when a reading cannot be identified.",
		"先确认光猫的 ACS URL 指向的是面板所在机器的可达地址（不是 127.0.0.1）；First check that the ONT's ACS URL points at an address reachable from the panel host (not 127.0.0.1); ": ": ,:      ,",
		"收光显示「-」？": "Optical power shows “-”?",
		"在「设置」页配一个 API Token（至少 16 位），然后下载 Prometheus 抓取配置，它已经带上了可达地址与 Bearer token，并进 prometheus.yml 即可。Grafana 看板也可以在同页下载，导入后数据源选你自己的 Prometheus。": "Set an API Token (16+ characters) on the Settings page, then download the Prometheus scrape config — it already carries the reachable address and the Bearer token, just merge it into prometheus.yml. The Grafana dashboard is on the same page; import it and pick your own Prometheus as the data source.",
		"这一台还没采到光功率。点设备详情页的「采集」下发一次读取任务，":                       "No optical reading for this device yet. Use “Collect” on the device page to queue a read; ",
		"用环境变量 ACS_WEB_AUTH=off 起一次就能进去（救急用），进去后在「设置」里改完密码再关掉。": "Start once with ACS_WEB_AUTH=off to get in (emergency only), change the password under Settings, then turn it back off.",
		"想让 Prometheus 抓数据？": "Want to scrape with Prometheus?",
		"在「设置」页配一个 API Token（至少 16 位），然后下载 Prometheus 抓取配置，": "Set an API Token (16+ characters) on the Settings page, then download the Prometheus scrape config — ",
	})
}

// 界面改造（空状态 / 帮助页 / 版本号）带进来的新词条。
// 单开一个 init 块而不是并进上面的：那几个块各自成组（概览 / 设备 / 帮助），
// 追加时不必和已有行做空格对齐，gofmt 会各自对齐自己的组。
func init() {
	Register(map[string]string{
		"帮助": "Help",
		"使用帮助：首次接入 / 常见问题": "Help: onboarding & FAQ",
		"当前版本":     "Current version",
		"看全部设备":    "Show all devices",
		"该标签下没有设备": "No devices carry this tag",
		"还没有设备接入":  "No devices have joined yet",
		"还没有告警":    "No alerts",
		"去设置":      "Open settings",
		"收光过低 / 光模块过温 / 光口异常 / 设备离线时会自动记录在这里。": "Low RX power, module overheating, optical port faults and offline devices are recorded here automatically.",
		"把 CPE 的 ACS URL 指到本服务的":               "Point the CPE's ACS URL at ",
		"设备下次 Inform 就会出现在这里。":                 " — the device shows up here on its next Inform.",
		"），设备下次 Inform 就会出现在这里。":               " — the device shows up here on its next Inform.",
	})
}

// 帮助页最后一段的词条（单独成块：前一次批量合并时这三条被误删了，
// 且它们与上面几段没有语义关联，值得单独留在末尾便于校对）。
func init() {
	Register(map[string]string{
		"忘了面板密码？":         "Forgot the panel password?",
		"项目与文档见仓库 README": "Project and docs: see the repository README",
		"升级：重新下载对应架构的发布包覆盖二进制即可，无数据库迁移。": "Upgrading: download the release package for your architecture and replace the binary — no database migration.",
	})
}

// 空状态全面升级后带进来的词条（图标 + 标题 + 说明三段式）。
func init() {
	Register(map[string]string{
		"还没有采集到 WiFi 信息":     "No Wi-Fi data yet",
		"还没有采集到参数":           "No parameters collected yet",
		"已探测到子设备对象，但还没采集到内容": "Sub-device objects detected, but nothing collected yet",
		"等设备下次 Inform 后这里会显示每个子设备的型号、MAC 与在线终端数。": "Each sub-device's model, MAC and client count will appear here after the device's next Inform.",
		"等设备下次上报，或点上面的「重新获取设备信息」。":                "Wait for the next Inform, or use “Refresh device info” above.",
		"这里记录所有下发到设备的指令与它的执行结果。":                  "Every command sent to the device and its outcome are recorded here.",
		"暂无上报记录": "No Inform records",
		"设备每次 Inform（TR-069 主动上报）都会在这里留下一条。": "Each Inform from the device (a TR-069 report) leaves an entry here.",
		"文件库是空的": "The file library is empty",
		"上传一份固件或配置文件后，就能下发给设备（设备自己来拉 URL）。": "Upload a firmware or config file, then you can push it to devices (the device fetches the URL itself).",
		"查看接入步骤": "See the onboarding steps",
	})
}

// 设置页保存后的提示条（后端把中文原文塞进 ?msg=，模板用 {{TS}} 翻译）。
// 这批原先一个都没翻 —— 英文界面下改端口 / 改密码 / 设 token 都会露出中文，
// 而这几个正是管理员最常做的动作。docs/notes/i18n.md 记着这处遗留，这里补齐。
func init() {
	Register(map[string]string{
		"已保存":          "Saved",
		"已保存。":         "Saved.",
		"ACS 监听地址不能为空": "The ACS listen address cannot be empty",
		"面板账号要 2–32 位，只能用字母、数字与 . _ - @": "Panel username must be 2–32 characters: letters, digits and . _ - @ only",
		"密码至少 6 位":                           "Password must be at least 6 characters",
		"两次输入的密码不一样":                         "The two passwords do not match",
		"启用了账号密码保护，就得设一个密码":                  "Enabling password protection requires setting a password",
		"API Token 太短：至少 16 位（点「生成」可以现场造一个）": "API token too short: at least 16 characters (use “Generate” to create one)",
		"API Token 不能包含空白字符":                 "API token cannot contain whitespace",
		"API Token 要么填新值、要么勾选清除，不能同时":        "Set a new token or tick “clear”, not both",
	})
}

// 重拨管家（Redial / 换公网 IP）—— 对齐 luci-app-modem-redial 的能力文案。
func init() {
	Register(map[string]string{
		// ---- 设备页 ----
		"重拨换 IP":   "Redial (change IP)",
		"立即重拨换 IP": "Redial now",
		"重拨中…":     "Redialing…",
		"正在重拨中…":   "A redial is already running…",
		"确定要立即重拨换 IP 吗？当前公网 IP 会断开约 20 秒，期间网络短暂中断。": "Redial now? The current public IP drops for about 20 seconds.",
		"通过光猫 Web 后台把拨号方式在 Manual / AlwaysOn 之间切一圈，强制重新拨号拿新公网 IP。用来解除运营商绑定在当前 IP 上的 UDP QoS 限速。约 20 秒完成，结束会自动退出登录释放单用户会话锁。": "Toggles the modem WAN dial mode Manual/AlwaysOn to force a redial and obtain a new public IP — this lifts ISP UDP QoS bound to the old IP. Takes about 20s; the web session is logged out afterwards to release the single-user lock.",
		"（尚未触发重拨；点上方按钮后这里会实时刷新执行日志）": "(No redial yet; click the button above and the log streams here.)",
		"冷却中，剩余 %d 秒（QoS 监测避让）":      "Cooldown: %d s left (QoS monitor is standing down)",
		"WAN 名称子串": "WAN name substring",
		"该设备经 Web 适配通道接入：信息、光功率、终端都来自光猫 Web 界面；重启 / 唤醒 / 改配置需要设备配合的操作要等真 TR-069 接入后才可用。重拨换 IP 走 Web 写通道，这里可以直接用。": "This device is enrolled via the Web adapter: info, optical power and clients come from the modem web UI. Reboot/wake/config need real TR-069. Redial uses the web write path and works right here.",

		// ---- 设置页 ----
		"重拨管家（换公网 IP）": "Redial manager (change public IP)",
		"通过光猫 Web 后台切拨号方式重新拨号，换掉被运营商 UDP QoS 绑定的公网 IP。手动重拨在设备详情页；这里配置定时、UDP 监测与 Ntfy 通知。": "Force a modem redial via its web UI to replace the public IP an ISP UDP QoS policy is bound to. Manual redial lives on the device page; configure schedule, UDP monitoring and Ntfy here.",
		"启用重拨功能":    "Enable redial",
		"开启":        "On",
		"目标 WAN 名称": "Target WAN name",
		"光猫里负责上网的 WAN 连接名（子串匹配，如 2_INTERNET_R_VID_3961）": "Name of the internet WAN connection (substring match, e.g. 2_INTERNET_R_VID_3961)",
		"断开等待 (秒)": "Disconnect wait (s)",
		"切 Manual 后等 PPPoE 彻底下线的停顿，默认 3 秒": "Pause after switching to Manual so PPPoE fully drops (default 3s)",
		"定时重拨": "Scheduled redial",
		"启用":   "Enable",
		"5 段 cron；默认每天凌晨 4 点。绑定「主重拨设备」执行。": "5-field cron; default 04:00 daily. Runs against the primary redial device.",
		"UDP QoS 监测": "UDP QoS monitor",
		"周期性探测高敏 UDP 目标（DNS/STUN/NTP），连续全不通自动重拨换 IP。": "Probes sensitive UDP targets (DNS/STUN/NTP); auto-redials after consecutive all-fail rounds.",
		"探测周期 (秒)": "Probe interval (s)",
		"连续阈值":     "Fail threshold",
		"冷却 (秒)":   "Cooldown (s)",
		"UDP 目标列表": "UDP targets",
		"逗号/空格分隔 host:port；留空用内置默认": "Comma/space separated host:port; empty = built-in defaults",
		"Ntfy 通知":         "Ntfy notifications",
		"topic":           "topic",
		"Token（可选）":       "Token (optional)",
		"（已设置，留空不改）":      "(set — leave blank to keep)",
		"通知事件":            "Notify on",
		"手动":              "Manual",
		"定时":              "Scheduled",
		"QoS 解限":          "QoS lift",
		"失败告警":            "Failures",
		"保存重拨配置":          "Save redial settings",
		"重拨配置已保存，立即生效":    "Redial settings saved; effective immediately",
		"立即探测一轮":          "Probe once now",
		"最近一轮 UDP 连通性看板：": "Latest UDP connectivity board:",
	})
}

// 重拨管家全量面板（状态卡片 / 四块配置 / 测试通知 / 检查更新 / QoS 日志）。
func init() {
	Register(map[string]string{
		// 状态卡片
		"当前公网 IP": "Public IP",
		"连接状态":    "Connection",
		"拨号模式":    "Dial mode",
		"目标 WAN":  "Target WAN",
		"刷新状态":    "Refresh status",
		"清空日志":    "Clear log",
		"重拨完成，5 秒后自动收起日志（点「立即重拨换 IP」可再次触发）": "Redial finished; the log collapses in 5s (click the button above to redial again)",

		// 设置四块
		"光猫配置":     "Modem settings",
		"定时重拨":     "Scheduled redial",
		"监测重拨":     "QoS monitor",
		"消息推送":     "Notifications",
		"启用定时自动重拨": "Enable scheduled redial",
		"Cron 表达式": "Cron expression",
		"主重拨设备":    "Primary redial device",
		"（不选：定时与 QoS 不自动重拨）":                    "(none: scheduled / QoS auto-redial disabled)",
		"定时重拨与 UDP QoS 自动重拨作用在这一台（家庭场景通常是出口光猫）": "Scheduled and UDP QoS auto-redial target this device (usually the home gateway modem)",
		"启用 UDP 连通性监测":                          "Enable UDP connectivity monitor",
		"实时连通性监测日志":                             "Live connectivity log",
		"（暂无实时监测数据；点「立即探测一轮」或开启监测后自动刷新）":        "(No live data yet; click “Probe once now” or enable the monitor)",
		"QoS 触发重拨历史":                            "QoS redial history",
		"（暂无 QoS 触发记录）":                         "(No QoS trigger records)",
		"清空 QoS 日志":                             "Clear QoS log",
		"确定清空 QoS 触发历史日志吗？":                     "Clear the QoS trigger history log?",

		// Ntfy 测试 / 更新
		"发送测试通知":               "Send test notification",
		"发送中…":                 "Sending…",
		"测试通知已发送":              "Test notification sent",
		"发送失败":                 "Send failed",
		"检查更新":                 "Check for updates",
		"检查中…":                 "Checking…",
		"检查失败":                 "Check failed",
		"打开 Releases":          "Open Releases",
		"手动重拨完成时通知":            "Notify on manual redial",
		"定时自动重拨完成时通知":          "Notify on scheduled redial",
		"UDP QoS 阻断触发换 IP 时通知": "Notify when QoS lift redials",
		"重拨失败告警通知":             "Notify on redial failure",
	})
}

// 重拨状态卡片文案（后端 FormatWanStatus / FormatTrigger / QueryStatus 产出）。
func init() {
	Register(map[string]string{
		"未启用":               "Disabled",
		"未配置":               "Not configured",
		"未知":                "Unknown",
		"已连接":               "Connected",
		"连接中":               "Connecting",
		"已断开":               "Disconnected",
		"自动拨号":              "Always-on",
		"手动拨号":              "Manual",
		"按需拨号":              "On-demand",
		"重拨中...":            "Redialing...",
		"重拨中…":              "Redialing…",
		"登录失败":              "Login failed",
		"未找到指定 WAN":         "Target WAN not found",
		"未找到指定WAN":          "Target WAN not found",
		"正在获取新IP...":        "Fetching new IP...",
		"切换中":               "Switching",
		"错误":                "Error",
		"未找到包含 %q 的 WAN 连接": "No WAN matching %q",
	})
}

// WAN 增删 / 上游 go-acs 吸收能力的界面文案。
func init() {
	Register(map[string]string{
		"确定删除这条 WAN 连接吗？设备会立刻断开该连接（上网业务会中断）。": "Delete this WAN connection? The device drops it immediately (internet will go down).",
		"删除":          "Delete",
		"新增 WAN 连接":   "Add WAN connection",
		"IP 路由":       "IP routed",
		"IP 桥接":       "IP bridged",
		"路由":          "routed",
		"桥接":          "bridged",
		"连接名（留空自动生成）": "Connection name (auto if empty)",
		"用户名":         "Username",
		"密码":          "Password",
		"新建 WAN":      "Create WAN",
		"新建后设备会立刻开始拨号；VLAN / 服务类型 / 绑定会一次性配好。结果在「任务」列表里。": "The device starts dialing immediately; VLAN / service type / bindings are set in one shot. Results appear in the task list.",
	})
}

// 以太网口 / 概览刷新（吸收自上游 go-acs）。
func init() {
	Register(map[string]string{
		"以太网口":              "Ethernet ports",
		"共 %d 个口，已连接 %d 个。": "%d ports, %d up.",
		"端口":                "Port",
		"速率":                "Speed",
		"双工":                "Duplex",
		"收发流量":              "Traffic",
	})
}

// 首页 PON / WAN 摘要。
func init() {
	Register(map[string]string{
		"PON 类型": "PON type",
	})
}

// WAN 编辑弹窗（吸收自上游 go-acs）。
func init() {
	Register(map[string]string{
		"编辑 WAN": "Edit WAN",
		"只下发改过的字段。改 VLAN / 连接类型可能让该连接短暂断开，确认前请确保你知道这个连接是干什么的。": "Only changed fields are written. Changing VLAN / connection type may briefly drop the link — make sure you know what this connection carries.",
		"确定下发这些 WAN 修改吗？改 VLAN 或连接类型可能让设备断网或重新拨号。":             "Apply these WAN changes? VLAN / connection-type changes may drop the network or force a redial.",
		"下发修改":   "Apply changes",
		"删除 WAN": "Delete WAN",
		"删除会立即下发到设备（整条连接，含它的 VLAN / 绑定配置）；删错可能导致断网。":   "Delete is sent immediately (the whole connection, including VLAN / bindings); a mistake can break connectivity.",
		"确定要删除这条 WAN 连接吗？设备上会立刻删除它，正在用的上网/IPTV 业务会中断。": "Delete this WAN connection? It is removed immediately and internet/IPTV on it will stop.",
		"只读":      "read-only",
		"已启用":     "enabled",
		"已关闭":     "disabled",
		"为空表示不修改": "empty = unchanged",
		"没有检测到改动，未下发任何参数。": "No changes detected; nothing was written.",
	})
}

// WAN 编辑表单字段标签与提示（WanForm 产出的后端文案）。
func init() {
	Register(map[string]string{
		"启用":   "Enable",
		"连接名称": "Connection name",
		"华为把 VLAN 编在名字末尾（如 _VID_14），改 VLAN 时这里会自动同步": "Huawei encodes VLAN at the end of the name (e.g. _VID_14); changing VLAN auto-syncs it",
		"VLAN 标签": "VLAN tag",
		"0 = 不打 VLAN 标签；改完可能需要设备重新拨号": "0 = untagged; the device may need to redial after a change",
		"连接类型": "Connection type",
		"服务类型": "Service type",
		"INTERNET / TR069 / IPTV …；华为的连接名里也带这个业务类型": "INTERNET / TR069 / IPTV …; Huawei names also carry this service type",
		"INTERNET / TR069 / IPTV …": "INTERNET / TR069 / IPTV …",
		"寻址方式":                      "Addressing",
		"选「静态」才需要填下面的 IP / 网关":      "IP / gateway below are only needed for Static",
		"启用 NAT":                    "Enable NAT",
		"PPPoE 用户名":                 "PPPoE username",
		"PPPoE 密码":                  "PPPoE password",
		"IP 地址":                     "IP address",
		"DHCP 下由服务器分配，填了也不生效": "Assigned by the server under DHCP; filling it has no effect",
		"DHCP 下由服务器分配":        "Assigned by the server under DHCP",
		"子网掩码":                "Subnet mask",
		"默认网关":                "Default gateway",
		"DNS 服务器":             "DNS servers",
		"多个地址用逗号分隔":           "Separate multiple addresses with commas",
		"MTU":                 "MTU",
		"接口绑定":                "Interface binding",
		"静态":                  "Static",
		"名称":                  "Name",
	})
}

// 一键升级。
func init() {
	Register(map[string]string{
		"一键升级": "Upgrade now",
		"确定要升级到最新版吗？升级会替换本机二进制并重启服务，失败会自动回滚。": "Upgrade to the latest release? The local binary is replaced and the service restarted; failures roll back automatically.",
		"升级完成，请刷新页面确认版本":                      "Upgrade done; refresh the page to confirm the version",
	})
}

// 配置备份 / 固件识别（借鉴 V271 生态工具）。
func init() {
	Register(map[string]string{
		"备份配置": "Backup config",
		"确定让设备备份配置到 ACS 吗？设备会把配置文件推送过来（可能包含敏感信息，落在服务器 files/backups/）。": "Ask the device to back up its config to the ACS? The file may contain secrets and will be stored under files/backups/.",
	})
}
