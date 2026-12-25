package dnssrv

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// APIBase 是 Cloudflare API 根地址，测试时可替换。
var APIBase = "https://api.cloudflare.com/client/v4"

var httpClient = &http.Client{Timeout: 15 * time.Second}

type srvResult struct {
	Action     string
	ZoneName   string
	RecordName string
	Target     string
	Port       int
}

type apiEnvelope struct {
	Success bool            `json:"success"`
	Errors  []apiError      `json:"errors"`
	Result  json.RawMessage `json:"result"`
}

type apiError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func callAPI(ctx context.Context, method, path, token string, body any) (json.RawMessage, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, APIBase+path, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求 Cloudflare 失败：%v", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("读取 Cloudflare 响应失败：%v", err)
	}
	var env apiEnvelope
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, fmt.Errorf("Cloudflare 返回了无法解析的内容（HTTP %d）", resp.StatusCode)
	}
	if resp.StatusCode >= 400 || !env.Success {
		msgs := make([]string, 0, len(env.Errors))
		for _, item := range env.Errors {
			if item.Message != "" {
				msgs = append(msgs, fmt.Sprintf("%s（%d）", item.Message, item.Code))
			}
		}
		detail := strings.Join(msgs, "; ")
		if detail == "" {
			detail = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return nil, fmt.Errorf("Cloudflare API Token 无效或权限不足（需要 Zone:DNS:Edit）：%s", detail)
		}
		return nil, fmt.Errorf("Cloudflare API 返回错误：%s", detail)
	}
	return env.Result, nil
}

var serviceLabelRe = regexp.MustCompile(`^_[A-Za-z0-9-]{1,62}$`)

// DefaultService 是 SRV 服务名的默认值（Minecraft Java 版固定查询 _minecraft._tcp）。
const DefaultService = "_minecraft"

// NormalizeService 规范化 SRV 服务名：保留大小写并补齐前导下划线；留空使用默认服务名。
func NormalizeService(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return DefaultService
	}
	if !strings.HasPrefix(s, "_") {
		s = "_" + s
	}
	return s
}

// NormalizeProto 规范化 SRV 协议名：统一小写并补齐前导下划线；留空按 TCP 处理。
func NormalizeProto(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "", "tcp", "_tcp":
		return "_tcp"
	case "udp", "_udp":
		return "_udp"
	}
	if !strings.HasPrefix(s, "_") {
		s = "_" + s
	}
	return s
}

// ValidService 判断规范化后的服务名是否符合 DNS SRV 服务标签格式。
func ValidService(service string) bool { return serviceLabelRe.MatchString(service) }

// ValidProto 判断规范化后的协议名是否为 _tcp / _udp。
func ValidProto(proto string) bool { return proto == "_tcp" || proto == "_udp" }

// UpsertSRV 在 Cloudflare 上创建或更新 <service>.<proto>.<domain> 的 SRV 记录，
// 指向 <domain> 的指定公网端口（适用于 Minecraft、TeamSpeak、Mumble 等支持 SRV 的服务）。
func UpsertSRV(ctx context.Context, token, service, proto, domain string, port int) (srvResult, error) {
	var out srvResult
	service = NormalizeService(service)
	proto = NormalizeProto(proto)
	domain = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(domain), "."))
	token = strings.TrimSpace(token)
	if !ValidService(service) {
		return out, fmt.Errorf("SRV 服务名不合法：%s", service)
	}
	if !ValidProto(proto) {
		return out, fmt.Errorf("SRV 协议只支持 _tcp 或 _udp：%s", proto)
	}
	if domain == "" {
		return out, fmt.Errorf("域名为空")
	}
	if token == "" {
		return out, fmt.Errorf("Cloudflare API Token 为空")
	}
	if port < 1 || port > 65535 {
		return out, fmt.Errorf("端口不合法：%d", port)
	}

	zoneID, zoneName, err := findZone(ctx, token, domain)
	if err != nil {
		return out, err
	}
	out.ZoneName = zoneName

	recordName := service + "." + proto + "." + domain
	query := url.Values{}
	query.Set("type", "SRV")
	query.Set("name", recordName)
	query.Set("per_page", "1")
	listRaw, err := callAPI(ctx, http.MethodGet, fmt.Sprintf("/zones/%s/dns_records?%s", zoneID, query.Encode()), token, nil)
	if err != nil {
		return out, err
	}
	var existing []struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(listRaw, &existing); err != nil {
		return out, fmt.Errorf("Cloudflare 记录列表无法解析：%v", err)
	}

	payload := map[string]any{
		"type": "SRV",
		"name": recordName,
		"ttl":  60,
		"data": map[string]any{
			"service":  service,
			"proto":    proto,
			"name":     domain,
			"priority": 0,
			"weight":   5,
			"port":     port,
			"target":   domain,
		},
	}
	if len(existing) > 0 {
		path := fmt.Sprintf("/zones/%s/dns_records/%s", zoneID, existing[0].ID)
		if _, err := callAPI(ctx, http.MethodPut, path, token, payload); err != nil {
			return out, err
		}
		out.Action = "更新"
	} else {
		path := fmt.Sprintf("/zones/%s/dns_records", zoneID)
		if _, err := callAPI(ctx, http.MethodPost, path, token, payload); err != nil {
			return out, err
		}
		out.Action = "创建"
	}
	out.RecordName = recordName
	out.Target = domain
	out.Port = port
	return out, nil
}

func findZone(ctx context.Context, token, domain string) (id, name string, err error) {
	labels := strings.Split(domain, ".")
	// 从完整域名开始逐级去掉前缀，直到只剩两段；Cloudflare 中 Zone 必须已存在。
	for i := 0; i <= len(labels)-2; i++ {
		candidate := strings.Join(labels[i:], ".")
		query := url.Values{}
		query.Set("name", candidate)
		query.Set("per_page", "1")
		raw, callErr := callAPI(ctx, http.MethodGet, "/zones?"+query.Encode(), token, nil)
		if callErr != nil {
			return "", "", callErr
		}
		var zones []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		}
		if err := json.Unmarshal(raw, &zones); err != nil {
			return "", "", fmt.Errorf("Cloudflare Zone 列表无法解析：%v", err)
		}
		if len(zones) > 0 && zones[0].ID != "" {
			return zones[0].ID, zones[0].Name, nil
		}
	}
	return "", "", fmt.Errorf("未找到域名 %s 所在的 Cloudflare Zone（确认域名托管在当前账号，且 Token 有 Zone:Read 权限）", domain)
}
