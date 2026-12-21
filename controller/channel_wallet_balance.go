package controller

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

type walletResult struct {
	Kind     string   `json:"kind"`
	Status   string   `json:"status"`
	Provider string   `json:"provider"`
	Display  string   `json:"display_text"`
	Raw      *float64 `json:"raw_balance,omitempty"`
	Unit     string   `json:"unit"`
	Updated  int64    `json:"updated_at"`
	Note     string   `json:"note"`
}

func walletFail(provider, status, note string) walletResult {
	return walletResult{Kind: "unavailable", Provider: provider, Status: status, Updated: time.Now().Unix(), Note: note}
}
func walletOK(provider string, n float64, display, unit, note string) walletResult {
	return walletResult{Kind: "wallet", Provider: provider, Status: "ok", Display: display, Raw: &n, Unit: unit, Note: note, Updated: time.Now().Unix()}
}
func walletOrigin(raw string) (string, bool) {
	u, e := url.Parse(strings.TrimSpace(raw))
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Opaque != "" || u.RawQuery != "" || u.Fragment != "" || strings.Contains(u.Host, "%") {
		return "", false
	}
	return "https://" + u.Host, true
}

var walletBearer = regexp.MustCompile(`^[A-Za-z0-9._~+/-]+=*$`)

func walletCredential(c *model.Channel) (string, bool) {
	multi := c.ChannelInfo.IsMultiKey || strings.Contains(strings.TrimSpace(c.Key), "\n")
	raw := strings.TrimSpace(c.Key)
	if c.Type == 61 || strings.HasPrefix(raw, "[") || strings.HasPrefix(raw, "{") {
		return "", multi
	}
	first := ""
	for i, line := range strings.Split(strings.Trim(c.Key, "\r\n"), "\n") {
		k := strings.TrimSpace(line)
		if k == "" {
			continue
		}
		if !walletBearer.MatchString(k) {
			return "", multi
		}
		if st, ok := c.ChannelInfo.MultiKeyStatusList[i]; ok && st != 1 {
			continue
		}
		if first == "" {
			first = k
		}
	}
	return first, multi
}

// Global-unicast alone includes private, documentation and transition networks.
var walletSpecial = []netip.Prefix{netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("192.88.99.0/24"), netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("2001::/23"), netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16")}

func walletPublic(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" {
		return false
	}
	if ip.Is6() && !netip.MustParsePrefix("2000::/3").Contains(ip) {
		return false
	}
	for _, p := range walletSpecial {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}
func walletDial(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, e := net.SplitHostPort(address)
	if e != nil {
		return nil, e
	}
	ips, e := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if e != nil || len(ips) == 0 {
		return nil, errors.New("resolution failed")
	}
	for _, ip := range ips {
		if !walletPublic(ip) {
			return nil, errors.New("blocked destination")
		}
	}
	var dial net.Dialer
	for _, ip := range ips {
		conn, err := dial.DialContext(ctx, network, net.JoinHostPort(ip.Unmap().String(), port))
		if err == nil {
			return conn, nil
		}
	}
	return nil, errors.New("connection failed")
}

var walletHTTP = &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Transport: &http.Transport{DialContext: walletDial, TLSHandshakeTimeout: 10 * time.Second, IdleConnTimeout: 30 * time.Second, MaxIdleConns: 16, MaxResponseHeaderBytes: 32 << 10}}

type walletMap = map[string]any

