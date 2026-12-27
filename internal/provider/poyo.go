package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

type Poyo struct {
	key, base string
	upload    bool
	client    *http.Client
}

func NewPoyo(key string, upload bool) *Poyo {
	return &Poyo{key: key, base: "https://api.poyo.ai", upload: upload, client: &http.Client{Timeout: 8 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

type poyoReply struct {
	Code                                    any
	Success                                 *bool
	Msg, Message, TaskID, Status, ID, State string
	Task                                    string `json:"task_id"`
	TaskStatus                              string `json:"task_status"`
	Failure                                 string `json:"error_message"`
	File                                    string `json:"file_url"`
	URL                                     string
	Files                                   []struct {
		File  string `json:"file_url"`
		URL   string
		Audio string `json:"audio_url"`
		Type  string `json:"file_type"`
	}
	Data       *poyoReply
	Content    []struct{ Text string }
	Candidates []struct {
		Content struct {
			Parts []struct {
				Text    string
				Thought bool
			}
		}
	}
	Output     []struct{ Content []struct{ Text string } }
	OutputText string `json:"output_text"`
}

func (p *Poyo) call(ctx context.Context, path string, body any) (poyoReply, error) {
	var reply poyoReply
	if p.key == "" {
		return reply, fmt.Errorf("请配置 PoYo API Key")
	}
	method := http.MethodGet
	var reader io.Reader
	if body != nil {
		method = http.MethodPost
		data, err := json.Marshal(body)
		if err != nil {
			return reply, err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, p.base+path, reader)
	if err != nil {
		return reply, err
	}
	req.Header.Set("Content-Type", "application/json")
	if path == "/v1/messages" {
		req.Header.Set("x-api-key", p.key)
		req.Header.Set("anthropic-version", "2025-10-01")
	} else {
		req.Header.Set("Authorization", "Bearer "+p.key)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return reply, err
	}
	defer resp.Body.Close()
	err = json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&reply)
	if resp.StatusCode/100 != 2 || (reply.Code != nil && fmt.Sprint(reply.Code) != "200" && fmt.Sprint(reply.Code) != "0") || (reply.Success != nil && !*reply.Success) {
		msg := reply.Message
		if msg == "" {
			msg = reply.Msg
		}
		if msg == "" {
			msg = "PoYo 请求失败"
		}
		return poyoReply{}, &HTTPError{Status: resp.StatusCode, Message: strings.ReplaceAll(msg, p.key, "[REDACTED]")}
	}
	if err != nil {
		return reply, fmt.Errorf("PoYo 响应无效: %w", err)
	}
	if reply.Data != nil {
		return *reply.Data, nil
	}
	return reply, nil
}

func (p *Poyo) text(ctx context.Context, id string, r Request) (Result, error) {
	limit := intParam(r.Params, "maxTokens", 4096)
	path := "/v1/responses"
	body := map[string]any{"model": id, "input": r.Prompt, "max_output_tokens": limit, "stream": false}
	switch {
	case strings.HasPrefix(id, "claude-"):
		path = "/v1/messages"
		body = map[string]any{"model": id, "messages": []any{map[string]string{"role": "user", "content": r.Prompt}}, "max_tokens": limit}
	case strings.HasPrefix(id, "gemini-"):
		path = "/v1beta/models/" + id + ":generateContent"
		body = map[string]any{"contents": []any{map[string]any{"role": "user", "parts": []any{map[string]string{"text": r.Prompt}}}}, "generationConfig": map[string]int{"maxOutputTokens": limit}}
	}
	res, err := p.call(ctx, path, body)
	if err != nil {
		return Result{}, err
	}
	var b strings.Builder
	for _, part := range res.Content {
		b.WriteString(part.Text)
	}
	for _, item := range res.Output {
		for _, part := range item.Content {
			b.WriteString(part.Text)
		}
	}
	if len(res.Candidates) > 0 {
		for _, part := range res.Candidates[0].Content.Parts {
			if !part.Thought {
				b.WriteString(part.Text)
			}
		}
	}
	if b.Len() == 0 {
		b.WriteString(res.OutputText)
	}
	if strings.TrimSpace(b.String()) == "" {
		return Result{Failed: true, Error: "PoYo 未返回文本"}, nil
	}
	return Result{Done: true, Text: b.String()}, nil
}

func (p *Poyo) Submit(ctx context.Context, r Request) (Result, error) {
	m, err := PoyoModel(r.Model, r.TaskType)
	if err != nil {
		return Result{}, err
	}
	id := strings.TrimPrefix(m.Key, "poyo:")
	if len(r.Inputs) > 0 && !p.upload {
		return Result{}, fmt.Errorf("请先在设置中允许 PoYo 上传参考素材")
	}
	refs := map[string][]string{}
	for _, in := range r.Inputs {
		if !slices.Contains(m.Inputs, in.Type) || in.URI != "" || !strings.HasPrefix(in.DataURI, "data:") {
			return Result{}, fmt.Errorf("PoYo 不支持该素材，请检查输入类型并使用本地文件")
		}
		refs[in.Type] = append(refs[in.Type], in.DataURI)
	}
	if r.TaskType == "text" {
		return p.text(ctx, id, r)
	}
	params := map[string]any{"prompt": r.Prompt}
	for k, v := range m.Defaults {
		if val, ok := r.Params[k]; ok {
			if choices, ok := m.Options[k].([]any); ok {
				if !slices.ContainsFunc(choices, func(c any) bool { return fmt.Sprint(c) == fmt.Sprint(val) }) {
					return Result{}, fmt.Errorf("PoYo 参数 %s 无效", k)
				}
				v = val
			}
		}
		params[k] = v
	}
	// Build and validate the complete input before uploading any reference.
	model, err := poyoInput(id, params, refs)
	if err != nil {
		return Result{}, err
	}
	for k, value := range params {
		switch v := value.(type) {
		case []string:
			for i, s := range v {
				v[i], err = p.uploadFile(ctx, s)
				if err != nil {
					return Result{}, err
				}
			}
		case string:
			if strings.HasPrefix(v, "data:") && strings.HasSuffix(k, "_url") {
				params[k], err = p.uploadFile(ctx, v)
				if err != nil {
					return Result{}, err
				}
			}
		}
	}
	reply, err := p.call(ctx, "/api/generate/submit", map[string]any{"model": model, "input": params})
	if err != nil {
		return Result{}, err
	}
	task := reply.Task
	if task == "" {
		task = reply.TaskID
	}
	if task == "" {
		task = reply.ID
	}
	if task == "" {
		return Result{}, fmt.Errorf("PoYo 未返回任务 ID")
	}
	if r.TaskType == "audio" {
		task = "music:" + task
	}
	return Result{ExternalID: task}, nil
}

func (p *Poyo) uploadFile(ctx context.Context, data string) (string, error) {
	reply, err := p.call(ctx, "/api/common/upload/base64", map[string]string{"base64_data": data})
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(reply.File, "https://") {
		return "", fmt.Errorf("PoYo 未返回有效素材地址")
	}
	return reply.File, nil
}

func (p *Poyo) Poll(ctx context.Context, id string) (Result, error) {
	path := "/api/generate/status/" + url.PathEscape(id)
	music := strings.HasPrefix(id, "music:")
	if music {
		path = "/api/generate/detail/music?task_id=" + url.QueryEscape(strings.TrimPrefix(id, "music:"))
	}
	res, err := p.call(ctx, path, nil)
	if err != nil {
		return Result{}, err
	}
	status := res.Status
	if status == "" {
		status = res.TaskStatus
	}
	if status == "" {
		status = res.State
	}
	switch strings.ToLower(status) {
	case "failed", "error", "cancelled", "canceled", "expired":
		msg := res.Failure
		if msg == "" {
			msg = res.Message
		}
		return Result{Failed: true, Error: "PoYo " + status + " " + strings.ReplaceAll(msg, p.key, "[REDACTED]")}, nil
	case "finished", "success", "succeeded", "completed", "complete", "done":
		for _, f := range res.Files {
			if music {
				if isURL(f.Audio) {
					return Result{Done: true, URL: f.Audio, MIME: "audio/mpeg"}, nil
				}
				continue
			}
			if isURL(f.File) {
				return Result{Done: true, URL: f.File}, nil
			}
			if isURL(f.URL) {
				return Result{Done: true, URL: f.URL}, nil
			}
		}
		if !music && isURL(res.File) {
			return Result{Done: true, URL: res.File}, nil
		}
		if !music && isURL(res.URL) {
			return Result{Done: true, URL: res.URL}, nil
		}
		return Result{Failed: true, Error: "PoYo 任务完成但没有可下载的结果"}, nil
	}
	return Result{ExternalID: id}, nil
}
