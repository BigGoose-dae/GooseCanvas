package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/BigGoose-dae/GooseCanvas/internal/config"
)

func TestChannelRequests(t *testing.T) {
	image := Input{Type: "image", DataURI: "data:image/png;base64,YQ=="}
	for _, tc := range []struct {
		model, kind, path, part, result string
		params                          map[string]any
	}{
		{"happywan", "video", "/api/v1/services/aigc/video-generation/video-synthesis", `"type":"first_frame"`, `{"output":{"task_status":"SUCCEEDED","video_url":"https://asset.invalid/result"}}`, map[string]any{"media_mode": "frame"}},
		{"qwen-image-3.0", "image", "/api/v1/services/aigc/image-generation/generation", `"size":"1024*1024"`, `{"output":{"task_status":"SUCCEEDED","choices":[{"message":{"content":[{"image":"https://asset.invalid/result"}]}}]}}`, map[string]any{"size": "1024*1024"}},
		{seedream55, "image", "/api/v3/images/generations", `"size":"2048x1152"`, `{"data":[{"url":"https://asset.invalid/result"}]}`, map[string]any{"ratio": "16:9", "resolution": "1.5K"}},
		{seedance26, "video", "/api/v3/contents/generations/tasks", `"role":"reference_image"`, `{"status":"succeeded","content":{"video_url":"https://asset.invalid/result"}}`, map[string]any{"resolution": "4k", "duration": 30}},
	} {
		t.Run(tc.model, func(t *testing.T) {
			ali := strings.HasPrefix(tc.path, "/api/v1")
			key := "ark-secret"
			if ali {
				key = "ali-secret"
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer "+key {
					t.Error("wrong credential")
				}
				if r.Method == "GET" {
					path := tc.path + "/job"
					if ali {
						path = "/api/v1/tasks/job"
					}
					if r.URL.Path != path {
						t.Errorf("poll %s", r.URL.Path)
					}
					w.Write([]byte(tc.result))
					return
				}
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				data, _ := json.Marshal(body)
				if body["model"] != tc.model || !strings.Contains(string(data), tc.part) || r.URL.Path != tc.path {
					t.Errorf("bad request %s %s", r.URL.Path, data)
				}
				if ali {
					if r.Header.Get("X-DashScope-Async") != "enable" {
						t.Error("missing async header")
					}
					w.Write([]byte(`{"output":{"task_id":"job","task_status":"PENDING"}}`))
				} else if tc.kind == "video" {
					w.Write([]byte(`{"id":"job"}`))
				} else {
					w.Write([]byte(tc.result))
				}
			}))
			defer srv.Close()
			var client Provider = NewVolcengine(config.Volcengine{APIKey: key, BaseURL: srv.URL})
			if ali {
				a := NewAliyun(key, "")
				a.base = srv.URL
				client = a
			}
			ctx := context.Background()
			result, err := client.Submit(ctx, Request{Model: tc.model, TaskType: tc.kind, Inputs: []Input{image}, Params: tc.params, Prompt: "test"})
			if err != nil {
				t.Fatal(err)
			}
			if result.ExternalID != "" {
				result, err = client.Poll(ctx, result.ExternalID)
			}
			if err != nil || !result.Done || result.URL != "https://asset.invalid/result" {
				t.Fatalf("%+v %v", result, err)
			}
		})
	}
}

func TestAliyunRejectsForeignReferencesAndRedactsErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Error("unexpected submission")
		}
		w.Write([]byte(`{"output":{"task_status":"FAILED","message":"secret-test"}}`))
	}))
	defer srv.Close()
	a := NewAliyun("secret-test", "ws-123")
	if a.base != "https://ws-123.cn-beijing.maas.aliyuncs.com" {
		t.Fatal(a.base)
	}
	a.base = srv.URL
	ctx := context.Background()
	for _, kind := range []string{"image", "video"} {
		if _, err := a.Submit(ctx, Request{TaskType: kind, Inputs: []Input{{Type: "image", URI: "asset://foreign"}}}); err == nil {
			t.Error("accepted foreign reference")
		}
	}
	result, err := a.Poll(ctx, "job")
	if err != nil || !result.Failed || strings.Contains(result.Error, a.key) {
		t.Fatal("failure not sanitized")
	}
}
