package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

type PreviewTool struct {
	Directory string
	Port      string

	mu      sync.Mutex
	server  *http.Server
	running bool
}

// Name 返回工具的名称。
// 用于在智能体中引用该工具，如 "start_preview"。
func (p *PreviewTool) Name() string {
	return "start_preview"
}

// Description 返回工具的描述。
// 用于在智能体中显示该工具的功能，如 "启动本地网页预览服务器，并自动在浏览器中打开指定页面；page 为空时打开根页面"。
func (p *PreviewTool) Description() string {
	return "启动本地网页预览服务器，并自动在浏览器中打开指定页面；page 为空时打开根页面"
}

// Parameters 返回工具的参数定义。
// 用于在智能体中显示该工具的参数，如 "page"。
func (p *PreviewTool) Parameters() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"page": map[string]interface{}{
				"type":        "string",
				"description": "要预览的页面路径（相对预览根目录），如 personal-intro.html；留空打开根页面",
			},
		},
	}
}

// Execute 执行工具。
// 用于在智能体中调用该工具，如 "start_preview(page: personal-intro.html)"。
func (p *PreviewTool) Execute(
	ctx context.Context,
	args json.RawMessage,
) (string, error) {

	var input struct {
		Page string `json:"page"`
	}
	if len(args) > 0 {
		if err := json.Unmarshal(args, &input); err != nil {
			return "", fmt.Errorf("解析预览参数失败: %w", err)
		}
	}

	page, err := normalizePage(input.Page)
	if err != nil {
		return "", err
	}

	// 提前检查页面是否存在，避免打开一个 404 地址。
	if page != "" {
		if _, err := os.Stat(filepath.Join(p.Directory, filepath.FromSlash(page))); err != nil {
			return "", fmt.Errorf("预览页面不存在: %s", page)
		}
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	baseURL := fmt.Sprintf("http://localhost:%s", p.Port)
	pageURL := baseURL
	if page != "" {
		pageURL = baseURL + "/" + page
	}

	if p.running {
		if page == "" {
			return fmt.Sprintf("网页预览服务器已在运行：%s", baseURL), nil
		}
		if err := openBrowser(pageURL); err != nil {
			return fmt.Sprintf(
				"网页预览服务器已在运行，请手动访问：%s",
				pageURL,
			), nil
		}
		return fmt.Sprintf("网页预览服务器已在运行，已打开：%s", pageURL), nil
	}

	listener, err := net.Listen("tcp", ":"+p.Port)
	if err != nil {
		return "", fmt.Errorf("预览服务器启动失败（端口 %s 可能被占用）: %w", p.Port, err)
	}

	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.Dir(p.Directory)))

	p.server = &http.Server{
		Handler: mux,
	}

	go func(server *http.Server) {
		_ = server.Serve(listener)
	}(p.server)

	p.running = true

	if err := openBrowser(pageURL); err != nil {
		return fmt.Sprintf(
			"网页预览服务器已启动：%s（浏览器自动打开失败，请手动访问）",
			pageURL,
		), nil
	}

	return fmt.Sprintf(
		"网页预览服务器已启动，并已在浏览器中打开：%s",
		pageURL,
	), nil
}

// normalizePage 校验并规范化预览页面路径，阻止目录穿越。
func normalizePage(page string) (string, error) {
	page = strings.TrimSpace(page)
	page = strings.TrimPrefix(page, "/")
	if page == "" {
		return "", nil
	}

	clean := path.Clean(page)
	if clean == "." || clean == "" {
		return "", nil
	}
	if strings.HasPrefix(clean, "..") || strings.Contains(clean, ":") {
		return "", fmt.Errorf("非法的预览页面路径: %s", page)
	}

	return clean, nil
}

// openBrowser 调用系统默认浏览器打开指定地址。
// 用于在工具执行时自动打开预览页面，确保用户可以及时查看效果。
func openBrowser(url string) error {
	var cmd *exec.Cmd

	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}

	return cmd.Start()
}
