package gateway

import (
	"net/http"
	"slices"
	"strings"

	"github.com/tidwall/gjson"
	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/provider"
)

// A translated Messages turn, not a native Chat or Responses request.
type claudeRelayTurn struct{}

func claudeOpenAIRelay(p provider.Provider, to provider.Protocol) bool {
	if !p.AddedByAddress() || (to != provider.Chat && to != provider.Responses) ||
		p.IsAzure() || p.IsBedrock() || p.IsCloudflareAI() || p.IsCommandCodeAPI() || isMistral(p) {
		return false
	}
	base := p.Base(to)
	host := provider.HostOf(base)
	return host != "" && !provider.OpenAIHost(host) && host != "anthropic.com" &&
		!strings.HasSuffix(host, ".anthropic.com") && !provider.OpenCodeURL(base)
}

// claudeRelaySession uses the body as it will be sent, after shape retries and
// the user's extra body. A configured header (even empty) opts out of synthesis.
func claudeRelaySession(out, in http.Header, to provider.Protocol, body []byte) {
	const name = "session_id"
	for k := range out {
		if strings.EqualFold(k, name) {
			return
		}
	}
	var id string
	if values := in.Values(name); len(values) != 0 {
		id = values[0]
	} else {
		key := topGet(body, cacheKeyField)
		switch {
		case key.Type == gjson.String:
			id = key.String()
		case !key.Exists() && to == provider.Chat:
			id = sessionOf(in)
		}
	}
	if strings.TrimSpace(id) != "" && strings.IndexFunc(id, func(r rune) bool { return r < ' ' || r == 0x7f }) < 0 {
		catalog.PutUserHeader(out, name, id)
	}
}

// claudeInlineContext keeps the Messages client's context in its own turn once
// the conversation starts, rather than promoting it ahead of the first user.
func claudeInlineContext(r *Request) *Request {
	var out *Request
	started := false
	for i, m := range r.Messages {
		if m.Role == "user" || m.Role == "assistant" {
			started = true
		}
		if !started || m.Role != "system" || !slices.ContainsFunc(m.Parts, func(p Part) bool {
			return p.Kind != Text || p.Text != ""
		}) {
			continue
		}
		if out == nil {
			changed := *r
			changed.Messages = slices.Clone(r.Messages)
			out = &changed
		}
		parts := make([]Part, 0, len(m.Parts)+2)
		parts = append(parts, Part{Kind: Text, Text: "<system-reminder>\n"})
		parts = append(parts, m.Parts...)
		parts = append(parts, Part{Kind: Text, Text: "\n</system-reminder>"})
		out.Messages[i] = Message{Role: "user", Parts: parts}
	}
	if out != nil {
		return out
	}
	return r
}

// geminiTokenBudget separates only complete, standalone numeric counters.
// Everything else keeps its system role and its original paragraph order.
func geminiTokenBudget(text string) (policy, counters string) {
	if !strings.Contains(text, "<total_tokens>") {
		return text, ""
	}
	var kept, moved []string
	for paragraph := range strings.SplitSeq(text, "\n\n") {
		digits, opens := strings.CutPrefix(paragraph, "<total_tokens>")
		digits, closes := strings.CutSuffix(digits, " tokens left</total_tokens>")
		if opens && closes && digits != "" && strings.IndexFunc(digits, func(r rune) bool { return r < '0' || r > '9' }) < 0 {
			moved = append(moved, paragraph)
		} else {
			kept = append(kept, paragraph)
		}
	}
	return strings.Join(kept, "\n\n"), strings.Join(moved, "\n\n")
}
