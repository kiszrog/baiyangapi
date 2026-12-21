package channel

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MoeForge/moego/ojson"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClaudeAutoCache(t *testing.T) {
	cases := []struct {
		name      string
		channel   int
		endpoint  string
		input     string
		marker    string
		unchanged bool
	}{
		{"channel52_string", 52, "/v1/chat/completions", `{"model":"claude-opus-5-5","messages":[{"role":"system","content":"Keep exact\n你好"},{"role":"user","content":"hello"}],"max_tokens":0,"temperature":0,"unknown":{"value":9007199254740993}}`, "messages.0.content.0.cache_control", false},
		{"channel53_blocks", 53, "/v1/chat/completions", `{"model":"claude-sonnet-4-6","messages":[{"role":"system","content":[{"type":"text","text":"one"},{"type":"text","text":"two"}]},{"role":"user","content":"hello"}]}`, "messages.0.content.1.cache_control", false},
		{"channel62_no_system", 62, "/v1/chat/completions", `{"model":"claude-opus-5-5","messages":[{"role":"user","content":"first"},{"role":"assistant","content":"answer"},{"role":"user","content":"next"}]}`, "messages.2.content.0.cache_control", false},
		{"developer_prefix", 62, "/v1/chat/completions", `{"model":"claude-opus-5-5","messages":[{"role":"developer","content":"rules"},{"role":"user","content":"next"}]}`, "messages.0.content.0.cache_control", false},
		{"excluded_channel61", 61, "/v1/chat/completions", `{"model":"claude-opus-5-5","messages":[{"role":"user","content":"hi"}]}`, "", true},
		{"other_model", 52, "/v1/chat/completions", `{"model":"gpt-other","messages":[{"role":"user","content":"hi"}]}`, "", true},
		{"cursor_claude", 67, "/v1/chat/completions", `{"model":"claude-opus-5-5","messages":[{"role":"system","content":"fixed prefix"},{"role":"user","content":"hi"}]}`, "messages.0.content.0.cache_control", false},
		{"cursor_gemini_argon", 67, "/v1/chat/completions", `{"model":"gemini-4-argon","messages":[{"role":"system","content":"fixed prefix"},{"role":"user","content":"hi"}]}`, "messages.0.content.0.cache_control", false},
		{"cursor_gemini_carbon", 67, "/v1/chat/completions", `{"model":"gemini-4-carbon","messages":[{"role":"system","content":"fixed prefix"},{"role":"user","content":"hi"}]}`, "messages.0.content.0.cache_control", false},
		{"other_channel_gemini_untouched", 62, "/v1/chat/completions", `{"model":"gemini-4-carbon","messages":[{"role":"user","content":"hi"}]}`, "", true},
		{"cursor_other_gemini_untouched", 67, "/v1/chat/completions", `{"model":"gemini-other","messages":[{"role":"user","content":"hi"}]}`, "", true},
		{"cursor_gemini_preserve_ttl", 67, "/v1/chat/completions", `{"model":"gemini-4-carbon","messages":[{"role":"system","content":[{"type":"text","text":"hi","cache_control":{"type":"ephemeral","ttl":"1h"}}]}]}`, "", true},
		{"responses_untouched", 52, "/v1/responses", `{"model":"claude-opus-5-5","input":"hi"}`, "", true},
		{"messages_untouched", 52, "/v1/messages", `{"model":"claude-opus-5-5","messages":[{"role":"user","content":"hi"}]}`, "", true},
		{"preserve_client_ttl", 53, "/v1/chat/completions", `{"model":"claude-opus-5-5","messages":[{"role":"system","content":[{"type":"text","text":"hi","cache_control":{"type":"ephemeral","ttl":"1h"}}]}]}`, "", true},
		{"preserve_top_level", 53, "/v1/chat/completions", `{"model":"claude-opus-5-5","cache_control":null,"messages":[{"role":"system","content":"hi"}]}`, "", true},
		{"preserve_tools_marker", 62, "/v1/chat/completions", `{"model":"claude-opus-5-5","tools":[{"type":"function","function":{"name":"f"},"cache_control":{"type":"ephemeral"}}],"messages":[{"role":"system","content":"hi"}]}`, "", true},
		{"image_tail_untouched", 52, "/v1/chat/completions", `{"model":"claude-opus-5-5","messages":[{"role":"user","content":[{"type":"text","text":"describe"},{"type":"image_url","image_url":{"url":"data:image/png;base64,x"}}]}]}`, "", true},
		{"tool_only_untouched", 52, "/v1/chat/completions", `{"model":"claude-opus-5-5","messages":[{"role":"tool","content":"result","tool_call_id":"x"}]}`, "", true},
		{"empty_system_untouched", 52, "/v1/chat/completions", `{"model":"claude-opus-5-5","messages":[{"role":"system","content":""},{"role":"user","content":"hi"}]}`, "", true},
		{"empty_messages", 52, "/v1/chat/completions", `{"model":"claude-opus-5-5","messages":[]}`, "", true},
		{"nested_unknown_preserved", 62, "/v1/chat/completions", `{"model":"claude-opus-5-5","tools":[{"type":"function","function":{"name":"lookup","parameters":{"type":"object","properties":{"x":{"type":"integer"}}}}}],"messages":[{"role":"system","content":"rules"},{"role":"assistant","tool_calls":[{"id":"x","type":"function","function":{"name":"lookup","arguments":"{}"}}]},{"role":"tool","content":"result","tool_call_id":"x"}],"stream":true,"stream_options":{"include_usage":true}}`, "messages.0.content.0.cache_control", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reader := strings.NewReader(tc.input)
			out, err := prepareClaudeAutoCacheBody(tc.channel, tc.endpoint, reader)
			require.NoError(t, err)
			b, err := io.ReadAll(out)
			require.NoError(t, err)
			if tc.unchanged {
				assert.Equal(t, tc.input, string(b))
				return
			}
			root := ojson.ParseBytes(b)
			assert.Equal(t, "ephemeral", root.Get(tc.marker+".type").String())
			assert.False(t, root.Get(tc.marker+".ttl").Exists())
			assert.Equal(t, ojson.Get(tc.input, "model").String(), root.Get("model").String())
			for _, key := range []string{"max_tokens", "temperature", "unknown", "tools", "stream", "stream_options"} {
				assert.Equal(t, ojson.Get(tc.input, key).Raw, root.Get(key).Raw, key)
			}
			before := ojson.Get(tc.input, "messages").Array()
			after := root.Get("messages").Array()
			require.Len(t, after, len(before))
			for i := range before {
				assert.Equal(t, before[i].Get("role").String(), after[i].Get("role").String())
				originalContent := before[i].Get("content")
				newContent := after[i].Get("content")
				if originalContent.Type == ojson.String && newContent.IsArray() {
					assert.Equal(t, originalContent.String(), newContent.Get("0.text").String())
				} else if originalContent.IsArray() {
					for j, block := range originalContent.Array() {
						assert.Equal(t, block.Get("text").String(), newContent.Array()[j].Get("text").String())
					}
				} else {
					assert.Equal(t, originalContent.Raw, newContent.Raw)
				}
			}
			second, err := prepareClaudeAutoCacheBody(tc.channel, tc.endpoint, strings.NewReader(string(b)))
			require.NoError(t, err)
			b2, err := io.ReadAll(second)
			require.NoError(t, err)
			assert.Equal(t, string(b), string(b2), "idempotent")
		})
	}
}

