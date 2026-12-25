package dnssrv

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestUpsertSRVLive 真实调用 Cloudflare API（需显式开启，避免普通测试访问外网）：
//
//	ZEROLSTUN_CF_TOKEN=... ZEROLSTUN_SRV_DOMAIN=MC.Example.com \
//	ZEROLSTUN_SRV_SERVICE=_minecraft ZEROLSTUN_SRV_PROTO=_tcp ZEROLSTUN_SRV_PORT=25565 \
//	go test ./internal/dnssrv -run TestUpsertSRVLive -v
func TestUpsertSRVLive(t *testing.T) {
	token := strings.TrimSpace(os.Getenv("ZEROLSTUN_CF_TOKEN"))
	domain := strings.TrimSpace(os.Getenv("ZEROLSTUN_SRV_DOMAIN"))
	if token == "" || domain == "" {
		t.Skip("未设置 ZEROLSTUN_CF_TOKEN / ZEROLSTUN_SRV_DOMAIN，跳过真实 Cloudflare 测试")
	}
	service := os.Getenv("ZEROLSTUN_SRV_SERVICE")
	proto := os.Getenv("ZEROLSTUN_SRV_PROTO")
	port := 25565
	if v := strings.TrimSpace(os.Getenv("ZEROLSTUN_SRV_PORT")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			t.Fatalf("ZEROLSTUN_SRV_PORT 不合法：%v", err)
		}
		port = n
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	res, err := UpsertSRV(ctx, token, service, proto, domain, port)
	if err != nil {
		t.Fatalf("UpsertSRV 失败：%v", err)
	}
	t.Logf("首次 UpsertSRV：%s %s（Zone %s，目标 %s:%d）", res.Action, res.RecordName, res.ZoneName, res.Target, res.Port)

	res2, err := UpsertSRV(ctx, token, service, proto, domain, port)
	if err != nil {
		t.Fatalf("二次 UpsertSRV 失败：%v", err)
	}
	if res2.Action != "更新" {
		t.Fatalf("二次 UpsertSRV 应走更新，实际为 %q", res2.Action)
	}
	t.Logf("二次 UpsertSRV：%s %s", res2.Action, res2.RecordName)

	zoneID, _, err := findZone(ctx, token, strings.ToLower(strings.TrimSuffix(domain, ".")))
	if err != nil {
		t.Fatalf("findZone 失败：%v", err)
	}
	query := url.Values{}
	query.Set("type", "SRV")
	query.Set("name", res.RecordName)
	query.Set("per_page", "5")
	raw, err := callAPI(ctx, http.MethodGet, fmt.Sprintf("/zones/%s/dns_records?%s", zoneID, query.Encode()), token, nil)
	if err != nil {
		t.Fatalf("查询记录失败：%v", err)
	}
	var records []struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Content string `json:"content"`
		TTL     int    `json:"ttl"`
		Data    struct {
			Priority int    `json:"priority"`
			Weight   int    `json:"weight"`
			Port     int    `json:"port"`
			Target   string `json:"target"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &records); err != nil {
		t.Fatalf("解析记录失败：%v", err)
	}
	if len(records) != 1 {
		t.Fatalf("期望 1 条 SRV 记录，实际 %d 条", len(records))
	}
	wantService := NormalizeService(service)
	wantProto := NormalizeProto(proto)
	wantDomain := strings.ToLower(strings.TrimSuffix(domain, "."))
	r := records[0]
	if r.Name != res.RecordName || r.Data.Target != wantDomain || r.Data.Port != port ||
		r.Data.Priority != 0 || r.Data.Weight != 5 || r.TTL != 60 ||
		!strings.Contains(r.Content, fmt.Sprintf("%d %s", port, wantDomain)) {
		t.Fatalf("记录字段不符：%+v", r)
	}
	t.Logf("记录校验通过：%s SRV 0 5 %d %s（TTL %d，content=%q，id=%s）", r.Name, r.Data.Port, r.Data.Target, r.TTL, r.Content, r.ID)

	// 公共 DNS 解析只做参考（可能受递归缓存/传播延迟影响，不判失败）。
	lookupCtx, lookupCancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer lookupCancel()
	_, addrs, lookupErr := net.DefaultResolver.LookupSRV(lookupCtx, strings.TrimPrefix(wantService, "_"), strings.TrimPrefix(wantProto, "_"), wantDomain)
	if lookupErr != nil {
		t.Logf("公共 DNS 查询暂未返回（可能缓存/传播延迟）：%v", lookupErr)
	} else {
		t.Logf("公共 DNS 查询结果：%+v", addrs)
	}
}
