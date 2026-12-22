package controller

import (
	"net/http"
	"sort"

	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
)

func GetChannelHealth(c *gin.Context) {
	cfg, err := model.ReadChannelHealthConfig()
	if err != nil {
		c.JSON(503, gin.H{"success": false, "message": "Channel health data is unavailable"})
		return
	}
	if !cfg.Enabled {
		c.JSON(200, gin.H{"success": true, "data": gin.H{"enabled": false, "rows": []any{}, "refresh_seconds": cfg.RefreshSeconds}})
		return
	}
	snapshot, err := model.CachedChannelHealth()
	if err != nil {
		c.JSON(503, gin.H{"success": false, "message": "Channel health data is unavailable"})
		return
	}
	visible := service.GetUserUsableGroups("")
	ratios := ratio_setting.GetGroupRatioCopy()
	rows := make([]model.ChannelHealthRow, 0, len(snapshot.Rows))
	groups := []gin.H{}
	names := make([]string, 0, len(visible))
	for name := range visible {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		label := visible[name]
		if label == "" {
			label = name
		}
		ratio, hasRatio := ratios[name]
		var ratioValue any
		if hasRatio {
			ratioValue = ratio
		}
		groups = append(groups, gin.H{"name": name, "label": label, "ratio": ratioValue, "display_model": cfg.DisplayModels[name]})
	}
	cfg.SortRows(snapshot.Rows)
	for _, row := range snapshot.Rows {
		if _, ok := visible[row.Group]; !ok {
			continue
		}
		if display := cfg.DisplayModels[row.Group]; display != "" {
			row.Model = display
		}
		rows = append(rows, row)
	}

	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{"enabled": true, "updated_at": snapshot.UpdatedAt, "captured_at": snapshot.CapturedAt, "next_update_at": snapshot.NextUpdateAt, "refreshing": snapshot.Refreshing, "last_refresh_failed": snapshot.LastRefreshFailed, "window_seconds": snapshot.WindowSeconds, "refresh_seconds": snapshot.RefreshSeconds, "rows": rows, "groups": groups, "platforms": cfg.VisiblePlatformsForGroups(groupVisibility(visible)), "source": "real_requests", "minimum_samples": cfg.MinimumSamples}})
}
func groupVisibility(visible map[string]string) map[string]bool {
	groups := make(map[string]bool, len(visible))
	for name := range visible {
		groups[name] = true
	}
	return groups
}

func GetChannelHealthConfig(c *gin.Context) {
	cfg, err := model.ReadChannelHealthConfig()
	if err != nil {
		c.JSON(503, gin.H{"success": false, "message": "Channel health configuration is unavailable"})
		return
	}
	c.JSON(200, gin.H{"success": true, "data": cfg})
}
func SetChannelHealthConfig(c *gin.Context) {
	var cfg model.ChannelHealthConfig
	if c.ShouldBindJSON(&cfg) != nil || cfg.Validate() != nil {
		c.JSON(400, gin.H{"success": false, "message": "Invalid channel health configuration"})
		return
	}
	if err := model.SaveChannelHealthConfig(cfg); err != nil {
		c.JSON(500, gin.H{"success": false, "message": "Failed to save channel health configuration"})
		return
	}
	c.JSON(200, gin.H{"success": true, "data": cfg})
}
