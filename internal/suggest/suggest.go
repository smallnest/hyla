// Package suggest asks a model how a command being typed may go on: one
// request to an OpenAI-compatible chat completions endpoint.
package suggest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Timeout is how long a request may take.
const Timeout = 20 * time.Second

// maxRunes is how much of an answer the box takes: a command, not an
// essay.
const maxRunes = 300

// Config is where a suggestion is asked, and what it is told about the
// pane.
type Config struct {
	// URL is the endpoint: its base, as https://api.openai.com/v1, or
	// the whole path of the completions.
	URL   string
	Key   string
	Model string
	// Dir is the directory the pane's program runs in, and Output the
	// end of its screen, when the settings send it.
	Dir    string
	Output string
}

// system says what the model is for, and what an answer is: the text that
// continues the command, and nothing else.
const system = "You complete a shell command a user is typing in a terminal. " +
	"Answer with the text that continues it and nothing else: no explanation, " +
	"no code fence, no repetition of what is already typed, no leading space. " +
	"If nothing sensible continues it, answer with an empty line."

// Ask returns what may come after draft, trimmed, and "" when the model
// said nothing to add.
func Ask(ctx context.Context, cfg Config, draft string) (string, error) {
	if strings.TrimSpace(cfg.URL) == "" || strings.TrimSpace(cfg.Model) == "" {
		return "", errors.New("suggest: no endpoint or model")
	}
	if strings.TrimSpace(draft) == "" {
		return "", nil
	}
	var user strings.Builder
	user.WriteString("The command so far:\n")
	user.WriteString(draft)
	if cfg.Dir != "" {
		user.WriteString("\n\nIt runs in ")
		user.WriteString(cfg.Dir)
		user.WriteString(".")
	}
	if out := strings.TrimSpace(cfg.Output); out != "" {
		user.WriteString("\n\nThe end of the terminal, for context:\n")
		user.WriteString(out)
	}
	body := map[string]any{
		"model": cfg.Model,
		"messages": []map[string]string{
			{"role": "system", "content": system},
			{"role": "user", "content": user.String()},
		},
		"temperature": 0.2,
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint(cfg.URL), bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if k := strings.TrimSpace(cfg.Key); k != "" {
		req.Header.Set("Authorization", "Bearer "+k)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return "", fmt.Errorf("suggest: %s: %s", res.Status, apiError(data))
	}
	return parse(data)
}

// endpoint is the completions path of url: url itself when it names one.
func endpoint(url string) string {
	u := strings.TrimRight(strings.TrimSpace(url), "/")
	if strings.HasSuffix(u, "/chat/completions") || strings.HasSuffix(u, "/completions") {
		return u
	}
	return u + "/chat/completions"
}

// apiError is what the endpoint said went wrong, as its own message.
func apiError(data []byte) string {
	var e struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(data, &e) == nil && e.Error.Message != "" {
		return e.Error.Message
	}
	s := strings.TrimSpace(string(data))
	if len([]rune(s)) > 200 {
		s = string([]rune(s)[:200])
	}
	if s == "" {
		s = "no answer"
	}
	return s
}

// parse reads the answer's text out of a completions response.
func parse(data []byte) (string, error) {
	var out struct {
		Choices []struct {
			Text    string `json:"text"`
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return "", fmt.Errorf("suggest: reading the answer: %w", err)
	}
	if len(out.Choices) == 0 {
		return "", nil
	}
	text := out.Choices[0].Message.Content
	if text == "" {
		text = out.Choices[0].Text
	}
	return clean(text), nil
}

// clean is an answer as the box takes it: one line that continues the
// command, without a fence or the rest of an answer.
func clean(text string) string {
	t := strings.TrimSpace(text)
	if strings.HasPrefix(t, "```") {
		if i := strings.IndexByte(t, '\n'); i >= 0 {
			t = t[i+1:]
		}
		t = strings.TrimSuffix(strings.TrimSpace(t), "```")
		t = strings.TrimSpace(t)
	}
	if i := strings.IndexByte(t, '\n'); i >= 0 {
		t = strings.TrimSpace(t[:i])
	}
	if r := []rune(t); len(r) > maxRunes {
		t = string(r[:maxRunes])
	}
	return t
}
