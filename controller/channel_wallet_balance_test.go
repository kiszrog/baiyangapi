package controller

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/QuantumNous/new-api/model"
	"io"
	"net/http"
	"net/netip"
	"strings"
	"testing"
)

type walletFixture func(*http.Request) (*http.Response, error)

func (f walletFixture) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestWalletProtocols(t *testing.T) {
	const secret = "test-only-fake-secret"
	for _, tc := range []struct {
		name, mode, usage, config, kind, status, text string
		hits                                          int
	}{
		{"prefer wallet", "sub2api", `{"remaining":2,"balance":80,"unit":"USD"}`, "", "wallet", "ok", "80 USD", 1}, {"zero", "sub2api", `{"balance":0}`, "", "wallet", "ok", "0", 1}, {"key only", "auto", `{"quota":{"remaining":5}}`, "", "unavailable", "no_wallet_field", "", 1}, {"subscription", "auto", `{"subscription":{}}`, "", "unavailable", "no_wallet_field", "", 1}, {"invalid key", "auto", `{"balance":2,"isValid":false}`, "", "unavailable", "no_wallet_field", "", 1}, {"finite key ignored", "newapi", `{"code":true,"data":{"total_available":2,"user_quota":{"total_available":80}}}`, `{"quota_per_unit":10,"quota_display_type":"USD"}`, "wallet", "ok", "$8.00", 2}, {"unlimited without wallet", "newapi", `{"code":true,"data":{"unlimited_quota":true,"total_available":9}}`, "", "unavailable", "no_wallet_field", "", 1}, {"cny", "newapi", "", `{"quota_per_unit":10,"quota_display_type":"CNY","usd_exchange_rate":7}`, "wallet", "ok", "¥56.00", 2}, {"custom", "newapi", "", `{"quota_per_unit":10,"quota_display_type":"CUSTOM","custom_currency_exchange_rate":2,"custom_currency_symbol":"€"}`, "wallet", "ok", "€16.00", 2}, {"tokens", "newapi", "", `{"quota_display_type":"TOKENS"}`, "wallet", "ok", "80 额度", 2}, {"unknown rate", "newapi", "", `{"quota_per_unit":10,"quota_display_type":"CNY"}`, "wallet", "ok", "80 额度", 2}} {
		t.Run(tc.name, func(t *testing.T) {
			hits := 0
			client := &http.Client{Transport: walletFixture(func(r *http.Request) (*http.Response, error) {
				hits++
				body := tc.usage
				if body == "" {
					body = `{"code":true,"data":{"user_quota":{"total_available":80}}}`
				}
				if r.URL.Path == "/api/status" {
					if r.Header.Get("Authorization") != "" {
						t.Fatal("credential on public status")
					}
					body = `{"success":true,"data":` + tc.config + `}`
				} else if r.Header.Get("Authorization") != "Bearer "+secret {
					t.Fatal("missing fixture auth")
				}
				return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
			})}
			got := walletQuery(context.Background(), client, "https://fixture.invalid", secret, tc.mode)
			if got.Kind != tc.kind || got.Status != tc.status || got.Display != tc.text || hits != tc.hits {
				t.Fatalf("unexpected result: %+v calls=%d", got, hits)
			}
			b, _ := json.Marshal(got)
			if strings.Contains(string(b), secret) {
				t.Fatal("credential disclosure")
			}
		})
	}
}
func TestWalletTransportBoundaries(t *testing.T) {
	for _, tc := range []struct {
		code   int
		status string
		calls  int
		body   string
	}{{302, "redirect_blocked", 1, ""}, {401, "auth_error", 1, ""}, {403, "auth_error", 1, ""}, {0, "network_error", 1, ""}, {404, "unsupported", 2, "{}"}, {404, "network_error", 1, "<html>"}, {200, "network_error", 1, "<html>"}} {
		hits := 0
		c := &http.Client{CheckRedirect: walletHTTP.CheckRedirect, Transport: walletFixture(func(r *http.Request) (*http.Response, error) {
			hits++
			if tc.code == 0 {
				return nil, errors.New("test-only-fake-secret")
			}
			return &http.Response{StatusCode: tc.code, Header: http.Header{"Location": []string{"https://redirect.invalid"}}, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
		})}
		got := walletQuery(context.Background(), c, "https://fixture.invalid", "test-only-fake-secret", "auto")
		if got.Status != tc.status || hits != tc.calls || strings.Contains(got.Note, "test-only-fake-secret") {
			t.Fatalf("wrong boundary %d %s %d", tc.code, got.Status, hits)
		}
	}
	for _, ip := range []string{"127.0.0.1", "::1", "10.2.3.4", "169.254.169.254", "0.0.0.0", "ff02::1", "::ffff:192.168.1.1"} {
		if walletPublic(netip.MustParseAddr(ip)) {
			t.Fatal("private destination")
		}
	}
	if _, e := walletDial(context.Background(), "tcp", "127.0.0.1:443"); e == nil {
		t.Fatal("loopback accepted")
	}
	if origin, ok := walletOrigin("https://example.invalid/v1/messages/"); !ok || origin != "https://example.invalid" {
		t.Fatal("origin normalization")
	}
	if _, ok := walletOrigin("http://example.invalid"); ok {
		t.Fatal("non-TLS accepted")
	}
}
func TestWalletCredentials(t *testing.T) {
	c := &model.Channel{Key: "disabled\n\nfirst\nsecond"}
	c.ChannelInfo.IsMultiKey = true
	c.ChannelInfo.MultiKeyStatusList = map[int]int{0: 2}
	k, m := walletCredential(c)
	if k != "first" || !m {
		t.Fatal("first enabled key")
	}
	for _, v := range []string{`{"token":"private"}`, `["key"]`, "ordinary\n{\"key\":1}"} {
		c.Key = v
		if k, _ := walletCredential(c); k != "" {
			t.Fatal("structured credential accepted")
		}
	}
}
