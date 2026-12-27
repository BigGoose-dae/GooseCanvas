package httpapi

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/BigGoose-dae/GooseCanvas/internal/config"
	"github.com/BigGoose-dae/GooseCanvas/internal/database"
	"github.com/BigGoose-dae/GooseCanvas/internal/domain"
	"github.com/BigGoose-dae/GooseCanvas/internal/events"
	"github.com/BigGoose-dae/GooseCanvas/internal/runtime"
	"github.com/gin-gonic/gin"
)

func featureAPI(t *testing.T) (*API, *gin.Engine) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	dir := t.TempDir()
	db, err := database.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sql, _ := db.DB(); sql.Close() })
	cfg := config.Config{AppName: "Test", DataDir: dir, Volc: config.Volcengine{BaseURL: "https://ark.example.invalid"}, Worker: config.Worker{Concurrency: 4, PollInterval: time.Second, TaskTimeout: 30 * time.Minute}}
	manager, err := runtime.New(db, cfg)
	if err != nil {
		t.Fatal(err)
	}
	a := &API{DB: db, Runtime: manager, Events: events.New()}
	r := gin.New()
	a.Register(r)
	db.Create(&domain.Workspace{ID: 1, Name: "test"})
	return a, r
}

func jsonCall(t *testing.T, r http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	r.ServeHTTP(recorder, req)
	return recorder
}

func TestSettingsPersistWithoutReturningSecrets(t *testing.T) {
	a, r := featureAPI(t)
	concurrency, timeout := 6, 45
	boot := a.current().Config
	body := settingsRequest{AppName: "Friendly Canvas", PoyoKey: "private-poyo-key", AliyunKey: "private-aliyun-key", BaseURL: "https://ark.example.invalid", APIKey: "private-api-key", AudioEndpoint: "https://speech.example.invalid/api/v3/tts/create", AudioAPIKey: "private-audio-key", Concurrency: &concurrency, TimeoutMinutes: &timeout}
	response := jsonCall(t, r, "PUT", "/api/v1/settings", body)
	if response.Code != 200 {
		t.Fatalf("settings: %d %s", response.Code, response.Body.String())
	}
	var stored domain.SystemSetting
	a.DB.First(&stored, 1)
	if !strings.HasPrefix(stored.Value, "aesgcm:v1:") || strings.Contains(stored.Value, "private-api-key") || strings.Contains(stored.Value, "private-audio-key") {
		t.Fatal("configuration stored without encryption")
	}
	body.PoyoKey = ""
	body.AliyunKey = ""
	body.APIKey = ""
	body.AudioAPIKey = ""
	concurrency = 3
	if result := jsonCall(t, r, "PUT", "/api/v1/settings", body); result.Code != 200 {
		t.Fatal(result.Body.String())
	}
	read := jsonCall(t, r, "GET", "/api/v1/settings", nil)
	for _, secret := range []string{"private-poyo-key", "private-aliyun-key", "private-api-key", "private-audio-key"} {
		if strings.Contains(read.Body.String(), secret) {
			t.Fatal("secret leaked in settings response")
		}
	}
	restarted, err := runtime.New(a.DB, boot)
	if err != nil {
		t.Fatal(err)
	}
	cfg := restarted.Snapshot().Config
	if cfg.PoyoKey != "private-poyo-key" || cfg.AliyunKey != "private-aliyun-key" || cfg.Volc.APIKey != "private-api-key" || cfg.Volc.AudioAPIKey != "private-audio-key" || cfg.Volc.AudioEndpoint != body.AudioEndpoint || cfg.Worker.Concurrency != 3 {
		t.Fatal("settings or retained secrets lost on restart")
	}
	concurrency = 0
	if result := jsonCall(t, r, "PUT", "/api/v1/settings", body); result.Code != 400 {
		t.Fatal("invalid concurrency accepted")
	}
	if a.Runtime.Snapshot().Config.Worker.Concurrency != 3 {
		t.Fatal("invalid setting mutated runtime")
	}
}

