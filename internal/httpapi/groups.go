package httpapi

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/BigGoose-dae/GooseCanvas/internal/domain"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type canvasGroup struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Color     string   `json:"color"`
	IDs       []string `json:"ids"`
	X         float64  `json:"x"`
	Y         float64  `json:"y"`
	W         float64  `json:"w"`
	H         float64  `json:"h"`
	Locked    bool     `json:"locked"`
	Collapsed bool     `json:"collapsed"`
}

func readGroups(ws domain.Workspace, nodes []domain.Node) ([]canvasGroup, error) {
	groups := []canvasGroup{}
	if ws.GroupData == "" {
		return groups, nil
	}
	if err := json.Unmarshal([]byte(ws.GroupData), &groups); err != nil {
		return nil, err
	}
	live := map[string]bool{}
	for _, n := range nodes {
		live[strconv.FormatUint(n.ID, 10)] = true
	}
	result := groups[:0]
	for _, g := range groups {
		ids := g.IDs[:0]
		for _, id := range g.IDs {
			if live[id] {
				ids = append(ids, id)
			}
		}
		if len(ids) > 0 {
			g.IDs = ids
			result = append(result, g)
		}
	}
	return result, nil
}

var validGroupID = regexp.MustCompile("^[a-zA-Z0-9_-]{1,80}$")
var validColor = regexp.MustCompile("^#[a-fA-F0-9]{6}$")

