package main

import (
	_ "embed"
	"encoding/json"
	"html"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// 打包时从 Info.plist 注入，直接从源码启动则显示开发版。
var buildVersion = "dev"

//go:embed panel.html
var panel string

//go:embed panel.css
var panelStyle string

//go:embed layout.js
var geometry string

//go:embed panel.js
var panelScript string

//go:embed mark.svg
var mark string

// 从内存加载单个页面，设置界面不需要 HTTP 服务或外部资源。
func panelHTML() string {
	var dir string
	if runtime.GOOS == "windows" {
		if exe, err := os.Executable(); err == nil {
			dir = filepath.Dir(exe)
		}
	}
	return renderPanel(buildVersion, dir)
}

// 目录仅在本机帮助页显示，不写入配对信息，也不随布局发给其他电脑。
func renderPanel(version, dir string) string {
	data, _ := json.Marshal(catalogs)
	return strings.NewReplacer(
		"/*LANGUAGES*/", string(data), "/*STYLE*/", panelStyle, "/*GEOMETRY*/", geometry,
		"/*PANEL*/", panelScript, "<!--MARK-->", mark,
		"<!--VERSION-->", html.EscapeString(version), "<!--INSTALL_DIR-->", html.EscapeString(dir),
	).Replace(panel)
}
