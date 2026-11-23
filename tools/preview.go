package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"sync"
)

type PreviewTool struct {
	Directory string
	Port      string

	mu      sync.Mutex
	server  *http.Server
	running bool
}

func (p *PreviewTool) Name() string {
	return "start_preview"
}

func (p *PreviewTool) Description() string {
	return "启动本地网页预览服务器，并自动在浏览器中打开页面"
}

func (p *PreviewTool) Parameters() map[string]interface{} {
	return map[string]interface{}{
		"type":       "object",
		"properties": map[string]interface{}{},
	}
}

func (p *PreviewTool) Execute(
	ctx context.Context,
	args json.RawMessage,
) (string, error) {

	p.mu.Lock()
	defer p.mu.Unlock()

	if p.running {
		return fmt.Sprintf(
			"网页预览服务器已在运行：http://localhost:%s",
			p.Port,
		), nil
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

	url := fmt.Sprintf("http://localhost:%s", p.Port)

	if err := openBrowser(url); err != nil {
		return fmt.Sprintf(
			"网页预览服务器已启动：%s（浏览器自动打开失败，请手动访问）",
			url,
		), nil
	}

	return fmt.Sprintf(
		"网页预览服务器已启动，并已在浏览器中打开：%s",
		url,
	), nil
}

// openBrowser 调用系统默认浏览器打开指定地址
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
