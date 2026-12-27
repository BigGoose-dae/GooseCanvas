package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPoyoCatalogAndTransport(t *testing.T) {
	ctx := context.Background()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path == "/v1/messages" {
			if r.Header.Get("x-api-key") != "test-key" || r.Header.Get("Authorization") != "" {
				t.Error("bad Claude auth")
			}
		} else if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Error("bad PoYo auth")
		}
		switch {
		case path == "/v1/messages":
			fmt.Fprint(w, `{"content":[{"text":"ok"}]}`)
		case path == "/v1/responses":
			fmt.Fprint(w, `{"output":[{"content":[{"text":"ok"}]}]}`)
		case strings.HasPrefix(path, "/v1beta/models/"):
			fmt.Fprint(w, `{"candidates":[{"content":{"parts":[{"text":"ok"}]}}]}`)
		case path == "/api/common/upload/base64":
			var data map[string]string
			if json.NewDecoder(r.Body).Decode(&data) != nil || !strings.HasPrefix(data["base64_data"], "data:") {
				t.Error("missing data URL")
			}
			fmt.Fprint(w, `{"code":200,"data":{"file_url":"https://storage.invalid/asset"}}`)
		case path == "/api/generate/submit":
			var body struct {
				Model string
				Input map[string]any
			}
			if json.NewDecoder(r.Body).Decode(&body) != nil || body.Input["prompt"] != "test prompt" || strings.HasPrefix(body.Model, "poyo:") {
				t.Error("invalid body")
			}
			b, _ := json.Marshal(body)
			if strings.Contains(string(b), "base64") || strings.Contains(string(b), "test-key") {
				t.Error("leaked input")
			}
			if body.Model == "wan-animate-replace" && body.Input["video_url"] != "https://storage.invalid/asset" {
				t.Error("missing video")
			}
			fmt.Fprint(w, `{"code":200,"data":{"task_id":"job"}}`)
		case path == "/api/generate/status/job":
			fmt.Fprint(w, `{"data":{"status":"finished","files":[{"file_url":"https://asset.invalid/result"}]}}`)
		case path == "/api/generate/detail/music" && r.URL.Query().Get("task_id") == "job":
			fmt.Fprint(w, `{"data":{"status":"finished","files":[{"image_url":"https://asset.invalid/cover","audio_url":"https://asset.invalid/result"}]}}`)
		default:
			t.Errorf("unexpected path %s", path)
			w.WriteHeader(400)
		}
	}))
	defer srv.Close()
	client := NewPoyo("test-key", true)
	client.base = srv.URL
	seen := map[string]bool{}
	for _, m := range PoyoModels() {
		if seen[m.Key] {
			t.Fatal("duplicate", m.Key)
		}
		seen[m.Key] = true
		t.Run(m.Key, func(t *testing.T) {
			req := Request{TaskType: m.TaskType, Model: m.Key, Prompt: "test prompt", Params: m.Defaults}
			for _, kind := range m.Inputs {
				if kind != "text" {
					req.Inputs = append(req.Inputs, Input{Type: kind, DataURI: "data:" + kind + "/test;base64,YQ=="})
				}
			}
			result, err := client.Submit(ctx, req)
			if err != nil {
				t.Fatal(err)
			}
			if m.TaskType == "text" {
				if !result.Done || result.Text != "ok" {
					t.Fatal(result)
				}
				return
			}
			result, err = client.Poll(ctx, result.ExternalID)
			if err != nil || !result.Done || result.URL != "https://asset.invalid/result" {
				t.Fatal(result, err)
			}
		})
	}
	t.Logf("%d registered models", len(seen))
}

func TestPoyoRejectsBeforeUpload(t *testing.T) {
	p := NewPoyo("test-key", false)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("unexpected external request") }))
	defer srv.Close()
	p.base = srv.URL
	req := Request{TaskType: "image", Model: "poyo:nano-banana-2", Inputs: []Input{{Type: "image", DataURI: "data:image/png;base64,YQ=="}}}
	if _, err := p.Submit(context.Background(), req); err == nil {
		t.Fatal("upload without permission")
	}
	p.upload = true
	req.Inputs[0].URI = "asset://private"
	if _, err := p.Submit(context.Background(), req); err == nil {
		t.Fatal("accepted trusted asset")
	}
	req.Inputs[0].URI = ""
	req.TaskType = "video"
	req.Model = "poyo:wan-animate"
	if _, err := p.Submit(context.Background(), req); err == nil {
		t.Fatal("missing video")
	}
}
