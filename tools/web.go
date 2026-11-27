package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

type WebTool struct {
	Files *FileTool
}

func (w *WebTool) Name() string {
	return "web_generator"
}

func (w *WebTool) Description() string {
	return "将网页 HTML、CSS、JavaScript 保存为完整网页，可指定输出文件名"
}

func (w *WebTool) Parameters() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"html": map[string]interface{}{
				"type":        "string",
				"description": "完整 HTML 页面",
			},
			"css": map[string]interface{}{
				"type":        "string",
				"description": "网页 CSS 样式",
			},
			"js": map[string]interface{}{
				"type":        "string",
				"description": "网页 JavaScript 代码",
			},
			"html_file": map[string]interface{}{
				"type":        "string",
				"description": "HTML 文件名，默认 index.html；例如 personal-intro.html",
			},
			"css_file": map[string]interface{}{
				"type":        "string",
				"description": "CSS 文件名，默认 style.css；例如 intro.css",
			},
			"js_file": map[string]interface{}{
				"type":        "string",
				"description": "JS 文件名，默认 script.js；例如 intro.js",
			},
		},
		"required": []string{"html", "css", "js"},
	}
}

func (w *WebTool) Execute(
	ctx context.Context,
	args json.RawMessage,
) (string, error) {

	var input struct {
		HTML     string `json:"html"`
		CSS      string `json:"css"`
		JS       string `json:"js"`
		HTMLFile string `json:"html_file"`
		CSSFile  string `json:"css_file"`
		JSFile   string `json:"js_file"`
	}

	if err := json.Unmarshal(args, &input); err != nil {
		return "", err
	}

	if strings.Contains(input.HTML, "<html") == false {
		return "", fmt.Errorf("HTML 内容不完整")
	}

	htmlFile, cssFile, jsFile, err := normalizeWebFiles(
		input.HTMLFile,
		input.CSSFile,
		input.JSFile,
	)
	if err != nil {
		return "", err
	}

	files := map[string]string{
		htmlFile: ensureAssets(input.HTML, cssFile, jsFile),
		cssFile:  input.CSS,
		jsFile:   input.JS,
	}

	for name, content := range files {
		result, err := w.Files.Execute(ctx, mustJSON(map[string]string{
			"action":   "write",
			"filename": name,
			"content":  content,
		}))

		if err != nil {
			return result, err
		}
	}

	return fmt.Sprintf(
		"网页生成成功，已保存 %s、%s、%s",
		htmlFile, cssFile, jsFile,
	), nil
}

// normalizeWebFiles 补全默认文件名并校验文件名安全性。
// 为避免 CSS/JS 相对路径歧义，只允许单层文件名，不允许带目录。
func normalizeWebFiles(htmlFile, cssFile, jsFile string) (string, string, string, error) {
	pick := func(value, fallback string) string {
		value = strings.TrimSpace(value)
		if value == "" {
			return fallback
		}
		return value
	}

	htmlFile = pick(htmlFile, "index.html")
	cssFile = pick(cssFile, "style.css")
	jsFile = pick(jsFile, "script.js")

	for _, name := range []string{htmlFile, cssFile, jsFile} {
		if strings.ContainsAny(name, `/\:`) || name == "." || name == ".." {
			return "", "", "", fmt.Errorf("文件名不能包含路径分隔符: %s", name)
		}
	}

	if !strings.HasSuffix(strings.ToLower(htmlFile), ".html") {
		htmlFile += ".html"
	}
	if !strings.HasSuffix(strings.ToLower(cssFile), ".css") {
		cssFile += ".css"
	}
	if !strings.HasSuffix(strings.ToLower(jsFile), ".js") {
		jsFile += ".js"
	}

	return htmlFile, cssFile, jsFile, nil
}

// ensureAssets 确保 HTML 引用了同目录下指定的 CSS 和 JS 文件。
func ensureAssets(html, cssFile, jsFile string) string {
	lower := strings.ToLower(html)

	// 模型可能仍按默认文件名写引用，先替换成自定义文件名。
	if cssFile != "style.css" {
		html = strings.ReplaceAll(html, `"style.css"`, `"`+cssFile+`"`)
		html = strings.ReplaceAll(html, `'style.css'`, `'`+cssFile+`'`)
		lower = strings.ToLower(html)
	}
	if jsFile != "script.js" {
		html = strings.ReplaceAll(html, `"script.js"`, `"`+jsFile+`"`)
		html = strings.ReplaceAll(html, `'script.js'`, `'`+jsFile+`'`)
		lower = strings.ToLower(html)
	}

	if !strings.Contains(lower, strings.ToLower(cssFile)) {
		link := `    <link rel="stylesheet" href="` + cssFile + `">` + "\n"

		if idx := strings.LastIndex(lower, "</head>"); idx >= 0 {
			html = html[:idx] + link + html[idx:]
		} else {
			html = strings.Replace(html, "<body>", "<body>\n"+link, 1)
		}
	}

	if !strings.Contains(lower, strings.ToLower(jsFile)) {
		script := `    <script src="` + jsFile + `"></script>` + "\n"

		// 链接可能已插入，需重新计算位置
		lower = strings.ToLower(html)

		if idx := strings.LastIndex(lower, "</body>"); idx >= 0 {
			html = html[:idx] + script + html[idx:]
		} else {
			html += "\n" + script
		}
	}

	return html
}

// mustJSON 将接口转换为 JSON 字符串。
// 用于在工具执行时将参数转换为 JSON 格式，确保模型 API 接口要求。
func mustJSON(v interface{}) json.RawMessage {
	data, _ := json.Marshal(v)
	return data
}
