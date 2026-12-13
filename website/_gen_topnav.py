#!/usr/bin/env python3
"""给 website/*.html 生成统一顶栏（面板模块 + 演示区），按页面标 active。

用法：python3 website/_gen_topnav.py
"""
import re, pathlib

WEB = pathlib.Path(__file__).parent

# 面板模块（对齐真实面板 topnav，带图标）
PANEL = [
    ("devices.html",   "list",      "设备列表"),
    ("inventory.html", "clipboard", "清单"),
    ("alerts.html",    "bell",      "告警（3）"),
    ("presets.html",   "zap",       "预设"),
    ("firmware.html",  "package",   "固件"),
    ("settings.html",  "sliders",   "设置"),
]
# 演示站特有页（帮助放工具区，不进这里）
DEMO = [
    ("device.html",   "设备详情"),
    ("redial.html",   "重拨管家"),
    ("openwrt.html",  "安装向导"),
]

ICONS = {
    "list":      '<line x1="8" y1="6" x2="21" y2="6"/><line x1="8" y1="12" x2="21" y2="12"/><line x1="8" y1="18" x2="21" y2="18"/><line x1="3" y1="6" x2="3.01" y2="6"/><line x1="3" y1="12" x2="3.01" y2="12"/><line x1="3" y1="18" x2="3.01" y2="18"/>',
    "clipboard": '<path d="M16 4h2a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h2"/><rect x="8" y="2" width="8" height="4" rx="1"/>',
    "bell":      '<path d="M18 8A6 6 0 0 0 6 8c0 7-3 9-3 9h18s-3-2-3-9"/><path d="M13.73 21a2 2 0 0 1-3.46 0"/>',
    "zap":       '<polygon points="13 2 3 14 12 14 11 22 21 10 12 10 13 2"/>',
    "package":   '<path d="M21 16V8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73l7 4a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16z"/><polyline points="3.27 6.96 12 12.01 20.73 6.96"/><line x1="12" y1="22.08" x2="12" y2="12"/>',
    "sliders":   '<line x1="4" y1="21" x2="4" y2="14"/><line x1="4" y1="10" x2="4" y2="3"/><line x1="12" y1="21" x2="12" y2="12"/><line x1="12" y1="8" x2="12" y2="3"/><line x1="20" y1="21" x2="20" y2="16"/><line x1="20" y1="12" x2="20" y2="3"/><line x1="1" y1="14" x2="7" y2="14"/><line x1="9" y1="8" x2="15" y2="8"/><line x1="17" y1="16" x2="23" y2="16"/>',
    "info":      '<circle cx="12" cy="12" r="10"/><line x1="12" y1="16" x2="12" y2="12"/><line x1="12" y1="8" x2="12.01" y2="8"/>',
}

ICON_SVG = ('<svg class="icon" aria-hidden="true" focusable="false" viewBox="0 0 24 24" '
            'fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" '
            'stroke-linejoin="round">{body}</svg>')

def icon(name):
    return ICON_SVG.format(body=ICONS.get(name, ""))

def build_header(active: str) -> str:
    parts = ['<header class="top">',
             '  <h1><a href="index.html">LightCat 光猫管家<span class="ver" title="当前版本">v1.9.0</span></a></h1>',
             '  <nav class="nav">']
    for href, ico, label in PANEL:
        cls = "ghost active" if href == active else "ghost"
        parts.append(f'    <a class="{cls}" href="{href}">{icon(ico)}{label}</a>')
    parts.append('  </nav>')
    parts.append('  <div class="spacer"></div>')
    for href, label in DEMO:
        cls = "ghost active" if href == active else "ghost"
        parts.append(f'  <a class="{cls}" href="{href}">{label}</a>')
    parts += [
        '  <button id="theme-toggle" class="ghost" type="button" title="切换日间 / 夜间模式">主题</button>',
        '  <a class="ghost" href="help.html">' + icon("info") + '帮助</a>',
        '  <a class="ghost" href="#" title="演示站暂不支持切换语言">EN</a>',
        '</header>',
    ]
    return "\n".join(parts)

for f in sorted(WEB.glob("*.html")):
    if f.name.startswith("_"):
        continue
    html = f.read_text(encoding="utf-8")
    # 页面 → active 的映射
    active = {
        "index.html": "", "devices.html": "devices.html", "device.html": "device.html",
        "inventory.html": "inventory.html", "alerts.html": "alerts.html",
        "presets.html": "presets.html", "firmware.html": "firmware.html",
        "settings.html": "settings.html", "redial.html": "redial.html",
        "openwrt.html": "openwrt.html", "help.html": "help.html",
    }.get(f.name, "")
    new_header = build_header(active)
    # 替换整个 <header class="top">…</header>
    html2, n = re.subn(r'<header class="top">.*?</header>', new_header, html, count=1, flags=re.S)
    if n != 1:
        print(f"⚠ {f.name}: 未找到 header 块")
        continue
    f.write_text(html2, encoding="utf-8")
    print(f"✓ {f.name} (active={active or 'none'})")
