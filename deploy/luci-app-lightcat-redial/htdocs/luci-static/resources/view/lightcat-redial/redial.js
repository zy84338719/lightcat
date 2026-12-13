'use strict';
'require view';
'require form';
'require fs';
'require ui';

var PLUGIN_VERSION = 'v1.9.0';
var CLI = '/usr/bin/lightcat-redial';
var LOG_FILE = '/tmp/log/lightcat-redial.log';
var UPDATE_CACHE = '/tmp/log/lightcat-redial-update-cache.json';
var WATCHDOG_INIT = '/etc/init.d/lightcat-watchdog';

function formatConnStatus(status) {
	if (!status || status === '未知') return _('未知');
	var s = String(status).trim();
	var sLower = s.toLowerCase();
	if (sLower === 'connected' || s === '已连接') return _('已连接');
	if (sLower === 'connecting' || s === '正在连接' || s === '连接中') return _('正在连接');
	if (sLower === 'disconnected' || sLower === 'unconnected' || s === '未连接' || s === '已断开') return _('未连接');
	if (sLower === 'disconnecting' || s === '正在断开') return _('正在断开');
	if (s === '未配置') return _('未配置');
	if (s === '未启用') return _('未启用');
	if (s === '登录失败') return _('登录失败');
	if (s === '重拨中...' || s === '重拨中') return _('重拨中...');
	return s;
}

function formatTriggerMode(trigger) {
	if (!trigger || trigger === '-' || trigger === '未知') return trigger || '-';
	var t = String(trigger).trim();
	var tLower = t.toLowerCase();
	if (tLower === 'alwayson' || t === '自动拨号') return _('自动拨号');
	if (tLower === 'manual' || t === '手动拨号') return _('手动拨号');
	if (tLower === 'ondemand' || t === '按需拨号') return _('按需拨号');
	if (t === '切换中') return _('切换中');
	return t;
}

function getConnStatusColor(status) {
	if (!status) return '#ffc107';
	var s = String(status).trim().toLowerCase();
	if (s === 'connected' || status === '已连接') return '#28a745';
	if (s === 'disconnected' || s === 'unconnected' || status === '未连接' || status === '已断开') return '#dc3545';
	if (status === '未配置' || status === '未启用') return '#6c757d';
	if (status === '登录失败') return '#dc3545';
	return '#ffc107';
}

