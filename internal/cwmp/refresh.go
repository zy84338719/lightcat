package cwmp

import (
	"context"
	"strings"
	"time"
)

// 概览类数据（无线概况 / 以太网口 / FTTR 子设备 / WAN）的周期刷新
// （吸收自上游 go-acs）。
//
// 为什么要有：这些数据以前只在纳管那一刻采一次，面板上的「采集」时间永远
// 停在纳管；新建 WAN 拨号成功后界面还显示 Connecting；网线换了口也不更新。
//
// 刷新时机：
//   - 设备**自己的周期上报**（2 PERIODIC）：设备多久报一次，概览就多久新一次
//     （仍要过 -overview-refresh-min 下限，上报太密不至于每会话都枚举）；
//   - 兜底：距上次采集超过 -auto-refresh-wifi（默认 10 分钟）。

// overviewDue 判断「概览类数据」是不是该重采了。
func (s *Server) overviewDue(last time.Time, periodic bool) bool {
	since := time.Since(last)
	if periodic && since >= s.cfg.OverviewRefreshFloor {
		return true
	}
	return since >= s.cfg.WiFiRefreshInterval
}

// lanEthSubtreePath 返回以太网口对象所在子树的路径。
func lanEthSubtreePath(root string) string {
	if root == "" {
		root = "InternetGatewayDevice."
	}
	if strings.HasPrefix(root, "Device.") {
		return "Device.Ethernet."
	}
	return root + "LANDevice."
}

// lanEthSuffixes 是「以太网口」那块表要的字段（TR-098 与 TR-181 两套命名都列上）。
var lanEthSuffixes = []string{
	".Name",
	".Status",
	".Enable",
	".MACAddress",
	".MaxBitRate",
	".DuplexMode",
	".X_HW_Speed",
	".X_HW_DuplexMode",
	".Stats.BytesSent",
	".Stats.BytesReceived",
}

// lanEthGatePatterns 判断「这台设备有没有以太网口对象」。
var lanEthGatePatterns = []string{
	"%lanethernetinterfaceconfig.%",
	"device.ethernet.interface.%",
}

// EnqueueFetchLanEth 入队一条「采集以太网口概况」的任务。
func (s *Server) EnqueueFetchLanEth(ctx context.Context, deviceID int64) (int64, error) {
	d, err := s.store.GetDevice(deviceID)
	if err != nil {
		return 0, err
	}
	return s.enqueueSubtree(ctx, deviceID, gpnPayload{
		Path:      lanEthSubtreePath(d.DataModelRoot),
		ThenFetch: true,
		Include:   lanEthSuffixes,
	})
}

// refreshFttrIfDue 到点就刷新这台设备的 FTTR / 子设备子树。
func (s *Server) refreshFttrIfDue(ctx context.Context, deviceID int64, periodic bool) {
	if s.cfg.WiFiRefreshInterval <= 0 {
		return
	}
	sample, last, ok := s.store.LastSubtreeAt(deviceID, fttrProbeCandidates)
	if !ok {
		return
	}
	if !s.overviewDue(last, periodic) {
		return
	}
	prefix, found := detectFTTRPrefix([]string{sample})
	if !found {
		return
	}
	if _, err := s.EnqueueFetchSubtree(ctx, deviceID, prefix, nil, 0); err != nil {
		s.log.WarnContext(ctx, "入队刷新 FTTR 子设备失败", "device_id", deviceID, "err", err)
		return
	}
	s.log.InfoContext(ctx, "FTTR 子设备到期，已安排刷新", "device_id", deviceID, "prefix", prefix)
}

// refreshWANIfDue 到点刷新 WAN 连接概况。
func (s *Server) refreshWANIfDue(ctx context.Context, deviceID int64, periodic bool) {
	if s.cfg.WiFiRefreshInterval <= 0 {
		return
	}
	// 用 ConnectionStatus 判断「上次采集时间」：Inform 本身带 ExternalIPAddress，
	// 拿整棵 WANDevice 的最新时间会永远等于「刚才」。
	_, last, ok := s.store.LastParamLike(deviceID, []string{
		"%.wanipconnection.%.connectionstatus",
		"%.wanpppconnection.%.connectionstatus",
	})
	if !ok {
		return
	}
	if !s.overviewDue(last, periodic) {
		return
	}
	if _, err := s.EnqueueFetchWAN(ctx, deviceID); err != nil {
		s.log.WarnContext(ctx, "入队刷新 WAN 概况失败", "device_id", deviceID, "err", err)
		return
	}
	s.log.InfoContext(ctx, "WAN 连接概况到期，已安排刷新", "device_id", deviceID)
}

// refreshLanEthIfDue 到点刷新以太网口概况。
func (s *Server) refreshLanEthIfDue(ctx context.Context, deviceID int64, periodic bool) {
	if s.cfg.WiFiRefreshInterval <= 0 {
		return
	}
	_, last, ok := s.store.LastParamLike(deviceID, lanEthGatePatterns)
	if !ok {
		// 库里没见过网口对象：可能是真没有，也可能纳管早于本功能、没人采过。
		// 查任务历史，没采过就补试一次。
		if s.store.HasTaskPayload(deviceID, `"`+lanEthSubtreePath("InternetGatewayDevice.")+`"`) ||
			s.store.HasTaskPayload(deviceID, `"Device.Ethernet."`) {
			return
		}
		if _, err := s.EnqueueFetchLanEth(ctx, deviceID); err != nil {
			s.log.WarnContext(ctx, "入队采集以太网口失败", "device_id", deviceID, "err", err)
			return
		}
		s.log.InfoContext(ctx, "这台设备还没采过以太网口，补采一次", "device_id", deviceID)
		return
	}
	if !s.overviewDue(last, periodic) {
		return
	}
	if _, err := s.EnqueueFetchLanEth(ctx, deviceID); err != nil {
		s.log.WarnContext(ctx, "入队刷新以太网口失败", "device_id", deviceID, "err", err)
		return
	}
	s.log.InfoContext(ctx, "以太网口概况到期，已安排刷新", "device_id", deviceID)
}
