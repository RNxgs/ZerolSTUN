package diagnostics

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"zerolstun_gui/internal/config"
	"zerolstun_gui/internal/engine"
	"zerolstun_gui/internal/model"
)

func maskEmail(email string) string {
	parts := strings.SplitN(email, "@", 2)
	if len(parts) != 2 {
		return email
	}
	name := parts[0]
	if len([]rune(name)) > 0 {
		name = string([]rune(name)[:1])
	}
	return name + "***@" + parts[1]
}

func maskSecret(value string) string {
	runes := []rune(value)
	if len(runes) <= 4 {
		return "••••"
	}
	return "••••" + string(runes[len(runes)-4:])
}

func maskURL(value string) string {
	u, err := url.Parse(value)
	if err != nil || u.Scheme == "" {
		return maskSecret(value)
	}
	path := []rune(u.Path)
	tail := ""
	if len(path) > 4 {
		tail = string(path[len(path)-4:])
	}
	return u.Scheme + "://" + u.Host + "/…" + tail
}

func maskConfig(cfg model.Config) map[string]any {
	raw, _ := json.Marshal(cfg)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	if v, ok := out["notify_url"].(string); ok && v != "" {
		out["notify_url"] = maskURL(v)
	}
	if v, ok := out["web_notify_url"].(string); ok && v != "" {
		out["web_notify_url"] = maskURL(v)
	}
	if v, ok := out["web_notify_secret_file"].(string); ok && v != "" {
		out["web_notify_secret_file"] = "••••"
	}
	if v, ok := out["notify_chat"].(string); ok && v != "" {
		out["notify_chat"] = maskSecret(v)
	}
	if v, ok := out["notify_mail_code"].(string); ok && v != "" {
		out["notify_mail_code"] = maskSecret(v)
	}
	if v, ok := out["srv_token"].(string); ok && v != "" {
		out["srv_token"] = maskSecret(v)
	}
	if v, ok := out["notify_mail_from"].(string); ok && v != "" {
		out["notify_mail_from"] = maskEmail(v)
	}
	if v, ok := out["notify_mail_to"].(string); ok && v != "" {
		list := config.SplitList(v)
		for i := range list {
			list[i] = maskEmail(list[i])
		}
		out["notify_mail_to"] = strings.Join(list, ", ")
	}
	if v, ok := out["notify_mail_disabled"].(string); ok && v != "" {
		list := config.SplitList(v)
		for i := range list {
			list[i] = maskEmail(list[i])
		}
		out["notify_mail_disabled"] = strings.Join(list, ", ")
	}
	if _, ok := out["notify_mail_notes"]; ok {
		out["notify_mail_notes"] = "{}"
	}
	if _, ok := out["notify_mail_profiles"]; ok {
		out["notify_mail_profiles"] = "{}"
	}
	return out
}

func runCommand(name string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Sprintf("(执行 %s 失败：%s)", name, err.Error())
	}
	return string(out)
}

func Build(paths config.Paths, cfg model.Config, eng *engine.Engine, version, outFile string) (map[string]any, error) {
	snap := eng.Snapshot()
	var instLines []string
	if len(snap.Instances) > 0 {
		for _, inst := range snap.Instances {
			state := "未运行"
			if inst.Alive {
				state = "运行中"
			}
			instLines = append(instLines, fmt.Sprintf("  %d: %s", inst.Port, state))
		}
	} else {
		instLines = append(instLines, "  （当前没有运行中的实例）")
	}
	summary := strings.Join([]string{
		"ZerolSTUN 诊断包",
		"版本：" + version,
		"导出时间：" + time.Now().Format("2006/1/2 15:04:05"),
		"平台：" + runtime.GOOS + " " + runtime.GOARCH,
		"内核：" + eng.Kernel() + " " + eng.KernelVersion(),
		"程序目录：" + paths.Root,
		"数据目录：" + paths.DataDir,
		"日志目录：" + paths.LogsDir,
		"状态：" + snap.RunState,
		"",
		"实例：",
		strings.Join(instLines, "\n"),
		"",
	}, "\n")
	network := "== ipconfig /all ==\n" + runCommand("ipconfig", "/all") + "\n== route print -4 ==\n" + runCommand("route", "print", "-4")
	cfgJSON, _ := json.MarshalIndent(maskConfig(cfg), "", "  ")

	if err := os.MkdirAll(filepath.Dir(outFile), 0o755); err != nil {
		return nil, err
	}
	f, err := os.Create(outFile)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	add := func(name string, data []byte) error {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}
	if err := add("summary.txt", []byte(summary)); err != nil {
		return nil, err
	}
	if err := add("config_masked.json", cfgJSON); err != nil {
		return nil, err
	}
	if err := add("network.txt", []byte(network)); err != nil {
		return nil, err
	}
	entries := 3
	type logFile struct {
		path  string
		mtime int64
		size  int64
	}
	var files []logFile
	if items, err := os.ReadDir(paths.LogsDir); err == nil {
		for _, item := range items {
			if item.IsDir() {
				continue
			}
			name := item.Name()
			if !strings.HasPrefix(name, "zerolstun_") && name != "gui_crash.log" && name != "zerolstun_crash.log" {
				continue
			}
			info, err := item.Info()
			if err != nil {
				continue
			}
			files = append(files, logFile{path: filepath.Join(paths.LogsDir, name), mtime: info.ModTime().UnixMilli(), size: info.Size()})
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mtime > files[j].mtime })
	var total int64
	for _, item := range files {
		if entries >= 60 {
			break
		}
		if item.size > 5*1024*1024 || total+item.size > 20*1024*1024 {
			continue
		}
		data, err := os.ReadFile(item.path)
		if err != nil {
			continue
		}
		total += item.size
		if err := add("logs/"+filepath.Base(item.path), data); err != nil {
			return nil, err
		}
		entries++
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return map[string]any{"path": outFile, "files": entries}, nil
}