func (a *API) saveGroups(c *gin.Context) {
	wid, ok := idParam(c)
	if !ok {
		return
	}
	var req struct {
		Groups    []canvasGroup                     `json:"groups"`
		Revision  uint64                            `json:"revision"`
		Positions map[string]struct{ X, Y float64 } `json:"positions"`
		CopyID    string                            `json:"copyId"`
		NewID     string                            `json:"newId"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Groups == nil {
		a.fail(c, 400, fmt.Errorf("无效编组数据"))
		return
	}
	var created []domain.Node
	var edges []domain.Edge
	status := 400
	err := a.DB.Transaction(func(tx *gorm.DB) error {
		var ws domain.Workspace
		if err := tx.Where("id=? AND deleted_at IS NULL", wid).First(&ws).Error; err != nil {
			return err
		}
		if ws.GroupRevision != req.Revision {
			status = 409
			return fmt.Errorf("编组已更新，请刷新画布")
		}
		var nodes []domain.Node
		if err := tx.Where("workspace_id=? AND deleted_at IS NULL", wid).Find(&nodes).Error; err != nil {
			return err
		}
		byID := map[string]domain.Node{}
		for _, n := range nodes {
			byID[strconv.FormatUint(n.ID, 10)] = n
		}
		seen, used := map[string]bool{}, map[string]bool{}
		var source canvasGroup
		for _, g := range req.Groups {
			if !validGroupID.MatchString(g.ID) || seen[g.ID] || strings.TrimSpace(g.Name) == "" || len(g.Name) > 512 || !validColor.MatchString(g.Color) || g.W <= 0 || g.H <= 0 || len(g.IDs) == 0 {
				return fmt.Errorf("无效编组")
			}
			seen[g.ID] = true
			for _, id := range g.IDs {
				if used[id] || byID[id].ID == 0 {
					return fmt.Errorf("编组节点不存在或重复")
				}
				used[id] = true
			}
			if g.ID == req.CopyID {
				source = g
			}
		}
		for id, p := range req.Positions {
			n := byID[id]
			if n.ID == 0 {
				return fmt.Errorf("节点不存在")
			}
			n.PosX = p.X
			n.PosY = p.Y
			byID[id] = n
			if err := tx.Model(&n).Updates(map[string]any{"pos_x": p.X, "pos_y": p.Y}).Error; err != nil {
				return err
			}
		}
		if req.CopyID != "" {
			if source.ID == "" || seen[req.NewID] || !validGroupID.MatchString(req.NewID) {
				return fmt.Errorf("无效复制目标")
			}
			clone := source
			clone.ID = req.NewID
			clone.Name += " (2)"
			clone.X += source.W + 64
			clone.IDs = nil
			mapping := map[uint64]uint64{}
			for _, id := range source.IDs {
				n := byID[id]
				original := n.ID
				n.ID = 0
				n.Version = 1
				n.CreatedAt = time.Time{}
				n.UpdatedAt = time.Time{}
				n.PosX += source.W + 64
				if err := tx.Create(&n).Error; err != nil {
					return err
				}
				if err := tx.Create(&domain.NodeVersion{NodeID: n.ID, Version: 1, AssetID: n.CurrentAssetID, Prompt: n.Prompt, Content: n.Content, ModelKey: n.ModelKey, Params: n.Params}).Error; err != nil {
					return err
				}
				mapping[original] = n.ID
				created = append(created, n)
				clone.IDs = append(clone.IDs, strconv.FormatUint(n.ID, 10))
			}
			var originalEdges []domain.Edge
			if err := tx.Where("workspace_id=? AND deleted_at IS NULL", wid).Order("id").Find(&originalEdges).Error; err != nil {
				return err
			}
			for _, e := range originalEdges {
				from, to := mapping[e.FromNodeID], mapping[e.ToNodeID]
				if from == 0 || to == 0 {
					continue
				}
				edge := domain.Edge{WorkspaceID: wid, FromNodeID: from, ToNodeID: to}
				if err := tx.Create(&edge).Error; err != nil {
					return err
				}
				edges = append(edges, edge)
			}
			req.Groups = append(req.Groups, clone)
		}
		data, err := json.Marshal(req.Groups)
		if err != nil {
			return err
		}
		return tx.Model(&ws).Updates(map[string]any{"group_data": string(data), "group_revision": req.Revision + 1}).Error
	})
	if err != nil {
		a.fail(c, status, err)
		return
	}
	views := []nodeView{}
	for _, n := range created {
		v := nodeView{Node: n}
		if n.CurrentAssetID != nil {
			if asset, err := a.loadAsset(c.Request.Context(), *n.CurrentAssetID); err == nil {
				v.Asset = &asset
			}
		}
		views = append(views, v)
	}
	c.JSON(200, gin.H{"groups": req.Groups, "revision": req.Revision + 1, "nodes": views, "edges": edges})
}

func (a *API) downloadGroup(c *gin.Context) {
	wid, ok := idParam(c)
	if !ok {
		return
	}
	var ws domain.Workspace
	var nodes []domain.Node
	if a.DB.Where("id=? AND deleted_at IS NULL", wid).First(&ws).Error != nil || a.DB.Where("workspace_id=? AND deleted_at IS NULL", wid).Find(&nodes).Error != nil {
		c.Status(404)
		return
	}
	groups, err := readGroups(ws, nodes)
	if err != nil {
		a.fail(c, 500, err)
		return
	}
	assets := map[string]uint64{}
	for _, n := range nodes {
		if n.CurrentAssetID != nil {
			assets[strconv.FormatUint(n.ID, 10)] = *n.CurrentAssetID
		}
	}
	store := a.current().Store
	if store == nil {
		c.Status(503)
		return
	}
	for _, g := range groups {
		if g.ID != c.Param("group") {
			continue
		}
		var archive *zip.Writer
		for i, id := range g.IDs {
			if assets[id] == 0 {
				continue
			}
			asset, err := a.loadAsset(c.Request.Context(), assets[id])
			if err != nil || asset.StorageProvider != "local" {
				continue
			}
			f, _, err := store.Open(c.Request.Context(), asset.ObjectKey)
			if err != nil {
				a.fail(c, 500, err)
				return
			}
			if archive == nil {
				name := strings.NewReplacer("/", "_", "\\", "_", "\r", "_", "\n", "_").Replace(g.Name)
				c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name + ".zip"}))
				c.Header("Content-Type", "application/zip")
				archive = zip.NewWriter(c.Writer)
			}
			entry, err := archive.CreateHeader(&zip.FileHeader{Name: fmt.Sprintf("%02d_%d%s", i+1, asset.ID, filepath.Ext(asset.ObjectKey)), Method: zip.Store})
			if err == nil {
				_, err = io.Copy(entry, f)
			}
			f.Close()
			if err != nil {
				c.Error(err)
				return
			}
		}
		if archive != nil {
			if err := archive.Close(); err != nil {
				c.Error(err)
			}
			return
		}
	}
	c.Status(404)
}

// Keep the stored member order when appending references to a generation target.
func (a *API) connectGroup(c *gin.Context) {
	wid, ok := idParam(c)
	if !ok {
		return
	}
	var req struct {
		Target   string   `json:"target"`
		Sources  []string `json:"sources"`
		Revision uint64   `json:"revision"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.Sources) == 0 || len(req.Sources) > 50 {
		a.fail(c, 400, fmt.Errorf("请选择 1–50 个引用节点"))
		return
	}
	edges := []domain.Edge{}
	err := a.DB.Transaction(func(tx *gorm.DB) error {
		var ws domain.Workspace
		if err := tx.Where("id=? AND deleted_at IS NULL", wid).First(&ws).Error; err != nil {
			return err
		}
		if ws.GroupRevision != req.Revision {
			return fmt.Errorf("编组已更新，请刷新画布")
		}
		var nodes []domain.Node
		if err := tx.Where("workspace_id=? AND deleted_at IS NULL", wid).Find(&nodes).Error; err != nil {
			return err
		}
		groups, err := readGroups(ws, nodes)
		if err != nil {
			return err
		}
		ids := map[string]uint64{}
		for _, n := range nodes {
			ids[strconv.FormatUint(n.ID, 10)] = n.ID
		}
		target := ids[req.Target]
		if target == 0 {
			return fmt.Errorf("目标节点不存在")
		}
		selected := map[string]bool{}
		for _, id := range req.Sources {
			selected[id] = true
		}
		var existing []domain.Edge
		if err := tx.Where("workspace_id=? AND to_node_id=? AND deleted_at IS NULL", wid, target).Find(&existing).Error; err != nil {
			return err
		}
		for _, e := range existing {
			delete(selected, strconv.FormatUint(e.FromNodeID, 10))
		}
		for _, g := range groups {
			if g.ID != c.Param("group") {
				continue
			}
			for _, id := range g.IDs {
				if id == req.Target {
					return fmt.Errorf("请选择编组外的节点")
				}
				if selected[id] {
					edges = append(edges, domain.Edge{WorkspaceID: wid, FromNodeID: ids[id], ToNodeID: target})
				}
			}
		}
		if len(edges) != len(req.Sources) {
			return fmt.Errorf("引用节点已连接或不属于编组")
		}
		return tx.Create(&edges).Error
	})
	if err != nil {
		a.fail(c, 400, err)
		return
	}
	c.JSON(201, edges)
}