type failedCacheReader struct{}

func (failedCacheReader) Read([]byte) (int, error) { return 0, errors.New("source read failure") }

func TestClaudeAutoCacheReadFailure(t *testing.T) {
	_, err := prepareClaudeAutoCacheBody(52, "/v1/chat/completions", failedCacheReader{})
	require.ErrorContains(t, err, "source read failure")
	out, err := prepareClaudeAutoCacheBody(61, "/v1/chat/completions", failedCacheReader{})
	require.NoError(t, err)
	assert.IsType(t, failedCacheReader{}, out)
}

func TestClaudeAutoCacheHTTPBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "read failure", 500)
			return
		}
		if ojson.GetBytes(b, "messages.0.content.0.cache_control.type").String() != "ephemeral" {
			http.Error(w, "missing marker", 400)
			return
		}
		if int64(len(b)) != r.ContentLength {
			http.Error(w, "wrong content length", 400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"choices":[{"message":{"content":"CACHE_OK"}}],"usage":{"prompt_tokens":2000,"prompt_tokens_details":{"cached_tokens":1900}}}`)
	}))
	defer server.Close()
	body, err := prepareClaudeAutoCacheBody(62, "/v1/chat/completions", strings.NewReader(`{"model":"claude-opus-5-5","messages":[{"role":"system","content":"fixed prefix"}]}`))
	require.NoError(t, err)
	req, err := http.NewRequest(http.MethodPost, server.URL, body)
	require.NoError(t, err)
	require.NotNil(t, req.GetBody)
	resp, err := server.Client().Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, 200, resp.StatusCode)
	assert.Equal(t, int64(1900), ojson.GetBytes(b, "usage.prompt_tokens_details.cached_tokens").Int())
}
