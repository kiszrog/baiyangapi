package channel

import (
	"bytes"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/MoeForge/moego/ojson"
)

// prepareClaudeAutoCacheBody runs after protocol conversion and parameter overrides,
// including passthrough requests. It never changes response usage or billing.
func prepareClaudeAutoCacheBody(channelID int, endpoint string, body io.Reader) (io.Reader, error) {
	if channelID != 52 && channelID != 53 && channelID != 62 && channelID != 67 {
		return body, nil
	}
	if !strings.HasSuffix(strings.TrimRight(endpoint, "/"), "/chat/completions") || body == nil {
		return body, nil
	}
	data, err := io.ReadAll(body)
	if err != nil {
		return nil, fmt.Errorf("read Claude auto-cache request: %w", err)
	}
	updated, err := addClaudeCacheControl(channelID, data)
	if err != nil {
		return nil, err
	}
	return bytes.NewReader(updated), nil
}

// addClaudeCacheControl marks a stable system/developer prefix, or the last user
// text when no system/developer prefix exists. Explicit client markers win.
func addClaudeCacheControl(channelID int, data []byte) ([]byte, error) {
	root := ojson.ParseBytes(data)
	if !root.IsObject() {
		return data, nil
	}
	model := strings.ToLower(root.Get("model").String())
	cursorGemini := channelID == 67 && (model == "gemini-4-argon" || model == "gemini-4-carbon")
	if !strings.HasPrefix(model, "claude-") && !cursorGemini {
		return data, nil
	}
	if hasClaudeCacheControl(root) {
		return data, nil
	}
	messages := root.Get("messages")
	if !messages.IsArray() {
		return data, nil
	}
	items := messages.Array()
	index := -1
	for i := range items {
		role := items[i].Get("role").String()
		if role == "system" || role == "developer" {
			index = i
		}
	}
	if index < 0 {
		for i := len(items) - 1; i >= 0; i-- {
			if items[i].Get("role").String() == "user" {
				index = i
				break
			}
		}
	}
	if index < 0 {
		return data, nil
	}
	path := "messages." + strconv.Itoa(index) + ".content"
	content := items[index].Get("content")
	doc := ojson.NewDoc(data)
	if content.Type == ojson.String {
		if strings.TrimSpace(content.String()) == "" {
			return data, nil
		}
		blocks := []any{map[string]any{"type": "text", "text": content.String(), "cache_control": map[string]any{"type": "ephemeral"}}}
		if err := doc.Set(path, blocks); err != nil {
			return nil, fmt.Errorf("set Claude cache block: %w", err)
		}
		return doc.Bytes(), nil
	}
	if content.IsArray() {
		blocks := content.Array()
		// Do not mark a text block before a trailing image/tool block: this
		// would establish a different prefix boundary than the selected message.
		if len(blocks) == 0 {
			return data, nil
		}
		last := blocks[len(blocks)-1]
		if last.Get("type").String() != "text" || strings.TrimSpace(last.Get("text").String()) == "" {
			return data, nil
		}
		if err := doc.Set(path+"."+strconv.Itoa(len(blocks)-1)+".cache_control", map[string]any{"type": "ephemeral"}); err != nil {
			return nil, fmt.Errorf("set Claude cache marker: %w", err)
		}
		return doc.Bytes(), nil
	}
	return data, nil
}

func hasClaudeCacheControl(node ojson.Result) bool {
	if !node.IsObject() && !node.IsArray() {
		return false
	}
	found := false
	node.ForEach(func(key, child ojson.Result) bool {
		if (node.IsObject() && key.String() == "cache_control") || hasClaudeCacheControl(child) {
			found = true
			return false
		}
		return true
	})
	return found
}
