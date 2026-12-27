package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Aliyun struct {
	key, base string
	client    *http.Client
}

func NewAliyun(key, workspace string) *Aliyun {
	base := "https://dashscope.aliyuncs.com"
	if workspace != "" {
		base = "https://" + workspace + ".cn-beijing.maas.aliyuncs.com"
	}
	return &Aliyun{key: key, base: base, client: &http.Client{Timeout: 90 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (a *Aliyun) Submit(ctx context.Context, r Request) (Result, error) {
	input := map[string]any{}
	params := map[string]any{"watermark": false}
	path := "/api/v1/services/aigc/"
	switch r.TaskType {
	case "image":
		path += "image-generation/generation"
		if len(r.Inputs) > 3 {
			return Result{}, fmt.Errorf("Qwen-Image-3.0 最多支持 3 张参考图")
		}
		content := []map[string]string{}
		for _, in := range r.Inputs {
			if in.Type != "image" || in.DataURI == "" || in.URI != "" {
				return Result{}, fmt.Errorf("千问仅支持本地图片参考")
			}
			content = append(content, map[string]string{"image": in.DataURI})
		}
		content = append(content, map[string]string{"text": r.Prompt})
		input["messages"] = []any{map[string]any{"role": "user", "content": content}}
		params["n"] = 1
		size := stringParam(r.Params, "size", "auto")
		if size != "auto" {
			params["size"] = size
		}
	case "video":
		path += "video-generation/video-synthesis"
		input["prompt"] = r.Prompt
		media := []map[string]string{}
		for i, in := range r.Inputs {
			if in.URI != "" || in.DataURI == "" || in.Type == "video" {
				return Result{}, fmt.Errorf("HappyWan 仅支持本地图片和音频参考，无法使用方舟素材引用或本地视频")
			}
			role, err := videoRole(r, i)
			if err != nil {
				return Result{}, err
			}
			media = append(media, map[string]string{"type": role, "url": in.DataURI})
		}
		params["reference_task_type"] = "auto"
		if len(media) > 0 {
			input["media"] = media
			if media[0]["type"] != "first_frame" {
				params["reference_task_type"] = "reference"
			}
		}
		d := intParam(r.Params, "duration", 5)
		if d != -1 && (d < 2 || d > 45) {
			return Result{}, fmt.Errorf("HappyWan 时长应为 2–45 秒或 -1")
		}
		params["duration"] = d
		params["resolution"] = strings.ToUpper(stringParam(r.Params, "resolution", "720P"))
		params["ratio"] = stringParam(r.Params, "ratio", "adaptive")
		params["audio"] = true
		params["output_format"] = "mp4"
	default:
		return Result{}, fmt.Errorf("阿里云不支持该任务类型")
	}
	return a.call(ctx, path, map[string]any{"model": r.Model, "input": input, "parameters": params}, "")
}

func (a *Aliyun) Poll(ctx context.Context, id string) (Result, error) {
	if id == "" {
		return Result{}, fmt.Errorf("缺少百炼任务 ID")
	}
	return a.call(ctx, "/api/v1/tasks/"+url.PathEscape(id), nil, id)
}

type dashResponse struct {
	Code, Message string
	Output        struct {
		ID      string `json:"task_id"`
		Status  string `json:"task_status"`
		Message string
		Video   string `json:"video_url"`
		Results []struct {
			Video string `json:"video_url"`
			URL   string
		}
		Choices []struct {
			Message struct{ Content []struct{ Image string } }
		}
	}
}

func (a *Aliyun) call(ctx context.Context, path string, body any, id string) (Result, error) {
	if a.key == "" {
		return Result{}, fmt.Errorf("请配置阿里云百炼 API Key")
	}
	method := http.MethodGet
	var reader io.Reader
	if body != nil {
		method = http.MethodPost
		data, err := json.Marshal(body)
		if err != nil {
			return Result{}, err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, a.base+path, reader)
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("Authorization", "Bearer "+a.key)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-DashScope-Async", "enable")
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return Result{}, err
	}
	defer resp.Body.Close()
	var res dashResponse
	err = json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&res)
	out := res.Output
	msg := out.Message
	if msg == "" {
		msg = res.Message
	}
	if msg == "" {
		msg = "百炼任务失败 " + res.Code + " " + out.Status
	}
	msg = strings.ReplaceAll(msg, a.key, "[REDACTED]")
	if resp.StatusCode/100 != 2 {
		return Result{}, &HTTPError{Status: resp.StatusCode, Message: msg}
	}
	if err != nil {
		return Result{}, fmt.Errorf("百炼响应无效: %w", err)
	}
	switch strings.ToUpper(out.Status) {
	case "FAILED", "CANCELED", "CANCELLED", "UNKNOWN", "ERROR":
		return Result{Failed: true, Error: msg}, nil
	}
	if res.Code != "" {
		return Result{Failed: true, Error: msg}, nil
	}
	for _, choice := range out.Choices {
		for _, c := range choice.Message.Content {
			if c.Image != "" {
				return Result{Done: true, URL: c.Image}, nil
			}
		}
	}
	if out.Video != "" {
		return Result{Done: true, URL: out.Video, MIME: "video/mp4"}, nil
	}
	for _, item := range out.Results {
		if item.Video != "" {
			return Result{Done: true, URL: item.Video, MIME: "video/mp4"}, nil
		}
		if item.URL != "" {
			return Result{Done: true, URL: item.URL}, nil
		}
	}
	if strings.EqualFold(out.Status, "SUCCEEDED") {
		return Result{Failed: true, Error: "百炼任务完成但未返回素材"}, nil
	}
	if id == "" {
		id = out.ID
	}
	if id == "" {
		return Result{}, fmt.Errorf("百炼未返回任务 ID")
	}
	return Result{ExternalID: id}, nil
}