func TestSingleKeySurvivesDatabaseReopen(t *testing.T) {
	for _, tc := range []struct{ field, channel string }{{"poyoKey", "poyo"}, {"apiKey", "volcengine"}, {"aliyunKey", "aliyun"}} {
		t.Run(tc.channel, func(t *testing.T) {
			a, r := featureAPI(t)
			boot := a.current().Config
			secret := "test-only-" + tc.channel
			for _, value := range []string{secret, ""} {
				response := jsonCall(t, r, "PUT", "/api/v1/settings", map[string]string{tc.field: value})
				if response.Code != 200 || strings.Contains(response.Body.String(), secret) {
					t.Fatal("key-only save failed or leaked secret", response.Code)
				}
			}
			var row domain.SystemSetting
			if err := a.DB.First(&row, 1).Error; err != nil || strings.Contains(row.Value, secret) || !strings.HasPrefix(row.Value, "aesgcm:v1:") {
				t.Fatal("unencrypted settings", err)
			}
			sqlDB, err := a.DB.DB()
			if err != nil {
				t.Fatal(err)
			}
			if err = sqlDB.Close(); err != nil {
				t.Fatal(err)
			}
			db, err := database.Open(filepath.Join(boot.DataDir, "test.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer func() { conn, _ := db.DB(); conn.Close() }()
			manager, err := runtime.New(db, boot)
			if err != nil {
				t.Fatal(err)
			}
			cfg := manager.Snapshot().Config
			if cfg.Worker != boot.Worker || cfg.AppName != boot.AppName || cfg.Volc.BaseURL != boot.Volc.BaseURL || len(cfg.ConfiguredProviders()) != 1 || cfg.ConfiguredProviders()[0] != tc.channel || cfg.Redact(secret) != "[REDACTED]" {
				t.Fatal("cold start did not restore the selected channel")
			}
			restarted := &API{DB: db, Runtime: manager, Events: events.New()}
			router := gin.New()
			restarted.Register(router)
			status := jsonCall(t, router, "GET", "/api/v1/system/status", nil)
			var result struct {
				Ready bool
				Model struct{ Provider string }
			}
			if json.Unmarshal(status.Body.Bytes(), &result) != nil || !result.Ready || result.Model.Provider != tc.channel {
				t.Fatal("wrong provider after restart")
			}
			node := domain.Node{WorkspaceID: 1, NodeType: "image"}
			if err := db.Create(&node).Error; err != nil {
				t.Fatal(err)
			}
			response := jsonCall(t, router, "POST", fmt.Sprintf("/api/v1/nodes/%d/run", node.ID), map[string]string{"prompt": "test"})
			var task domain.GenerationTask
			if response.Code != 201 || db.First(&task).Error != nil || task.Provider != tc.channel {
				t.Fatal("incorrect default routing", response.Code)
			}
		})
	}
}

func TestPoyoOnlyRouting(t *testing.T) {
	a, r := featureAPI(t)
	if err := a.Runtime.Update(func(c *config.Config) error { c.PoyoKey = "poyo-only"; return nil }); err != nil {
		t.Fatal(err)
	}
	if len(a.current().Config.Missing()) != 0 {
		t.Fatal("PoYo key not recognized")
	}
	for i, tc := range []struct{ kind, key string }{{"audio", "generate-music"}, {"text", "gemini-4-carbon"}, {"image", "nano-banana-3"}, {"video", "muse-video-2"}} {
		node := domain.Node{WorkspaceID: 1, NodeType: tc.kind}
		if err := a.DB.Create(&node).Error; err != nil {
			t.Fatal(err)
		}
		response := jsonCall(t, r, "POST", fmt.Sprintf("/api/v1/nodes/%d/run", node.ID), map[string]any{"modelKey": "poyo:" + tc.key, "prompt": "test"})
		if response.Code != 201 {
			t.Fatal(i, response.Body.String())
		}
	}
	var count int64
	if err := a.DB.Model(&domain.GenerationTask{}).Where("provider=?", "poyo").Count(&count).Error; err != nil || count != 4 {
		t.Fatal(count, err)
	}
}

func TestAliyunOnlyRouting(t *testing.T) {
	a, r := featureAPI(t)
	if err := a.Runtime.Update(func(c *config.Config) error { c.AliyunKey = "aliyun-only"; return nil }); err != nil {
		t.Fatal(err)
	}
	if err := a.DB.Create(&domain.Node{ID: 1, NodeType: "image", WorkspaceID: 1}).Error; err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		model  string
		status int
	}{{"doubao-seedream-5-5-261028", 503}, {"qwen-image-3.0", 201}} {
		result := jsonCall(t, r, "POST", "/api/v1/nodes/1/run", map[string]any{"modelKey": tc.model, "prompt": "test"})
		if result.Code != tc.status {
			t.Fatal(result.Code, result.Body.String())
		}
	}
	var task domain.GenerationTask
	if err := a.DB.First(&task).Error; err != nil || task.Provider != "aliyun" {
		t.Fatal("wrong task channel", err)
	}
}

func TestWorkspaceCanBeRenamedWithoutLosingDescription(t *testing.T) {
	a, r := featureAPI(t)
	if err := a.DB.Model(&domain.Workspace{}).Where("id = ?", 1).Update("description", "existing description").Error; err != nil {
		t.Fatal(err)
	}
	response := jsonCall(t, r, "PUT", "/api/v1/workspaces/1", map[string]any{
		"name": "Renamed workspace", "description": "existing description",
	})
	if response.Code != http.StatusNoContent {
		t.Fatalf("rename: %d %s", response.Code, response.Body.String())
	}
	var workspace domain.Workspace
	if err := a.DB.First(&workspace, 1).Error; err != nil {
		t.Fatal(err)
	}
	if workspace.Name != "Renamed workspace" || workspace.Description != "existing description" {
		t.Fatalf("unexpected workspace after rename: %+v", workspace)
	}
}

func TestNodeCopyAndAutosaveDoNotOverwriteGeneratedAsset(t *testing.T) {
	a, r := featureAPI(t)
	assetID := uint64(99)
	node := domain.Node{WorkspaceID: 1, NodeType: "image", Title: "original", Prompt: "draft", ModelKey: "model", Params: `{"ratio":"16:9"}`, PosX: 12, PosY: 24, Width: 320, Height: 240, CurrentAssetID: &assetID}
	a.DB.Create(&node)
	response := jsonCall(t, r, "POST", "/api/v1/nodes/1/duplicate", nil)
	if response.Code != 201 {
		t.Fatalf("copy: %s", response.Body.String())
	}
	var duplicate domain.Node
	json.Unmarshal(response.Body.Bytes(), &duplicate)
	if duplicate.ID == node.ID || duplicate.Prompt != node.Prompt || duplicate.PosX == node.PosX || duplicate.CurrentAssetID == nil || *duplicate.CurrentAssetID != assetID {
		t.Fatalf("invalid copy: %+v", duplicate)
	}
	saved := jsonCall(t, r, "PUT", "/api/v1/nodes/1", map[string]any{"prompt": "new text", "assetId": 12, "params": map[string]any{}})
	if saved.Code != 204 {
		t.Fatal(saved.Body.String())
	}
	var current domain.Node
	a.DB.First(&current, 1)
	if current.Prompt != "new text" || *current.CurrentAssetID != 99 {
		t.Fatal("autosave overwrote generated result")
	}
	invalid := jsonCall(t, r, "POST", "/api/v1/workspaces/999/nodes", map[string]any{"nodeType": "text"})
	if invalid.Code != 404 {
		t.Fatal("nonexistent workspace accepted")
	}
}

func TestTextNodeContentAndPromptAreIndependent(t *testing.T) {
	a, r := featureAPI(t)
	if err := a.Runtime.Update(func(cfg *config.Config) error {
		cfg.Volc.APIKey = "test-key"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	source := domain.Node{WorkspaceID: 1, NodeType: "text", Content: "source context", Params: "{}"}
	target := domain.Node{WorkspaceID: 1, NodeType: "text", Prompt: "old instruction", Content: "existing draft", Params: "{}"}
	a.DB.Create(&source)
	a.DB.Create(&target)
	a.DB.Create(&domain.Edge{WorkspaceID: 1, FromNodeID: source.ID, ToNodeID: target.ID})

	response := jsonCall(t, r, "POST", fmt.Sprintf("/api/v1/nodes/%d/run", target.ID), map[string]any{
		"prompt": "rewrite as a title", "modelKey": "doubao-seed-2-1-pro-260628", "params": map[string]any{}, "inputNodeIds": []uint64{source.ID},
	})
	if response.Code != http.StatusCreated {
		t.Fatalf("run text node: %d %s", response.Code, response.Body.String())
	}
	var session domain.GenerationSession
	if err := json.Unmarshal(response.Body.Bytes(), &session); err != nil {
		t.Fatal(err)
	}
	if session.Prompt != "rewrite as a title\n\nsource context" || session.NodePrompt != "rewrite as a title" || session.NodeContent != "existing draft" {
		t.Fatalf("generation session mixed prompt and content: %+v", session)
	}
	if err := a.DB.First(&target, target.ID).Error; err != nil {
		t.Fatal(err)
	}
	if target.Prompt != "rewrite as a title" || target.Content != "existing draft" {
		t.Fatalf("text node fields were not isolated: %+v", target)
	}
	legacySave := jsonCall(t, r, "PUT", fmt.Sprintf("/api/v1/nodes/%d", target.ID), map[string]any{
		"title": "legacy tab", "prompt": "body edited in an old tab", "params": map[string]any{},
	})
	if legacySave.Code != http.StatusNoContent {
		t.Fatalf("legacy save: %d %s", legacySave.Code, legacySave.Body.String())
	}
	if err := a.DB.First(&target, target.ID).Error; err != nil {
		t.Fatal(err)
	}
	if target.Prompt != "rewrite as a title" || target.Content != "body edited in an old tab" {
		t.Fatalf("legacy text save corrupted separated fields: %+v", target)
	}
}

func TestAudioUploadNodesCannotStartModelGeneration(t *testing.T) {
	a, r := featureAPI(t)
	models := jsonCall(t, r, "GET", "/api/v1/models", nil)
	if models.Code != http.StatusOK || strings.Contains(models.Body.String(), `"taskType":"audio"`) {
		t.Fatalf("audio models are still exposed: %d %s", models.Code, models.Body.String())
	}
	node := domain.Node{WorkspaceID: 1, NodeType: "audio", Title: "uploaded.mp3", Params: "{}"}
	a.DB.Create(&node)

	response := jsonCall(t, r, "POST", fmt.Sprintf("/api/v1/nodes/%d/run", node.ID), map[string]any{
		"prompt": "generate speech", "modelKey": "doubao-seed-audio-1.0-reference", "params": map[string]any{},
	})
	if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), "暂不开放音频模型生成") {
		t.Fatalf("audio generation was not blocked: %d %s", response.Code, response.Body.String())
	}
	var sessions int64
	a.DB.Model(&domain.GenerationSession{}).Where("node_id=?", node.ID).Count(&sessions)
	if sessions != 0 {
		t.Fatalf("blocked audio generation created %d session(s)", sessions)
	}
}

func TestRetryResumesOriginalExternalTaskWithFreshTimeout(t *testing.T) {
	a, r := featureAPI(t)
	node := domain.Node{WorkspaceID: 1, NodeType: "video", Params: "{}"}
	a.DB.Create(&node)
	old := time.Now().Add(-time.Hour)
	session := domain.GenerationSession{WorkspaceID: 1, NodeID: node.ID, TaskType: "video", ModelKey: "model", Prompt: "test", Params: "{}", Status: domain.StatusFailed, StartedAt: &old, CreatedAt: old}
	a.DB.Create(&session)
	task := domain.GenerationTask{SessionID: session.ID, Provider: "volcengine", Status: domain.StatusFailed, ExternalTaskID: "original-id", RetryMode: "query"}
	a.DB.Create(&task)
	response := jsonCall(t, r, "POST", "/api/v1/generations/1/retry", nil)
	if response.Code != 201 {
		t.Fatal(response.Body.String())
	}
	var current domain.GenerationSession
	a.DB.First(&current, session.ID)
	var currentTask domain.GenerationTask
	a.DB.First(&currentTask, task.ID)
	if current.Status != domain.StatusProcessing || current.StartedAt == nil || time.Since(*current.StartedAt) > time.Minute || currentTask.ExternalTaskID != "original-id" {
		t.Fatalf("bad resume: %+v %+v", current, currentTask)
	}
	if duplicate := jsonCall(t, r, "POST", "/api/v1/generations/1/retry", nil); duplicate.Code != 409 {
		t.Fatal("active task was retried")
	}
}

func TestHistoryPagination(t *testing.T) {
	a, r := featureAPI(t)
	for i := 0; i < 25; i++ {
		a.DB.Create(&domain.GenerationSession{WorkspaceID: 1, NodeID: 1, TaskType: "image", ModelKey: "model", Prompt: "test", Params: "{}", Status: domain.StatusSucceeded})
	}
	first := jsonCall(t, r, "GET", "/api/v1/nodes/1/history", nil)
	var page struct {
		Items   []generationView `json:"items"`
		HasMore bool             `json:"hasMore"`
	}
	if err := json.Unmarshal(first.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 20 || !page.HasMore || page.Items[0].ID != 25 {
		t.Fatal("first history page invalid")
	}
	second := jsonCall(t, r, "GET", "/api/v1/nodes/1/history?before=6", nil)
	json.Unmarshal(second.Body.Bytes(), &page)
	if len(page.Items) != 5 || page.HasMore {
		t.Fatal("older history page invalid")
	}
}

func TestSSEInitialSnapshotUpdatesAndReconnect(t *testing.T) {
	a, r := featureAPI(t)
	node := domain.Node{WorkspaceID: 1, NodeType: "text", Prompt: "do not send draft", Params: "{}"}
	a.DB.Create(&node)
	server := httptest.NewServer(r)
	defer server.Close()
	connect := func() (ioReader *bufio.Scanner, closeStream func()) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		req, _ := http.NewRequestWithContext(ctx, "GET", server.URL+"/api/v1/workspaces/1/events", nil)
		response, err := http.DefaultClient.Do(req)
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		if response.Header.Get("Content-Type") != "text/event-stream" {
			t.Fatal("SSE header missing")
		}
		return bufio.NewScanner(response.Body), func() { cancel(); response.Body.Close() }
	}
	read := func(scanner *bufio.Scanner) string {
		for scanner.Scan() {
			if strings.HasPrefix(scanner.Text(), "data: ") {
				return strings.TrimPrefix(scanner.Text(), "data: ")
			}
		}
		t.Fatalf("missing snapshot: %v", scanner.Err())
		return ""
	}
	scanner, closeStream := connect()
	initial := read(scanner)
	if strings.Contains(initial, "do not send draft") {
		t.Fatal("SSE sent editable node data")
	}
	session := domain.GenerationSession{WorkspaceID: 1, NodeID: node.ID, TaskType: "image", ModelKey: "mock", Prompt: "task snapshot", Params: "{}", Status: domain.StatusProcessing}
	a.DB.Create(&session)
	a.Events.Notify(1)
	if update := read(scanner); !strings.Contains(update, `"status":"processing"`) {
		t.Fatal("task update missing")
	}
	closeStream()
	a.DB.Model(&session).Update("status", domain.StatusSucceeded)
	scanner, closeStream = connect()
	defer closeStream()
	if update := read(scanner); !strings.Contains(update, `"status":"succeeded"`) {
		t.Fatal("reconnect did not recover latest state")
	}
}

func TestLocalHostAndOriginProtection(t *testing.T) {
	a, r := featureAPI(t)
	if err := a.Runtime.Update(func(cfg *config.Config) error { cfg.Addr = "127.0.0.1:8080"; return nil }); err != nil {
		t.Fatal(err)
	}
	for _, sample := range []struct {
		host, origin string
		want         int
	}{
		{"evil.example:8080", "http://evil.example:8080", 403},
		{"localhost:8080", "https://evil.example", 403},
		{"127.0.0.1:8080", "http://localhost:5173", 201},
	} {
		req := httptest.NewRequest("POST", "http://"+sample.host+"/api/v1/workspaces", strings.NewReader(`{"name":"safe test"}`))
		req.Header.Set("Origin", sample.origin)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != sample.want {
			t.Fatalf("host/origin protection: got %d want %d", rec.Code, sample.want)
		}
	}
}

func TestLegacySettingsMigrateToEncryptedRecord(t *testing.T) {
	a, _ := featureAPI(t)
	cfg := a.Runtime.Snapshot().Config
	cfg.Volc.APIKey = "legacy-fixture-value"
	raw, _ := json.Marshal(cfg)
	if err := a.DB.Save(&domain.SystemSetting{ID: 1, Value: string(raw)}).Error; err != nil {
		t.Fatal(err)
	}
	manager, err := runtime.New(a.DB, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if manager.Snapshot().Config.Volc.APIKey != cfg.Volc.APIKey {
		t.Fatal("migration lost credential")
	}
	var stored domain.SystemSetting
	a.DB.First(&stored, 1)
	if !strings.HasPrefix(stored.Value, "aesgcm:v1:") || strings.Contains(stored.Value, cfg.Volc.APIKey) {
		t.Fatal("legacy record was not encrypted")
	}
	contents, err := os.ReadFile(filepath.Join(cfg.DataDir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(contents, []byte(cfg.Volc.APIKey)) {
		t.Fatal("plaintext remained in database after migration checkpoint")
	}
}