func walletRead(ctx context.Context, client *http.Client, endpoint, key string) (walletMap, string) {
	r, e := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
	if e != nil {
		return nil, "network_error"
	}
	r.Header.Set("User-Agent", "NewAPI-Balance-Check/1.0")
	r.Header.Set("Accept", "application/json")
	if key != "" {
		r.Header.Set("Authorization", "Bearer "+key)
	}
	resp, e := client.Do(r)
	if e != nil {
		return nil, "network_error"
	}
	defer resp.Body.Close()
	code := resp.StatusCode
	if code >= 300 && code < 400 {
		return nil, "redirect_blocked"
	}
	if code == 401 || code == 403 {
		return nil, "auth_error"
	}
	b, e := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
	if e != nil || len(b) > 1<<20 {
		return nil, "network_error"
	}
	if strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "html") || bytes.HasPrefix(bytes.TrimSpace(b), []byte("<")) {
		return nil, "network_error"
	}
	if code == 404 {
		return nil, "mismatch"
	}
	if code < 200 || code >= 300 {
		return nil, "network_error"
	}
	var m walletMap
	if json.Unmarshal(b, &m) != nil || m == nil {
		return nil, "network_error"
	}
	return m, ""
}
func walletNumber(x any) (float64, bool) {
	f, ok := x.(float64)
	return f, ok && !math.IsInf(f, 0) && !math.IsNaN(f)
}
func walletText(x any, key string) string {
	s, _ := x.(string)
	s = strings.TrimSpace(s)
	if len([]rune(s)) > 12 || strings.Contains(s, key) {
		return ""
	}
	for _, r := range s {
		if !unicode.IsLetter(r) && !unicode.Is(unicode.Sc, r) && r != '%' {
			return ""
		}
	}
	return s
}
func walletTransportFailure(provider, status string) walletResult {
	messages := map[string]string{"auth_error": "上游拒绝鉴权，请检查权限", "redirect_blocked": "上游返回重定向，已拒绝跟随", "network_error": "上游连接超时、无法连接或响应无效"}
	return walletFail(provider, status, messages[status])
}
func walletQuery(ctx context.Context, client *http.Client, origin, key, mode string) walletResult {
	providers := []string{mode}
	if mode == "auto" {
		providers = []string{"sub2api", "newapi"}
	}
	for _, p := range providers {
		path := "/v1/usage"
		if p == "newapi" {
			path = "/api/usage/token/"
		}
		m, f := walletRead(ctx, client, origin+path, key)
		if f == "mismatch" {
			continue
		}
		if f != "" {
			return walletTransportFailure(p, f)
		}
		if p == "sub2api" {
			if valid, ok := m["isValid"].(bool); ok && !valid {
				return walletFail(p, "no_wallet_field", "未获取到账户钱包余额")
			}
			if n, ok := walletNumber(m["balance"]); ok {
				u := walletText(m["unit"], key)
				return walletOK(p, n, strings.TrimSpace(strconv.FormatFloat(n, 'f', -1, 64)+" "+u), u, "")
			}
			for _, k := range []string{"balance", "remaining", "quota", "subscription", "isValid"} {
				if _, ok := m[k]; ok {
					return walletFail(p, "no_wallet_field", "未获取到账户钱包余额")
				}
			}
			continue
		}
		code, ok := m["code"].(bool)
		if !ok {
			code, ok = m["success"].(bool)
		}
		if !ok {
			continue
		}
		if !code {
			return walletFail(p, "auth_error", "上游未授权钱包查询或业务校验失败")
		}
		d, _ := m["data"].(walletMap)
		user, _ := d["user_quota"].(walletMap)
		q, ok := walletNumber(user["total_available"])
		if !ok {
			return walletFail(p, "no_wallet_field", "未获取到用户钱包额度，请检查上游 Key 是否开启『允许查询用户额度』或核对上游版本")
		}
		status, f := walletRead(ctx, client, origin+"/api/status", "")
		if f != "" && f != "mismatch" {
			return walletTransportFailure(p, f)
		}
		cfg, _ := status["data"].(walletMap)
		raw := strconv.FormatFloat(q, 'f', -1, 64) + " 额度"
		if cfg["quota_display_type"] == "TOKENS" {
			return walletOK(p, q, raw, "额度", "")
		}
		u, ok := walletNumber(cfg["quota_per_unit"])
		symbol := ""
		rate := 1.
		switch cfg["quota_display_type"] {
		case "USD":
			symbol = "$"
		case "CNY":
			symbol = "¥"
			rate, _ = walletNumber(cfg["usd_exchange_rate"])
		case "CUSTOM":
			symbol = walletText(cfg["custom_currency_symbol"], key)
			rate, _ = walletNumber(cfg["custom_currency_exchange_rate"])
		}
		if !ok || u <= 0 || rate <= 0 || symbol == "" || math.IsInf(q/u*rate, 0) {
			return walletOK(p, q, raw, "额度", "原始额度，显示单位未确认")
		}
		return walletOK(p, q, fmt.Sprintf("%s%.2f", symbol, q/u*rate), symbol, "")
	}
	if mode != "auto" {
		return walletFail(mode, "no_wallet_field", "指定的钱包协议未返回钱包数据")
	}
	return walletResult{Kind: "unsupported", Status: "unsupported", Provider: "unknown", Updated: time.Now().Unix(), Note: "未匹配钱包协议"}
}
func GetChannelWalletBalance(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	id, e := strconv.Atoi(c.Param("id"))
	mode := c.DefaultQuery("provider", "auto")
	if e != nil || id <= 0 || (mode != "auto" && mode != "sub2api" && mode != "newapi") {
		c.JSON(400, gin.H{"success": false, "message": "无效的渠道或查询方式"})
		return
	}
	ch, e := model.GetChannelById(id, true)
	if e != nil || ch == nil {
		c.JSON(200, gin.H{"success": false, "message": "无法读取渠道"})
		return
	}
	key, multi := walletCredential(ch)
	origin, valid := walletOrigin(ch.GetBaseURL())
	var result walletResult
	switch {
	case key == "":
		result = walletFail("unknown", "unsupported_credential", "该渠道没有可安全使用的普通凭证")
	case !valid:
		result = walletFail("unknown", "network_error", "需要有效的渠道 HTTPS 地址")
	default:
		result = walletQuery(c.Request.Context(), walletHTTP, origin, key, mode)
	}
	if multi {
		result.Note = strings.TrimSpace(result.Note + " 仅代表首个 Key 所属账户")
	}
	c.JSON(200, gin.H{"success": true, "message": "", "data": result})
}
