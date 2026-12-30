package main

import (
	_ "embed"
	"encoding/json"
	"strings"
)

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
	data, _ := json.Marshal(catalogs)
	return strings.NewReplacer("/*LANGUAGES*/", string(data), "/*STYLE*/", panelStyle, "/*GEOMETRY*/", geometry, "/*PANEL*/", panelScript, "<!--MARK-->", mark).Replace(panel)
}