function esc(s) {
	return String(s == null ? '' : s)
		.replace(/&/g, '&')
		.replace(/</g, '<')
		.replace(/>/g, '>')
		.replace(/"/g, '"');
}

function parseJSON(raw) {
	try {
		return JSON.parse(String(raw || '').trim() || '{}');
	} catch (e) {
		return null;
	}
}

/* 密码 / Token：表单恒显空；已设置时 placeholder 提示「已设置，留空不改」 */
function addSecretOption(s, name, title, desc) {
	var o = s.option(form.Value, name, title);
	o.password = true;
	o.rmempty = false;
	o.optional = true;
	o.placeholder = _('请输入，或留空不改');
	if (desc)
		o.description = desc;
	var origLoad = o.load;
	o.load = function(section_id) {
		var v = origLoad.apply(this, arguments);
		this.placeholder = v ? _('已设置，留空不改') : _('请输入，或留空不改');
		return '';
	};
	var origWrite = o.write;
	o.write = function(section_id, value) {
		if (value == null || value === '')
			return;
		return origWrite.apply(this, arguments);
	};
	return o;
}

function addH3(s, id, title) {
	var o = s.option(form.DummyValue, id);
	o.rawhtml = true;
	o.cfgvalue = function() {
		return '<h3 style="margin:22px 0 8px;padding-bottom:6px;border-bottom:1px solid rgba(0,0,0,0.12);font-size:15px;">'
		+ esc(title) + '</h3>';
	};
	return o;
}

function showTextModal(title, text) {
	ui.showModal(title, [
		E('div', { 'style': 'padding:5px 0;' }, [
			E('div', { 'style': 'width:100%;overflow-x:auto;' }, [
				E('pre', {
					'id': 'lightcat_modal_text',
					'style': 'width:100%;min-height:180px;max-height:60vh;overflow:auto;background:#1e1e1e;color:#d4d4d4;font-family:monospace;font-size:12px;line-height:1.5;padding:10px 12px;border-radius:4px;box-sizing:border-box;white-space:pre-wrap;word-break:break-all;margin:0;'
				}, [ text || _('（暂无内容）') ])
			]),
			E('div', { 'class': 'right', 'style': 'margin-top:14px;' }, [
				E('button', {
					'class': 'btn cbi-button-apply',
					'click': ui.hideModal
				}, _('关闭'))
			])
		])
	]);
}

return view.extend({
	handleSaveApply: function(ev, mode) {
		return this.super('handleSaveApply', [ev, mode]).then(function() {
			return fs.exec(WATCHDOG_INIT, ['reload']).catch(function(err) {
				ui.addNotification(null,
					E('p', _('配置已保存，但刷新守护失败：') + (err.message || err)));
			});
		});
	},

	load: function() {
		return Promise.all([
			L.resolveDefault(fs.exec(CLI, ['--status']), { stdout: '', stderr: '', code: -1 }),
			L.resolveDefault(fs.exec(CLI, ['--show-live-qos-log']), { stdout: '', stderr: '', code: -1 }),
			L.resolveDefault(fs.exec(CLI, ['--show-qos-log']), { stdout: '', stderr: '', code: -1 }),
			L.resolveDefault(fs.read(UPDATE_CACHE), '')
		]);
	},

	render: function(data) {
		var m, s, o;
		var initStatus = parseJSON(data && data[0] && data[0].stdout) || {};
		var initLive = (data && data[1] && data[1].stdout) || '';
		var initQos = (data && data[2] && data[2].stdout) || '';

		m = new form.Map('lightcat_redial',
			_('重拨管家') + ' (' + PLUGIN_VERSION + ')',
			_('LightCat 重拨管家：一键重拨换 IP，解除运营商 UDP QoS 限速；支持定时重拨、UDP 连通性监测、Ntfy 推送与一键升级。'));

		s = m.section(form.NamedSection, 'config', 'lightcat_redial');
		s.anonymous = true;
		s.addremove = false;

		/* ---------- (a) 状态卡片区 ---------- */
		o = s.option(form.DummyValue, '_status');
		o.rawhtml = true;
		o.cfgvalue = function() {
			var st = initStatus || {};
			var has = !!(st.ip || st.status);
			var currentIP = (has && st.ip) ? esc(st.ip)
				: '<span style="color:#888;font-size:14px;font-weight:normal;">⏳ ' + _('查询中…') + '</span>';
			var connStatus = (has && st.status) ? formatConnStatus(st.status)
				: '<span style="color:#888;font-size:14px;font-weight:normal;">⏳ ' + _('查询中…') + '</span>';
			var triggerMode = (has && st.trigger) ? formatTriggerMode(st.trigger)
				: '<span style="color:#888;font-size:14px;font-weight:normal;">⏳ ' + _('查询中…') + '</span>';
			var wanName = st.wan ? esc(st.wan) : '—';
			var statusColor = (has && st.status) ? getConnStatusColor(connStatus) : '#ffc107';

			return '<div style="display:flex;flex-wrap:wrap;gap:12px;margin-bottom:8px;margin-top:5px;">'
				+ '<div style="flex:1 1 180px;background:rgba(0,0,0,0.03);border:1px solid rgba(0,0,0,0.08);border-radius:6px;padding:12px 14px;">'
				+ '<div style="font-size:12px;color:#888;">' + _('当前公网 IP') + '</div>'
				+ '<div id="lightcat_current_ip" style="font-size:18px;font-weight:600;color:#333;margin-top:2px;">' + currentIP + '</div>'
				+ '</div>'
				+ '<div style="flex:1 1 180px;background:rgba(0,0,0,0.03);border:1px solid rgba(0,0,0,0.08);border-radius:6px;padding:12px 14px;">'
				+ '<div style="font-size:12px;color:#888;">' + _('连接状态') + '</div>'
				+ '<div id="lightcat_conn_status" style="font-size:18px;font-weight:600;color:' + statusColor + ';margin-top:2px;">' + connStatus + '</div>'
				+ '</div>'
				+ '<div style="flex:1 1 180px;background:rgba(0,0,0,0.03);border:1px solid rgba(0,0,0,0.08);border-radius:6px;padding:12px 14px;">'
				+ '<div style="font-size:12px;color:#888;">' + _('当前拨号模式') + '</div>'
				+ '<div id="lightcat_trigger_mode" style="font-size:16px;font-weight:600;color:#333;margin-top:2px;">' + triggerMode + '</div>'
				+ '</div>'
				+ '<div style="flex:1 1 180px;background:rgba(0,0,0,0.03);border:1px solid rgba(0,0,0,0.08);border-radius:6px;padding:12px 14px;">'
				+ '<div style="font-size:12px;color:#888;">' + _('目标 WAN') + '</div>'
				+ '<div id="lightcat_wan_name" style="font-size:14px;font-weight:600;color:#333;word-break:break-all;margin-top:2px;">' + wanName + '</div>'
				+ '</div>'
				+ '</div>';
		};

		/* ---------- (b) 操作按钮行 ---------- */
		o = s.option(form.DummyValue, '_actions');
		o.rawhtml = true;
		o.cfgvalue = function() {
			return '<div style="display:flex;align-items:center;flex-wrap:wrap;gap:8px;margin-top:12px;margin-bottom:8px;">'
				+ '<button type="button" class="btn cbi-button-apply" id="btn_manual_redial" onclick="window.lightcatRedialNow()">'
				+ '⚡ ' + _('立即重拨换IP') + '</button>'
				+ '<button type="button" class="btn cbi-button-reset" id="btn_refresh_status" onclick="window.lightcatRefreshStatus(true)">'
				+ '🔄 ' + _('刷新状态') + '</button>'
				+ '<button type="button" class="btn cbi-button-action" onclick="window.lightcatShowLog()">'
				+ '📜 ' + _('查看日志') + '</button>'
				+ '<button type="button" class="btn cbi-button-neutral" id="btn_test_udp" onclick="window.lightcatTestUdp()">'
				+ '📡 ' + _('测试 UDP') + '</button>'
				+ '<button type="button" class="btn cbi-button-neutral" id="btn_test_ntfy" onclick="window.lightcatTestNtfy()">'
				+ '🔔 ' + _('测试 Ntfy') + '</button>'
				+ '<button type="button" class="btn cbi-button-neutral" id="btn_check_update" onclick="window.lightcatCheckUpdate(false)">'
				+ '🚀 ' + _('检查更新') + '</button>'
				+ '<span id="lightcat_update_tip" style="margin-left:5px;vertical-align:middle;display:inline-block;"></span>'
				+ '</div>';
		};

		/* ---------- (c) 配置表单：四块 h3 ---------- */
		addH3(s, '_h3_modem', _('光猫配置'));

		o = s.option(form.Flag, 'enabled', _('启用重拨管家'));
		o.default = '0';
		o.rmempty = false;
		o.description = _('总开关。关闭后定时重拨与 UDP 监测均不运行。');

		o = s.option(form.Value, 'router_url', _('光猫后台地址'));
		o.default = 'http://192.168.1.1';
		o.placeholder = 'http://192.168.1.1';
		o.rmempty = false;

		o = s.option(form.Value, 'username', _('登录用户名'));
		o.default = 'user';
		o.placeholder = 'user';
		o.rmempty = false;

		addSecretOption(s, 'password', _('登录密码'),
			_('光猫 Web 后台登录密码。已设置时留空表示不修改。'));

		o = s.option(form.Value, 'wan_name', _('目标 WAN 连接名称'));
		o.default = '2_INTERNET_R_VID_3961';
		o.placeholder = '2_INTERNET_R_VID_3961';
		o.description = _('光猫后台 WAN 配置中的连接标识。');
		o.rmempty = false;

		o = s.option(form.Value, 'pause_seconds', _('断开等待时间 (秒)'));
		o.datatype = 'uinteger';
		o.default = '3';
		o.placeholder = '3';
		o.description = _('切换为手动拨号后，等待光猫完全下线的暂停秒数，默认 3 秒。');
		o.rmempty = false;

		addH3(s, '_h3_cron', _('定时重拨'));

		o = s.option(form.Flag, 'cron_enabled', _('启用定时自动重拨'));
		o.default = '0';
		o.rmempty = false;
		o.description = _('开启后按 Cron 计划周期自动触发光猫重新拨号换 IP。');

		o = s.option(form.Value, 'cron_time', _('Cron 表达式'));
		o.default = '0 4 * * *';
		o.placeholder = '0 4 * * *';
		o.description = _('5 段 cron，默认每天凌晨 4 点。例如 <code>0 */6 * * *</code> 表示每 6 小时一次。');
		o.rmempty = false;

		addH3(s, '_h3_udp', _('监测重拨'));

		o = s.option(form.Flag, 'udp_watchdog_enabled', _('启用 UDP 连通性监测'));
		o.default = '0';
		o.rmempty = false;
		o.description = _('后台定期探测 UDP 目标；连续多轮全部不通时自动重拨换 IP。');

		o = s.option(form.Value, 'udp_check_interval', _('检测间隔 (秒)'));
		o.datatype = 'uinteger';
		o.default = '60';
		o.placeholder = '60';
		o.description = _('每隔多少秒执行一次 UDP 连通性检测，默认 60 秒。');
		o.rmempty = false;

		o = s.option(form.Value, 'udp_fail_threshold', _('连续失败重拨阈值'));
		o.datatype = 'uinteger';
		o.default = '2';
		o.placeholder = '2';
		o.description = _('连续多少次检测全部目标均不通时才触发重拨，默认 2 次。');
		o.rmempty = false;

		o = s.option(form.Value, 'udp_cooldown', _('重拨后冷却时间 (秒)'));
		o.datatype = 'uinteger';
		o.default = '180';
		o.placeholder = '180';
		o.description = _('重拨后暂停监测并冷却，待网络稳定后再恢复探测，默认 180 秒。');
		o.rmempty = false;

		o = s.option(form.Value, 'udp_targets', _('UDP 检测目标列表'));
		o.placeholder = '223.5.5.5:53,119.29.29.29:53';
		o.description = _('逗号分隔；留空用内置默认。格式 <code>IP/域名:端口</code>，例如 <code>223.5.5.5:53,stun.miwifi.com:3478</code>。');
		o.rmempty = true;

		addH3(s, '_h3_ntfy', _('消息推送'));

		o = s.option(form.Flag, 'ntfy_enabled', _('启用 Ntfy 通知'));
		o.default = '0';
		o.rmempty = false;
		o.description = _('发生重拨换 IP、QoS 阻断或失败时向 ntfy 推送实时通知。');

		o = s.option(form.Value, 'ntfy_server', _('Ntfy 服务器地址'));
		o.default = 'https://ntfy.sh';
		o.placeholder = 'https://ntfy.sh';
		o.rmempty = false;

		o = s.option(form.Value, 'ntfy_topic', _('Topic 主题名称'));
		o.placeholder = 'my_lightcat_alerts';
		o.description = _('ntfy 消息订阅主题，建议使用难以猜测的名称。');
		o.rmempty = true;

		addSecretOption(s, 'ntfy_token', _('访问令牌 Token'),
			_('主题开启权限保护或自建服务器需认证时填写 Bearer Token。已设置时留空表示不修改。'));

		o = s.option(form.Flag, 'ntfy_on_manual', _('手动重拨完成时通知'));
		o.default = '1';
		o.rmempty = false;

		o = s.option(form.Flag, 'ntfy_on_cron', _('定时自动重拨完成时通知'));
		o.default = '1';
		o.rmempty = false;

		o = s.option(form.Flag, 'ntfy_on_qos', _('UDP QoS 阻断触发换 IP 时通知'));
		o.default = '1';
		o.rmempty = false;

		o = s.option(form.Flag, 'ntfy_on_fail', _('重拨失败告警通知'));
		o.default = '1';
		o.rmempty = false;

		o = s.option(form.DummyValue, '_btn_test_ntfy_row');
		o.rawhtml = true;
		o.cfgvalue = function() {
			return '<div style="margin-top:8px;">'
				+ '<button type="button" class="btn cbi-button-action" id="btn_test_ntfy_inline" onclick="window.lightcatTestNtfy()">'
				+ '🔔 ' + _('发送测试通知') + '</button>'
				+ '<span id="lightcat_ntfy_tip" style="margin-left:10px;vertical-align:middle;font-size:13px;"></span>'
				+ '<div style="font-size:12px;color:#888;margin-top:6px;">'
				+ _('提示：刚修改了服务器或 Topic，请先「保存并应用」，再点测试。')
				+ '</div></div>';
		};

		/* ---------- (d) QoS 看板与历史 ---------- */
		addH3(s, '_h3_qos_board', _('QoS 看板'));

		o = s.option(form.DummyValue, '_live_qos');
		o.rawhtml = true;
		o.cfgvalue = function() {
			return '<div style="margin-top:5px;width:100%;overflow-x:auto;">'
				+ '<div style="font-size:12px;color:#888;margin-bottom:4px;">' + _('实时看板（最近一轮 UDP 探测）') + '</div>'
				+ '<textarea id="lightcat_live_qos_log" class="cbi-input-textarea" cols="100" wrap="off" '
				+ 'style="width:100%;min-width:80ch;height:220px;font-family:monospace;font-size:12px;background:#1e1e1e;color:#d4d4d4;line-height:1.45;box-sizing:border-box;white-space:pre;overflow-x:auto;resize:vertical;" '
				+ 'readonly="readonly" placeholder="' + _('暂无实时监测数据…') + '">'
				+ esc(initLive) + '</textarea>'
				+ '<div style="margin-top:8px;display:flex;align-items:center;flex-wrap:wrap;gap:8px;">'
				+ '<button type="button" class="btn cbi-button-action" id="btn_refresh_live_qos" onclick="window.lightcatRefreshLiveQos()">'
				+ '🔄 ' + _('刷新实时看板') + '</button>'
				+ '<button type="button" class="btn cbi-button-apply" id="btn_run_probe" onclick="window.lightcatRunProbe()">'
				+ '⚡ ' + _('立即探测一轮') + '</button>'
				+ '</div></div>';
		};

		o = s.option(form.DummyValue, '_qos_hist');
		o.rawhtml = true;
		o.cfgvalue = function() {
			return '<div style="margin-top:14px;width:100%;overflow-x:auto;">'
				+ '<div style="font-size:12px;color:#888;margin-bottom:4px;">' + _('QoS 触发历史') + '</div>'
				+ '<textarea id="lightcat_qos_log" class="cbi-input-textarea" cols="100" wrap="off" '
				+ 'style="width:100%;min-width:80ch;height:160px;font-family:monospace;font-size:12px;background:#f8f9fa;color:#333;line-height:1.4;box-sizing:border-box;white-space:pre;overflow-x:auto;resize:vertical;" '
				+ 'readonly="readonly" placeholder="' + _('暂无 UDP QoS 触发重拨记录…') + '">'
				+ esc(initQos) + '</textarea>'
				+ '<div style="margin-top:8px;display:flex;align-items:center;flex-wrap:wrap;gap:8px;">'
				+ '<button type="button" class="btn cbi-button-action" id="btn_refresh_qos_log" onclick="window.lightcatRefreshQosLog()">'
				+ '🔄 ' + _('刷新 QoS 日志') + '</button>'
				+ '<button type="button" class="btn cbi-button-reset" id="btn_clear_qos_log" onclick="window.lightcatClearQosLog()">'
				+ '🗑️ ' + _('清空 QoS 日志') + '</button>'
				+ '</div></div>';
		};

		/* ========== 交互脚本 ========== */

		window.lightcatRefreshStatus = function(isManualClick) {
			var btn = document.getElementById('btn_refresh_status');
			var ipEl = document.getElementById('lightcat_current_ip');
			var statusEl = document.getElementById('lightcat_conn_status');
			var triggerEl = document.getElementById('lightcat_trigger_mode');

			if (isManualClick) {
				if (btn) {
					btn.disabled = true;
					btn.innerText = '⏳ ' + _('正在刷新…');
				}
				if (ipEl)
					ipEl.innerHTML = '<span style="color:#888;font-size:14px;font-weight:normal;">⏳ ' + _('正在读取…') + '</span>';
				if (statusEl)
					statusEl.innerHTML = '<span style="color:#888;font-size:14px;font-weight:normal;">⏳ ' + _('正在检测…') + '</span>';
				if (triggerEl)
					triggerEl.innerHTML = '<span style="color:#888;font-size:14px;font-weight:normal;">⏳ ' + _('正在查询…') + '</span>';
			}

			function restoreBtn(ok) {
				if (!isManualClick || !btn) return;
				btn.disabled = false;
				if (ok) {
					btn.innerText = '✅ ' + _('已刷新');
					setTimeout(function() {
						btn.innerText = '🔄 ' + _('刷新状态');
					}, 700);
				} else {
					btn.innerText = '❌ ' + _('刷新失败');
					setTimeout(function() {
						btn.innerText = '🔄 ' + _('刷新状态');
					}, 1000);
				}
			}

			fs.exec(CLI, ['--status']).then(function(res) {
				try {
					var raw = (res && res.stdout) ? res.stdout : res;
					var dataObj = JSON.parse(raw || '{}');
					var dispStatus = formatConnStatus(dataObj.status);
					var dispTrigger = formatTriggerMode(dataObj.trigger);
					if (ipEl) ipEl.innerText = dataObj.ip || _('未知');
					if (statusEl) {
						statusEl.innerText = dispStatus;
						statusEl.style.color = getConnStatusColor(dispStatus);
					}
					if (triggerEl) triggerEl.innerText = dispTrigger;
					restoreBtn(true);
				} catch (e) {
					restoreBtn(false);
				}
			}).catch(function() {
				restoreBtn(false);
			});
		};

		window.lightcatShowLog = function() {
			ui.showModal(_('重拨管家运行日志'), [
				E('div', { 'style': 'padding:5px 0;' }, [
					E('div', { 'style': 'margin-bottom:8px;color:#666;' }, '📜 ' + _('最近日志输出（') + LOG_FILE + '）'),
					E('textarea', {
						'id': 'lightcat_modal_log',
						'class': 'cbi-input-textarea',
						'readonly': 'readonly',
						'cols': '100',
						'wrap': 'off',
						'style': 'width:100%;min-width:80ch;height:320px;background:#1e1e1e;color:#d4d4d4;font-family:monospace;font-size:12px;line-height:1.5;padding:8px 10px;border-radius:4px;box-sizing:border-box;white-space:pre;overflow-x:auto;resize:vertical;',
						'placeholder': _('暂无执行日志…')
					}),
					E('div', { 'class': 'right', 'style': 'margin-top:14px;' }, [
						E('button', {
							'class': 'btn cbi-button-reset',
							'style': 'margin-right:8px;',
							'click': function() {
								if (!confirm(_('确定清空当前日志吗？'))) return;
								fs.write(LOG_FILE, '\n').then(function() {
									var box = document.getElementById('lightcat_modal_log');
									if (box) box.value = '';
								}).catch(function(err) {
									ui.addNotification(null, E('p', _('清空日志失败：') + (err.message || err)));
								});
							}
						}, '🗑️ ' + _('清空日志')),
						E('button', {
							'class': 'btn cbi-button-apply',
							'click': ui.hideModal
						}, _('关闭'))
					])
				])
			]);

			fs.read(LOG_FILE).then(function(txt) {
				var box = document.getElementById('lightcat_modal_log');
				if (box) {
					box.value = txt || '';
					box.scrollTop = box.scrollHeight;
				}
			}).catch(function(err) {
				var box = document.getElementById('lightcat_modal_log');
				if (box) box.value = _('读取日志失败：') + (err.message || err);
			});
		};

		window.lightcatRedialNow = function() {
			if (!confirm(_('当前公网 IP 会断开约 20 秒，确定立即重拨换 IP 吗？'))) return;

			var btn = document.getElementById('btn_manual_redial');
			if (btn) {
				btn.disabled = true;
				btn.innerText = '⏳ ' + _('正在重拨中…');
			}

			ui.showModal(_('正在重拨换 IP'), [
				E('div', { 'style': 'text-align:center;padding:22px 15px;' }, [
					E('div', { 'style': 'font-size:34px;margin-bottom:10px;' }, '⏳'),
					E('p', { 'style': 'font-size:15px;font-weight:600;' }, _('正在执行前台重拨，请稍候…')),
					E('p', { 'style': 'font-size:12px;color:#888;margin-top:6px;' },
						_('期间宽带会短暂中断，完成后自动展示结果。'))
				])
			]);

			function restoreRedialBtn() {
				if (btn) {
					btn.disabled = false;
					btn.innerText = '⚡ ' + _('立即重拨换IP');
				}
			}

			fs.exec(CLI, ['--start', '--fg']).then(function(res) {
				restoreRedialBtn();
				var raw = (res && res.stdout) ? String(res.stdout).trim() : '';
				var out = parseJSON(raw);
				if (out && out.success) {
					ui.showModal(_('重拨成功'), [
						E('div', { 'style': 'padding:15px 5px;' }, [
							E('p', { 'style': 'color:#28a745;font-weight:600;font-size:15px;' },
								'🎉 ' + _('重拨换 IP 成功！')),
							E('p', { 'style': 'margin-top:8px;font-size:13px;' },
								_('原 IP：') + (out.old_ip || '—') + ' → ' + _('新 IP：') + (out.new_ip || '—')),
							E('p', { 'style': 'margin-top:4px;font-size:12px;color:#666;' },
								_('耗时：') + (out.elapsed_sec != null ? out.elapsed_sec + 's' : '—')),
							E('div', { 'class': 'right', 'style': 'margin-top:15px;' }, [
								E('button', {
									'class': 'btn cbi-button-apply',
									'click': function() {
										ui.hideModal();
										window.lightcatRefreshStatus(false);
									}
								}, _('关闭'))
							])
						])
					]);
				} else {
					var errMsg = (out && (out.error || out.fail_reason)) || raw || _('未知错误');
					ui.showModal(_('重拨未成功'), [
						E('div', { 'style': 'padding:15px 5px;' }, [
							E('p', { 'style': 'color:#dc3545;font-weight:600;font-size:14px;' }, '❌ ' + errMsg),
							E('div', { 'class': 'right', 'style': 'margin-top:15px;' }, [
								E('button', {
									'class': 'btn',
									'click': function() {
										ui.hideModal();
										window.lightcatShowLog();
									}
								}, _('查看日志')),
								' ',
								E('button', { 'class': 'btn cbi-button-apply', 'click': ui.hideModal }, _('关闭'))
							])
						])
					]);
				}
			}).catch(function(err) {
				restoreRedialBtn();
				ui.showModal(_('重拨执行异常'), [
					E('div', { 'style': 'padding:15px 5px;' }, [
						E('p', { 'style': 'color:#dc3545;font-size:14px;' }, '❌ ' + (err.message || err)),
						E('div', { 'class': 'right', 'style': 'margin-top:15px;' }, [
							E('button', { 'class': 'btn', 'click': ui.hideModal }, _('关闭'))
						])
					])
				]);
			});
		};

		window.lightcatTestUdp = function() {
			var btn = document.getElementById('btn_test_udp');
			if (btn) {
				btn.disabled = true;
				btn.innerText = '⏳ ' + _('测试中…');
			}
			ui.showModal(_('正在测试 UDP 连通性'), [
				E('div', { 'style': 'text-align:center;padding:22px 15px;' }, [
					E('div', { 'style': 'font-size:34px;margin-bottom:10px;' }, '📡'),
					E('p', { 'style': 'font-size:15px;font-weight:600;' },
						_('正在向配置的目标节点发送双向 UDP 探测包…'))
				])
			]);

			fs.exec(CLI, ['--test-udp']).then(function(res) {
				if (btn) {
					btn.disabled = false;
					btn.innerText = '📡 ' + _('测试 UDP');
				}
				var raw = (res && res.stdout) ? String(res.stdout) : '';
				var dataObj = parseJSON(raw) || {};
				var body = dataObj.text || raw || _('（无输出）');
				showTextModal(_('UDP 连通性测试结果'), body);
			}).catch(function(err) {
				if (btn) {
					btn.disabled = false;
					btn.innerText = '📡 ' + _('测试 UDP');
				}
				ui.showModal(_('测试发生异常'), [
					E('div', { 'style': 'padding:15px 5px;' }, [
						E('p', { 'style': 'color:#dc3545;font-size:14px;' }, '❌ ' + (err.message || err)),
						E('div', { 'class': 'right', 'style': 'margin-top:15px;' }, [
							E('button', { 'class': 'btn', 'click': ui.hideModal }, _('关闭'))
						])
					])
				]);
			});
		};

		window.lightcatTestNtfy = function() {
			if (window._lightcatTestingNtfy) return;
			window._lightcatTestingNtfy = true;

			var btn = document.getElementById('btn_test_ntfy') || document.getElementById('btn_test_ntfy_inline');
			var tip = document.getElementById('lightcat_ntfy_tip');
			if (btn) {
				btn.disabled = true;
				btn.innerText = '⏳ ' + _('正在发送测试通知…');
			}
			if (tip) tip.innerHTML = '';

			function restoreNtfyBtn() {
				window._lightcatTestingNtfy = false;
				if (btn) {
					btn.disabled = false;
					btn.innerText = '🔔 ' + _('测试 Ntfy');
				}
			}

			fs.exec(CLI, ['--test-ntfy']).then(function(res) {
				restoreNtfyBtn();
				var raw = (res && res.stdout) ? String(res.stdout).trim() : '';
				var info = parseJSON(raw) || {};
				if (info.ok) {
					var msg = info.message || _('测试通知已发送，请检查您的设备！');
					if (tip) tip.innerHTML = '<span style="color:#2da44e;font-weight:600;">✅ ' + esc(msg) + '</span>';
					else ui.addNotification(null, E('p', msg));
				} else {
					var err = info.error || info.message || _('未知错误');
					if (tip) tip.innerHTML = '<span style="color:#ff4d4f;font-weight:600;">❌ ' + esc(err) + '</span>';
					else ui.addNotification(null, E('p', _('发送失败：') + err));
				}
			}).catch(function(err) {
				restoreNtfyBtn();
				var em = err.message || err;
				if (tip) tip.innerHTML = '<span style="color:#ff4d4f;">❌ ' + esc(em) + '</span>';
				else ui.addNotification(null, E('p', _('请求出错：') + em));
			});
		};

		window.lightcatRefreshLiveQos = function() {
			var box = document.getElementById('lightcat_live_qos_log');
			var btn = document.getElementById('btn_refresh_live_qos');
			if (btn) {
				btn.disabled = true;
				btn.innerText = '⏳ ' + _('读取中…');
			}
			fs.exec(CLI, ['--show-live-qos-log']).then(function(res) {
				var txt = (res && res.stdout) ? String(res.stdout) : '';
				if (box) box.value = txt;
				if (btn) {
					btn.innerText = '✅ ' + _('已刷新');
					setTimeout(function() {
						btn.disabled = false;
						btn.innerText = '🔄 ' + _('刷新实时看板');
					}, 800);
				}
			}).catch(function(err) {
				if (btn) {
					btn.disabled = false;
					btn.innerText = '🔄 ' + _('刷新实时看板');
				}
				ui.addNotification(null, E('p', _('读取实时看板失败：') + (err.message || err)));
			});
		};

		window.lightcatRunProbe = function() {
			if (window._lightcatProbing) return;
			window._lightcatProbing = true;

			var btn = document.getElementById('btn_run_probe');
			var box = document.getElementById('lightcat_live_qos_log');
			if (btn) {
				btn.disabled = true;
				btn.innerText = '⏳ ' + _('正在探测…');
			}

			fs.exec(CLI, ['--test-udp']).then(function(res) {
				window._lightcatProbing = false;
				if (btn) {
					btn.innerText = '✅ ' + _('探测完成');
					setTimeout(function() {
						btn.disabled = false;
						btn.innerText = '⚡ ' + _('立即探测一轮');
					}, 1200);
				}
				var raw = (res && res.stdout) ? String(res.stdout) : '';
				var dataObj = parseJSON(raw) || {};
				if (box && dataObj.text) {
					box.value = dataObj.text;
				} else {
					fs.exec(CLI, ['--show-live-qos-log']).then(function(sRes) {
						if (box) box.value = (sRes && sRes.stdout) ? String(sRes.stdout) : (raw || '');
					}).catch(function() {
						if (box && raw) box.value = raw;
					});
				}
			}).catch(function(err) {
				window._lightcatProbing = false;
				if (btn) {
					btn.disabled = false;
					btn.innerText = '⚡ ' + _('立即探测一轮');
				}
				if (box) box.value = '❌ ' + _('探测执行失败：') + (err.message || err);
			});
		};

		window.lightcatRefreshQosLog = function() {
			var box = document.getElementById('lightcat_qos_log');
			var btn = document.getElementById('btn_refresh_qos_log');
			if (btn) {
				btn.disabled = true;
				btn.innerText = '⏳ ' + _('读取中…');
			}
			fs.exec(CLI, ['--show-qos-log']).then(function(res) {
				var txt = (res && typeof res.stdout === 'string') ? res.stdout : '';
				if (box) {
					box.value = txt;
					box.scrollTop = box.scrollHeight;
				}
				if (btn) {
					btn.innerText = '✅ ' + _('已刷新');
					setTimeout(function() {
						btn.disabled = false;
						btn.innerText = '🔄 ' + _('刷新 QoS 日志');
					}, 800);
				}
			}).catch(function(err) {
				if (btn) {
					btn.disabled = false;
					btn.innerText = '🔄 ' + _('刷新 QoS 日志');
				}
				ui.addNotification(null, E('p', _('读取 QoS 日志失败：') + (err.message || err)));
			});
		};

		window.lightcatClearQosLog = function() {
			if (!confirm(_('确定要清空 UDP QoS 触发重拨历史日志吗？'))) return;
			fs.exec(CLI, ['--clear-qos-log']).then(function() {
				var box = document.getElementById('lightcat_qos_log');
				if (box) box.value = '';
				ui.addNotification(null, E('p', _('QoS 日志已清空')));
			}).catch(function(err) {
				ui.addNotification(null, E('p', _('清空 QoS 日志失败：') + (err.message || err)));
			});
		};

		/* ---------- (e) 升级提示 ---------- */
		window.lightcatCheckUpdate = function(isAuto) {
			var btn = document.getElementById('btn_check_update');
			var tip = document.getElementById('lightcat_update_tip');
			if (!isAuto) {
				if (tip) tip.innerHTML = '';
				if (btn) {
					btn.disabled = true;
					btn.innerText = '⏳ ' + _('正在检查最新版本…');
				}
			}

			var checkPromise;
			if (isAuto) {
				/* 静默自动检查：优先读本地缓存，否则现查 */
				checkPromise = L.resolveDefault(fs.read(UPDATE_CACHE), '').then(function(raw) {
					var cached = parseJSON(raw);
					if (cached && (cached.current || cached.latest || cached.has_update != null))
						return { stdout: raw };
					return fs.exec(CLI, ['--check-update']);
				});
			} else {
				checkPromise = fs.exec(CLI, ['--check-update']);
			}

			checkPromise.then(function(res) {
				if (!isAuto && btn) {
					btn.disabled = false;
					btn.innerText = '🚀 ' + _('检查更新');
				}
				var raw = (res && res.stdout) ? String(res.stdout).trim() : '';
				var info = parseJSON(raw);
				if (info === null) {
					if (!isAuto) {
						if (tip) tip.innerHTML = '<span style="color:#ff4d4f;font-size:12px;">❌ ' + _('解析更新信息失败') + '</span>';
						else ui.addNotification(null, E('p', _('解析更新信息失败：') + raw));
					}
					return;
				}
				if (info.error && info.has_update == null) {
					if (!isAuto) {
						var em = info.error || _('检查更新失败');
						if (tip) tip.innerHTML = '<span style="color:#ff4d4f;font-size:12px;">❌ ' + esc(em) + '</span>';
						else ui.addNotification(null, E('p', _('检查更新失败：') + em));
					}
					return;
				}
				if (!info.has_update) {
					if (!isAuto && tip) {
						tip.innerHTML = '<span style="color:#2da44e;font-size:13px;font-weight:600;">✅ ' + _('已经是最新版') + '</span>';
					}
					return;
				}

				if (tip) {
					tip.innerHTML = '<span style="color:#1890ff;font-size:12px;font-weight:600;">✨ '
						+ _('发现新版本') + ' ' + esc(info.latest || '') + '</span>';
				}

				/* 已有弹窗时不强行覆盖 */
				if (document.getElementById('lightcat_modal_log')) return;

				var notesContent = info.notes ? [
					E('div', { 'style': 'font-size:12px;color:#888;margin-top:10px;margin-bottom:4px;' }, _('更新说明:')),
					E('pre', {
						'style': 'background:#f7f7f7;border:1px solid #e8e8e8;padding:8px 12px;border-radius:4px;max-height:160px;overflow-y:auto;white-space:pre-wrap;font-family:monospace;font-size:12px;'
					}, [ String(info.notes) ])
				] : [];

				ui.showModal(_('发现新版本可用'), [
					E('div', { 'style': 'padding:5px 0;' }, [
						E('p', { 'style': 'font-size:15px;font-weight:600;margin-bottom:8px;' }, [
							_('最新版本: '),
							E('span', { 'style': 'color:#1890ff;' }, [ String(info.latest || '') ]),
							' (' + _('当前版本: ') + String(info.current || PLUGIN_VERSION) + ')'
						]),
						E('div', {}, notesContent),
						(info.release_url ? E('p', { 'style': 'font-size:12px;margin-top:8px;' }, [
							_('发布页: '),
							E('a', { 'href': info.release_url, 'target': '_blank', 'rel': 'noopener noreferrer' }, [ info.release_url ])
						]) : []),
						E('p', { 'style': 'color:#666;font-size:12px;margin-top:10px;' },
							_('点击一键升级后，路由器将自动下载并覆盖安装最新版本（含备份与校验）。')),
						E('div', { 'class': 'right', 'style': 'margin-top:15px;' }, [
							E('button', {
								'class': 'btn cbi-button-reset',
								'click': ui.hideModal
							}, _('稍后再说')),
							' ',
							E('button', {
								'class': 'btn cbi-button-apply',
								'click': function() {
									ui.hideModal();
									window.lightcatDoUpdate(info.latest);
								}
							}, '🚀 ' + _('立即一键升级'))
						])
					])
				]);
			}).catch(function(err) {
				if (!isAuto) {
					if (btn) {
						btn.disabled = false;
						btn.innerText = '🚀 ' + _('检查更新');
					}
					var em = err.message || err;
					if (tip) tip.innerHTML = '<span style="color:#ff4d4f;font-size:12px;">❌ ' + _('检查失败: ') + esc(em) + '</span>';
					else ui.addNotification(null, E('p', _('请求检查更新出错：') + em));
				}
			});
		};

		window.lightcatDoUpdate = function(newVersion) {
			ui.showModal(_('正在升级'), [
				E('div', { 'style': 'text-align:center;padding:25px 15px;' }, [
					E('div', { 'style': 'font-size:36px;margin-bottom:12px;' }, '⏳'),
					E('p', { 'style': 'font-size:16px;font-weight:600;' },
						_('正在下载并安装最新版本') + (newVersion ? ' ' + newVersion : '') + ' ...'),
					E('p', { 'style': 'font-size:12px;color:#888;margin-top:6px;' },
						_('含备份、校验与失败回滚，请耐心等候…'))
				])
			]);

			fs.exec(CLI, ['--update']).then(function(res) {
				var raw = (res && res.stdout) ? String(res.stdout).trim() : '';
				var ret = parseJSON(raw) || { ok: false, error: raw };
				if (ret.ok) {
					ui.showModal(_('升级成功'), [
						E('div', { 'style': 'padding:15px 5px;' }, [
							E('div', { 'style': 'text-align:center;font-size:36px;margin-bottom:10px;' }, '🎉'),
							E('p', { 'style': 'color:#28a745;font-weight:600;font-size:15px;text-align:center;' },
								ret.message || _('已成功升级到最新版本！')),
							E('p', { 'style': 'margin-top:10px;font-size:13px;color:#666;text-align:center;' },
								_('请重启路由器或相关服务后生效。')),
							E('div', { 'class': 'right', 'style': 'margin-top:15px;' }, [
								E('button', {
									'class': 'btn cbi-button-apply',
									'click': function() {
										ui.hideModal();
										location.reload();
									}
								}, _('刷新页面'))
							])
						])
					]);
				} else {
					ui.showModal(_('升级失败'), [
						E('div', { 'style': 'padding:15px 5px;' }, [
							E('p', { 'style': 'color:#dc3545;font-weight:600;font-size:14px;' },
								'❌ ' + (ret.error || ret.message || _('升级过程中发生错误'))),
							E('div', { 'class': 'right', 'style': 'margin-top:15px;' }, [
								E('button', { 'class': 'btn', 'click': ui.hideModal }, _('关闭'))
							])
						])
					]);
				}
			}).catch(function(err) {
				ui.showModal(_('升级发生异常'), [
					E('div', { 'style': 'padding:15px 5px;' }, [
						E('p', { 'style': 'color:#dc3545;font-size:14px;' }, '❌ ' + (err.message || err)),
						E('div', { 'class': 'right', 'style': 'margin-top:15px;' }, [
							E('button', { 'class': 'btn', 'click': ui.hideModal }, _('关闭'))
						])
					])
				]);
			});
		};

		/* 页面加载后自动刷新状态一次 */
		setTimeout(function() {
			window.lightcatRefreshStatus(false);
		}, 150);

		/* 页面加载后静默自动检查一次更新（读缓存优先） */
		setTimeout(function() {
			window.lightcatCheckUpdate(true);
		}, 3500);

		/* 周期性静默刷新实时看板 */
		setInterval(function() {
			var liveBox = document.getElementById('lightcat_live_qos_log');
			if (!liveBox || liveBox.offsetParent === null) return;
			if (liveBox.matches && liveBox.matches(':focus')) return;
			fs.exec(CLI, ['--show-live-qos-log']).then(function(res) {
				var txt = (res && res.stdout) ? String(res.stdout) : '';
				if (liveBox && txt && liveBox.value !== txt)
					liveBox.value = txt;
			}).catch(function() {});
		}, 8000);

		return m.render();
	}
});
