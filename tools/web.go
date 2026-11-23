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
	return "将网页 HTML、CSS、JavaScript 保存为完整网页"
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
		},
		"required": []string{"html", "css", "js"},
	}
}

func (w *WebTool) Execute(
	ctx context.Context,
	args json.RawMessage,
) (string, error) {

	var input struct {
		HTML string `json:"html"`
		CSS  string `json:"css"`
		JS   string `json:"js"`
	}

	if err := json.Unmarshal(args, &input); err != nil {
		return "", err
	}

	if strings.Contains(input.HTML, "<html") == false {
		return "", fmt.Errorf("HTML 内容不完整")
	}

	files := map[string]string{
		"index.html": ensureAssets(input.HTML),
		"style.css":  input.CSS,
		"script.js":  input.JS,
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

	return "网页生成成功，已保存 index.html、style.css、script.js", nil
}

// ensureAssets 确保 HTML 引用了同目录下的 style.css 和 script.js
func ensureAssets(html string) string {
	lower := strings.ToLower(html)

	if !strings.Contains(lower, "style.css") {
		link := `    <link rel="stylesheet" href="style.css">` + "\n"

		if idx := strings.LastIndex(lower, "</head>"); idx >= 0 {
			html = html[:idx] + link + html[idx:]
		} else {
			html = strings.Replace(html, "<body>", "<body>\n"+link, 1)
		}
	}

	if !strings.Contains(lower, "script.js") {
		script := `    <script src="script.js"></script>` + "\n"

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

func mustJSON(v interface{}) json.RawMessage {
	data, _ := json.Marshal(v)
	return data
}
