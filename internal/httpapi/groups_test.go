package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"strings"
	"testing"

	"encoding/json"
	"github.com/BigGoose-dae/GooseCanvas/internal/domain"
)

func TestCanvasGroupSaveCopyAndIsolation(t *testing.T) {
	a, r := featureAPI(t)
	for i, wid := range []uint64{1, 1, 1, 2} {
		if err := a.DB.Create(&domain.Node{ID: uint64(i + 1), WorkspaceID: wid, NodeType: "text", Content: "body"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, target := range []uint64{2, 3} {
		a.DB.Create(&domain.Edge{WorkspaceID: 1, FromNodeID: 1, ToNodeID: target})
	}
	const path = "/api/v1/workspaces/1"
	group := canvasGroup{ID: "one", Name: "测试", Color: "#8899aa", IDs: []string{"2", "1"}, W: 500, H: 300}
	body := map[string]any{"groups": []canvasGroup{group}, "positions": map[string]any{"1": map[string]int{"x": 42}}}
	put := func(code int) {
		t.Helper()
		res := jsonCall(t, r, "PUT", path+"/groups", body)
		if res.Code != code {
			t.Fatalf("got %d: %s", res.Code, res.Body.String())
		}
	}
	put(200)
	put(409)
	body["revision"] = 1
	for _, ids := range [][]string{{"1", "4"}, {"1", "1"}} {
		invalid := group
		invalid.IDs = ids
		body["groups"] = []canvasGroup{invalid}
		put(400)
	}
	body["groups"] = []canvasGroup{group}
	body["copyId"] = "one"
	body["newId"] = "two"
	put(200)
	var graph struct {
		GroupState struct {
			Groups   []canvasGroup
			Revision int
		}
		Nodes []domain.Node
		Edges []domain.Edge
	}
	load := func() {
		res := jsonCall(t, r, "GET", path+"/graph", nil)
		if err := json.Unmarshal(res.Body.Bytes(), &graph); err != nil {
			t.Fatal(err)
		}
	}
	load()
	if graph.GroupState.Revision != 2 || len(graph.GroupState.Groups) != 2 || len(graph.Nodes) != 5 || len(graph.Edges) != 3 {
		t.Fatalf("%+v", graph)
	}
	if graph.Nodes[0].PosX != 42 || graph.Nodes[4].PosX != 606 || graph.Edges[2].FromNodeID != 6 || graph.Edges[2].ToNodeID != 5 {
		t.Fatal("copy lost layout or internal edge")
	}
	jsonCall(t, r, "DELETE", "/api/v1/nodes/1", nil)
	load()
	if len(graph.GroupState.Groups[0].IDs) != 1 {
		t.Fatal("deleted member still present")
	}
}

func TestGroupReferenceAndDownloadOrder(t *testing.T) {
	a, r := featureAPI(t)
	for i, key := range []string{"1.png", "2.png"} {
		id := uint64(i + 1)
		if _, err := a.current().Store.Put(context.Background(), key, "image/png", 1, strings.NewReader("a")); err != nil {
			t.Fatal(err)
		}
		a.DB.Create(&domain.Asset{ID: id, WorkspaceID: 1, StorageProvider: "local", ObjectKey: key, AssetType: "image"})
		a.DB.Create(&domain.Node{ID: id, WorkspaceID: 1, NodeType: "image", CurrentAssetID: &id})
	}
	a.DB.Create(&domain.Node{ID: 3, WorkspaceID: 1, NodeType: "image"})
	const path = "/api/v1/workspaces/1/groups"
	group := canvasGroup{ID: "one", Name: "素材", Color: "#8899aa", IDs: []string{"2", "1"}, W: 500, H: 300}
	res := jsonCall(t, r, "PUT", path, map[string]any{"groups": []canvasGroup{group}})
	if res.Code != 200 {
		t.Fatal(res.Body.String())
	}
	body := map[string]any{"target": "3", "sources": []string{"1", "2"}, "revision": 1}
	for _, code := range []int{201, 400} {
		res = jsonCall(t, r, "POST", path+"/one/edges", body)
		if res.Code != code {
			t.Fatal(res.Body.String())
		}
	}
	var edges []domain.Edge
	a.DB.Order("id").Find(&edges)
	if len(edges) != 2 || edges[0].FromNodeID != 2 || edges[1].FromNodeID != 1 {
		t.Fatal(edges)
	}
	res = jsonCall(t, r, "GET", path+"/one/download", nil)
	z, err := zip.NewReader(bytes.NewReader(res.Body.Bytes()), int64(res.Body.Len()))
	if err != nil {
		t.Fatalf("%v, status %d", err, res.Code)
	}
	if len(z.File) != 2 || z.File[0].Name != "01_2.png" || z.File[1].Name != "02_1.png" {
		t.Fatal("wrong ZIP order")
	}
}
