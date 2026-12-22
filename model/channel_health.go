package model

// Channel health adaptation for New API. The grouped card/timeline concept is
// informed by kiss-kedaya/sub2api at c33e30e158a3c7eed0ac11d6dac99762a53af00f.
// This implementation uses New API logs, routing abilities and native auth.
import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/signal"
	"slices"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const channelHealthOption = "ChannelHealthConfig"
const channelHealthLimit = 50000

// ChannelHealthPlatform changes presentation only; it grants no routing access.
type ChannelHealthPlatform struct {
	Name   string   `json:"name"`
	Groups []string `json:"groups"`
}

type ChannelHealthConfig struct {
	Enabled        bool                    `json:"enabled"`
	RefreshSeconds int                     `json:"refresh_seconds"`
	MinimumSamples int                     `json:"minimum_samples"`
	HealthyRate    float64                 `json:"healthy_rate"`
	WarningRate    float64                 `json:"warning_rate"`
	Groups         []string                `json:"groups"`
	Models         []string                `json:"models"`
	GroupModels    map[string][]string     `json:"group_models"`
	GroupOrder     []string                `json:"group_order"`
	Platforms      []ChannelHealthPlatform `json:"platforms"`
	DisplayModels  map[string]string       `json:"display_models"`
}

func DefaultChannelHealthConfig() ChannelHealthConfig {
	return ChannelHealthConfig{Enabled: true, RefreshSeconds: 60, MinimumSamples: 5, HealthyRate: 95, WarningRate: 80, Groups: []string{}, Models: []string{}, GroupModels: map[string][]string{}, DisplayModels: map[string]string{}}
}
func (c ChannelHealthConfig) Validate() error {
	if c.RefreshSeconds < 30 || c.RefreshSeconds > 300 || c.MinimumSamples < 1 || c.MinimumSamples > 1000 || math.IsNaN(c.HealthyRate) || math.IsNaN(c.WarningRate) || c.WarningRate < 0 || c.HealthyRate > 100 || c.WarningRate >= c.HealthyRate || len(c.Groups) > 100 || len(c.Models) > 500 {
		return errors.New("invalid channel health configuration")
	}
	if len(c.DisplayModels) > 100 {
		return errors.New("too many display model labels")
	}
	for group, display := range c.DisplayModels {
		if strings.TrimSpace(group) == "" || len(group) > 64 || len(display) > 255 {
			return errors.New("invalid display model label")
		}
	}
	if len(c.GroupModels) > 100 {
		return errors.New("too many group model rules")
	}
	if len(c.GroupOrder) > 100 {
		return errors.New("too many ordered groups")
	}
	if len(c.Platforms) > 50 {
		return errors.New("too many channel health platforms")
	}
	platformNames, platformGroups := map[string]bool{}, map[string]bool{}
	for _, platform := range c.Platforms {
		name := strings.TrimSpace(platform.Name)
		if name == "" || name != platform.Name || len(name) > 100 || name == "其他" || strings.EqualFold(name, "Other") || platformNames[name] || len(platform.Groups) > 100 {
			return errors.New("invalid channel health platform")
		}
		platformNames[name] = true
		for _, group := range platform.Groups {
			if strings.TrimSpace(group) == "" || len(group) > 64 || platformGroups[group] {
				return errors.New("invalid or duplicate platform group")
			}
			platformGroups[group] = true
		}
	}
	seenOrder := map[string]bool{}
	for _, group := range c.GroupOrder {
		if seenOrder[group] {
			return errors.New("duplicate ordered group")
		}
		if _, ok := c.GroupModels[group]; !ok {
			return errors.New("ordered group is not configured")
		}
		seenOrder[group] = true
	}
	for group, models := range c.GroupModels {
		if strings.TrimSpace(group) == "" || len(group) > 64 || len(models) > 500 {
			return errors.New("invalid group model rule")
		}
		for _, m := range models {
			if strings.TrimSpace(m) == "" || len(m) > 255 {
				return errors.New("invalid model in group rule")
			}
		}
	}
	for _, m := range c.Models {
		if strings.TrimSpace(m) == "" || len(m) > 255 {
			return errors.New("invalid channel health model")
		}
	}
	for _, g := range c.Groups {
		if strings.TrimSpace(g) == "" || len(g) > 64 {
			return errors.New("invalid channel health group")
		}
	}
	return nil
}

// VisiblePlatforms withholds group names that the public endpoint does not expose.
func (c ChannelHealthConfig) VisiblePlatforms(rows []ChannelHealthRow) []ChannelHealthPlatform {
	visible := map[string]bool{}
	for _, row := range rows {
		visible[row.Group] = true
	}
	return c.VisiblePlatformsForGroups(visible)
}

func (c ChannelHealthConfig) VisiblePlatformsForGroups(visible map[string]bool) []ChannelHealthPlatform {
	out := []ChannelHealthPlatform{}
	for _, platform := range c.Platforms {
		groups := []string{}
		for _, group := range platform.Groups {
			if visible[group] {
				groups = append(groups, group)
			}
		}
		if len(groups) > 0 {
			out = append(out, ChannelHealthPlatform{Name: platform.Name, Groups: groups})
		}
	}
	return out
}

// AllowsPair is a display filter, not a routing permission.
// Per-group rules override legacy global filters; absent groups hide.
func (c ChannelHealthConfig) AllowsPair(group, model string) bool {
	if len(c.GroupModels) > 0 {
		models, ok := c.GroupModels[group]
		return ok && (len(models) == 0 || slices.Contains(models, model))
	}
	return (len(c.Groups) == 0 || slices.Contains(c.Groups, group)) && (len(c.Models) == 0 || slices.Contains(c.Models, model))
}

func ReadChannelHealthConfig() (ChannelHealthConfig, error) {
	c := DefaultChannelHealthConfig()
	var row Option
	err := DB.Where(clause.Eq{Column: "key", Value: channelHealthOption}).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err = json.Unmarshal([]byte(row.Value), &c); err != nil {
		return c, err
	}
	if c.GroupModels == nil {
		c.GroupModels = map[string][]string{}
	}
	if c.DisplayModels == nil {
		c.DisplayModels = map[string]string{}
	}
	if c.Models == nil {
		c.Models = []string{}
	}
	if c.Groups == nil {
		c.Groups = []string{}
	}
	return c, c.Validate()
}
func SaveChannelHealthConfig(c ChannelHealthConfig) error {
	if err := c.Validate(); err != nil {
		return err
	}
	if c.GroupModels == nil {
		c.GroupModels = map[string][]string{}
	}
	if c.DisplayModels == nil {
		c.DisplayModels = map[string]string{}
	}
	if c.Models == nil {
		c.Models = []string{}
	}
	if c.Groups == nil {
		c.Groups = []string{}
	}
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	row := Option{Key: channelHealthOption, Value: string(b)}
	if err = DB.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "key"}}, DoUpdates: clause.AssignmentColumns([]string{"value"})}).Create(&row).Error; err != nil {
		return err
	}
	// Keep the last fresh snapshot while scheduling a rebuild. The public
	// controller reapplies current visibility rules, so hidden rows stay hidden.
	healthState.Lock()
	healthState.next = time.Time{}
	healthState.Unlock()
	return nil
}

type ChannelHealthMetric struct {
	SampleCount  int      `json:"sample_count"`
	SuccessCount int      `json:"success_count"`
	FailureCount int      `json:"failure_count"`
	SuccessRate  *float64 `json:"success_rate"`
	TTFTMs       *float64 `json:"ttft_ms"`
	DurationMs   *float64 `json:"duration_ms"`
	CacheRate    *float64 `json:"cache_rate"`
	Status       string   `json:"status"`
}
type ChannelHealthBucket struct {
	Start int64 `json:"start"`
	ChannelHealthMetric
}
type ChannelHealthRow struct {
	Group string `json:"group"`
	Model string `json:"model"`
	ChannelHealthMetric
	Buckets               []ChannelHealthBucket `json:"buckets"`
	LastSeen              int64                 `json:"last_seen"`
	LatestRequestAt       int64                 `json:"latest_request_at"`
	CacheRateSource       string                `json:"cache_rate_source,omitempty"`
	CacheBenchmarkRun     string                `json:"cache_benchmark_run,omitempty"`
	CacheBenchmarkAt      int64                 `json:"cache_benchmark_at,omitempty"`
	CacheBenchmarkSamples int                   `json:"cache_benchmark_samples,omitempty"`
	TTFTSamples           int                   `json:"ttft_samples"`
	CacheSamples          int                   `json:"cache_samples"`
	ExaminedSamples       int                   `json:"examined_samples"`
}
type ChannelHealthSnapshot struct {
	UpdatedAt         int64              `json:"updated_at"`
	CapturedAt        int64              `json:"captured_at"`
	NextUpdateAt      int64              `json:"next_update_at"`
	Refreshing        bool               `json:"refreshing"`
	LastRefreshFailed bool               `json:"last_refresh_failed"`
	WindowSeconds     int64              `json:"window_seconds"`
	RefreshSeconds    int                `json:"refresh_seconds"`
	Rows              []ChannelHealthRow `json:"rows"`
	Source            string             `json:"source"`
	LogOnly           bool               `json:"log_only"`
}
type ChannelHealthLog struct {
	Id           int
	CreatedAt    int64
	Type         int
	ModelName    string
	Group        string
	UseTime      int
	PromptTokens int
	RequestId    string
	Other        string
}
type ChannelHealthPair struct {
	Group string
	Model string
}

type healthAccumulator struct {
	success      int
	failure      int
	ttft         []float64
	durations    []float64
	cacheTokens  float64
	promptTokens float64
	cacheRates   []float64
}

func (a *healthAccumulator) add(l ChannelHealthLog) {
	if l.Type == LogTypeError {
		a.failure++
	} else {
		a.success++
	}
	if l.UseTime > 0 {
		a.durations = append(a.durations, float64(l.UseTime)*1000)
	}
	var meta struct {
		FRT   *float64 `json:"frt"`
		Cache *float64 `json:"cache_tokens"`
	}
	if json.Unmarshal([]byte(l.Other), &meta) != nil {
		return
	}
	if meta.FRT != nil && *meta.FRT >= 0 && *meta.FRT < 86400000 {
		a.ttft = append(a.ttft, *meta.FRT)
	}
	// Cache averages successful requests with strictly positive, valid read rates.
	if l.Type == LogTypeConsume {
		var stream struct {
			Stream struct {
				Status   string `json:"status"`
				Response string `json:"response_status"`
				End      string `json:"end_reason"`
			} `json:"stream_status"`
		}
		if json.Unmarshal([]byte(l.Other), &stream) == nil && stream.Stream.Status != "error" && stream.Stream.Response != "failed" && stream.Stream.Response != "incomplete" && stream.Stream.End != "error" {
			if cached, total, ok := channelHealthCacheInputWithZero(l, true); ok && cached > 0 {
				a.cacheRates = append(a.cacheRates, cached*100/total)
			}
		}
	}
}

// channelHealthCacheInput returns real input counts, never billing-weighted
// cache prices. A normalized explicit total wins; otherwise reconstruct only
// Anthropic-semantic logs. Do not infer semantics from model names or URL paths.
func channelHealthCacheInput(l ChannelHealthLog) (float64, float64, bool) {
	return channelHealthCacheInputWithZero(l, false)
}

func channelHealthCacheInputWithZero(l ChannelHealthLog, allowZero bool) (float64, float64, bool) {
	var meta struct {
		Cache      *float64 `json:"cache_tokens"`
		Total      *float64 `json:"input_tokens_total"`
		Write      *float64 `json:"cache_write_tokens"`
		Creation   *float64 `json:"cache_creation_tokens"`
		Creation5m *float64 `json:"cache_creation_tokens_5m"`
		Creation1h *float64 `json:"cache_creation_tokens_1h"`
		Semantic   string   `json:"usage_semantic"`
		Claude     bool     `json:"claude"`
		Admin      struct {
			LocalCount bool `json:"local_count_tokens"`
		} `json:"admin_info"`
	}
	if json.Unmarshal([]byte(l.Other), &meta) != nil || meta.Admin.LocalCount || meta.Cache == nil {
		return 0, 0, false
	}
	valid := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= 0 }
	cached := *meta.Cache
	anthropic := meta.Semantic == "anthropic" || (meta.Semantic == "" && meta.Claude)
	if !valid(cached) || (cached == 0 && !anthropic && !allowZero) || l.PromptTokens < 0 {
		return 0, 0, false
	}
	total := float64(l.PromptTokens)
	if meta.Total != nil {
		if !valid(*meta.Total) || *meta.Total <= 0 {
			return 0, 0, false
		}
		total = *meta.Total
	} else if anthropic {
		write := 0.0
		if meta.Write != nil {
			// Current logs already contain the canonical normalized write sum.
			write = *meta.Write
		} else if meta.Creation5m != nil || meta.Creation1h != nil {
			for _, part := range []*float64{meta.Creation5m, meta.Creation1h} {
				if part != nil {
					if !valid(*part) {
						return 0, 0, false
					}
					write += *part
				}
			}
			// Legacy splits can be incomplete; creation is a total, not additive.
			if meta.Creation != nil {
				if !valid(*meta.Creation) {
					return 0, 0, false
				}
				write = math.Max(write, *meta.Creation)
			}
		} else if meta.Creation != nil {
			write = *meta.Creation
		}
		if !valid(write) {
			return 0, 0, false
		}
		total += cached + write
	}
	if !valid(total) || total <= 0 || cached > total {
		return 0, 0, false
	}
	return cached, total, true
}

func (a *healthAccumulator) metric(c ChannelHealthConfig) ChannelHealthMetric {
	m := ChannelHealthMetric{Status: "unknown", SampleCount: a.success + a.failure, SuccessCount: a.success, FailureCount: a.failure}
	n := a.success + a.failure
	if n == 0 {
		return m
	}
	rate := float64(a.success) * 100 / float64(n)
	m.SuccessRate = &rate
	if n >= c.MinimumSamples {
		m.Status = "critical"
		if rate >= c.HealthyRate {
			m.Status = "healthy"
		} else if rate >= c.WarningRate {
			m.Status = "warning"
		}
	}
	if len(a.ttft) > 0 {
		sum := 0.0
		for _, v := range a.ttft {
			sum += v
		}
		mean := sum / float64(len(a.ttft))
		m.TTFTMs = &mean
	}
	if len(a.durations) > 0 {
		sum := 0.0
		for _, v := range a.durations {
			sum += v
		}
		v := sum / float64(len(a.durations))
		m.DurationMs = &v
	}
	if len(a.cacheRates) > 0 {
		sum := 0.0
		for _, v := range a.cacheRates {
			sum += v
		}
		mean := sum / float64(len(a.cacheRates))
		m.CacheRate = &mean
	}

	return m
}

// BuildChannelHealth aggregates all models in each group and collapses retries
// into one client outcome. Anonymous records remain independent.
func BuildChannelHealth(logs []ChannelHealthLog, pairs []ChannelHealthPair, now int64, c ChannelHealthConfig) ChannelHealthSnapshot {
	return buildChannelHealthThrough(logs, pairs, now, now-86400, c)
}

// Snapshots retain 24 hourly buckets; production captures use completed hours only.
func buildChannelHealthThrough(logs []ChannelHealthLog, pairs []ChannelHealthPair, now, start int64, c ChannelHealthConfig) ChannelHealthSnapshot {
	const window int64 = 86400
	const width int64 = 3600
	const slots = 24
	type identity struct{ group, id string }
	dedup := map[identity]ChannelHealthLog{}
	for _, l := range logs {
		if l.CreatedAt < start || l.CreatedAt >= now || (l.Type != LogTypeConsume && l.Type != LogTypeError) {
			continue
		}
		id := l.RequestId
		if id == "" {
			id = fmt.Sprintf("legacy:%d", l.Id)
		} else {
			id = "request:" + id
		}
		k := identity{l.Group, id}
		old, ok := dedup[k]
		if !ok || (l.Type == LogTypeConsume && old.Type != LogTypeConsume) || (l.Type == old.Type && (l.CreatedAt > old.CreatedAt || (l.CreatedAt == old.CreatedAt && l.Id > old.Id))) {
			dedup[k] = l
		}
	}
	type aggregate struct {
		all     healthAccumulator
		buckets [slots]healthAccumulator
		last    int64
		latest  *ChannelHealthLog
		recent  []ChannelHealthLog
	}
	groups := map[string]*aggregate{}
	modelsByGroup := map[string][]string{}
	for _, p := range pairs {
		if p.Group == "" || p.Model == "" {
			continue
		}
		if _, ok := groups[p.Group]; !ok {
			groups[p.Group] = &aggregate{}
		}
		if !slices.Contains(modelsByGroup[p.Group], p.Model) {
			modelsByGroup[p.Group] = append(modelsByGroup[p.Group], p.Model)
		}
	}
	for group := range modelsByGroup {
		sort.Strings(modelsByGroup[group])
	}
	for _, l := range dedup {
		a, ok := groups[l.Group]
		if !ok {
			continue
		}
		a.all.add(l)
		a.recent = append(a.recent, l)
		i := int((l.CreatedAt - start) / width)
		if i >= 0 && i < slots {
			a.buckets[i].add(l)
		}
		if a.latest == nil || l.CreatedAt > a.latest.CreatedAt || (l.CreatedAt == a.latest.CreatedAt && l.Id > a.latest.Id) {
			copy := l
			a.latest = &copy
			a.last = l.CreatedAt
		}
	}
	out := ChannelHealthSnapshot{UpdatedAt: now, WindowSeconds: window, RefreshSeconds: c.RefreshSeconds, Rows: []ChannelHealthRow{}, Source: "real_requests", LogOnly: true}
	for group, a := range groups {
		display := c.DisplayModels[group]
		if display == "" && len(modelsByGroup[group]) > 0 {
			display = modelsByGroup[group][0]
		}
		row := ChannelHealthRow{Group: group, Model: display, ChannelHealthMetric: a.all.metric(c), Buckets: make([]ChannelHealthBucket, slots), LastSeen: a.last}
		if a.latest != nil {
			row.LatestRequestAt = a.latest.CreatedAt
		}
		for i := range slots {
			row.Buckets[i] = ChannelHealthBucket{Start: start + int64(i)*width, ChannelHealthMetric: a.buckets[i].metric(c)}
		}
		// The card shows the full 24-hour aggregate. Timeline segments show each hour.
		row.ChannelHealthMetric = a.all.metric(c)
		row.TTFTSamples = len(a.buckets[slots-1].ttft)
		row.CacheSamples = len(a.buckets[slots-1].cacheRates)
		row.ExaminedSamples = row.SampleCount
		row.CacheRateSource = "hour_all_positive_request_mean"
		out.Rows = append(out.Rows, row)
	}
	c.SortRows(out.Rows)
	return out
}

// channelHealthDisplaySamples examines at most ten newest deduplicated requests.
// Latency and cache are sampled independently: missing latency must not discard
// reliable cache usage. Positive samples win; explicit zeros are a fallback,
// while missing/invalid values and failed requests never become synthetic zeros.
func channelHealthDisplaySamples(logs []ChannelHealthLog) (*float64, *float64, int, int, int) {
	sort.Slice(logs, func(i, j int) bool {
		if logs[i].CreatedAt != logs[j].CreatedAt {
			return logs[i].CreatedAt > logs[j].CreatedAt
		}
		return logs[i].Id > logs[j].Id
	})
	if len(logs) > 10 {
		logs = logs[:10]
	}
	latency := []float64{}
	cacheRead, cacheTotal := 0.0, 0.0
	cacheCount := 0
	zeroLatency, zeroCache := false, false
	examined := 0
	for _, l := range logs {
		if len(latency) >= 3 && cacheCount >= 3 {
			break
		}
		examined++
		if l.Type != LogTypeConsume {
			continue
		}
		var meta struct {
			FRT    *float64 `json:"frt"`
			Stream struct {
				Status   string `json:"status"`
				Response string `json:"response_status"`
				End      string `json:"end_reason"`
			} `json:"stream_status"`
		}
		if json.Unmarshal([]byte(l.Other), &meta) != nil {
			continue
		}
		if meta.Stream.Status == "error" || meta.Stream.Response == "failed" || meta.Stream.Response == "incomplete" || meta.Stream.End == "error" {
			continue
		}
		if len(latency) < 3 && meta.FRT != nil && *meta.FRT >= 0 && *meta.FRT < 86400000 {
			if *meta.FRT == 0 {
				zeroLatency = true
			} else {
				latency = append(latency, *meta.FRT)
			}
		}
		if cacheCount < 3 {
			if read, total, ok := channelHealthCacheInputWithZero(l, true); ok {
				if read == 0 {
					zeroCache = true
				} else {
					cacheRead += read
					cacheTotal += total
					cacheCount++
				}
			}
		}
	}
	var ttft, cache *float64
	if len(latency) > 0 {
		sort.Float64s(latency)
		v := latency[len(latency)/2]
		if len(latency)%2 == 0 {
			v = (v + latency[len(latency)/2-1]) / 2
		}
		ttft = &v
	} else if zeroLatency {
		v := 0.0
		ttft = &v
	}
	if cacheCount > 0 {
		v := cacheRead * 100 / cacheTotal
		cache = &v
	} else if zeroCache {
		v := 0.0
		cache = &v
	}
	return ttft, cache, len(latency), cacheCount, examined
}

// channelHealthHourCacheRate averages all positive valid per-request read rates
// in [end-3600,end). The caller supplies deduplicated logs; no sample-count cap.
// An hour with no positive samples is unknown, never a synthetic zero.
func channelHealthHourCacheRate(logs []ChannelHealthLog, end int64) (*float64, int) {
	sum := 0.0
	count := 0
	for _, l := range logs {
		if l.CreatedAt < end-3600 || l.CreatedAt >= end || l.Type != LogTypeConsume {
			continue
		}
		var meta struct {
			Stream struct {
				Status   string `json:"status"`
				Response string `json:"response_status"`
				End      string `json:"end_reason"`
			} `json:"stream_status"`
		}
		if json.Unmarshal([]byte(l.Other), &meta) != nil {
			continue
		}
		if meta.Stream.Status == "error" || meta.Stream.Response == "failed" || meta.Stream.Response == "incomplete" || meta.Stream.End == "error" {
			continue
		}
		read, total, ok := channelHealthCacheInputWithZero(l, true)
		if !ok || read <= 0 {
			continue
		}
		sum += read * 100 / total
		count++
	}
	if count == 0 {
		return nil, 0
	}
	mean := sum / float64(count)
	return &mean, count
}

// SortRows applies persisted group order and per-group model selection order.
// Legacy groups and all-model groups use a deterministic lexical fallback.
func (c ChannelHealthConfig) SortRows(rows []ChannelHealthRow) {
	groupRank := map[string]int{}
	for _, group := range c.GroupOrder {
		if _, ok := groupRank[group]; !ok {
			groupRank[group] = len(groupRank)
		}
	}
	remaining := make([]string, 0, len(c.GroupModels))
	for group := range c.GroupModels {
		if _, ok := groupRank[group]; !ok {
			remaining = append(remaining, group)
		}
	}
	sort.Strings(remaining)
	for _, group := range remaining {
		groupRank[group] = len(groupRank)
	}
	modelRank := map[string]map[string]int{}
	for group, models := range c.GroupModels {
		ranks := map[string]int{}
		for _, name := range models {
			if _, ok := ranks[name]; !ok {
				ranks[name] = len(ranks)
			}
		}
		modelRank[group] = ranks
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.Group != b.Group {
			ai, aok := groupRank[a.Group]
			bi, bok := groupRank[b.Group]
			if aok != bok {
				return aok
			}
			if aok && ai != bi {
				return ai < bi
			}
			return a.Group < b.Group
		}
		ai, aok := modelRank[a.Group][a.Model]
		bi, bok := modelRank[b.Group][b.Model]
		if aok != bok {
			return aok
		}
		if aok && ai != bi {
			return ai < bi
		}
		return a.Model < b.Model
	})
}

var healthState = struct {
	sync.Mutex
	data       *ChannelHealthSnapshot
	next       time.Time
	err        error
	refreshing bool
}{}

// Refresh once at each whole hour. Readers retain the previous immutable
// snapshot during collection, and failed refreshes never erase it.
func RefreshChannelHealth() { refreshChannelHealth(false) }
func refreshChannelHealth(manual bool) {
	nowTime := time.Now()
	boundary := nowTime.Truncate(time.Hour)
	healthState.Lock()
	if healthState.refreshing || (!manual && nowTime.Before(healthState.next)) {
		healthState.Unlock()
		return
	}
	healthState.refreshing = true
	healthState.next = boundary.Add(time.Hour)
	healthState.Unlock()
	var snapshot *ChannelHealthSnapshot
	var refreshErr error
	disabled := false
	defer func() {
		healthState.Lock()
		defer healthState.Unlock()
		healthState.refreshing = false
		healthState.err = refreshErr
		if disabled {
			healthState.data = nil
		}
		if snapshot != nil {
			healthState.data = snapshot
			healthState.next = boundary.Add(time.Hour)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	cfg, err := ReadChannelHealthConfig()
	if err != nil {
		refreshErr = err
		return
	}
	if !cfg.Enabled {
		disabled = true
		healthState.Lock()
		healthState.next = boundary.Add(time.Hour)
		healthState.Unlock()
		return
	}
	var abilities []struct {
		Group string
		Model string
	}
	err = DB.WithContext(ctx).Model(&Ability{}).Select(commonGroupCol+", model").Where("enabled = ?", true).Distinct().Scan(&abilities).Error
	if err != nil {
		refreshErr = err
		return
	}
	pairs := make([]ChannelHealthPair, 0, len(abilities))
	for _, a := range abilities {
		pairs = append(pairs, ChannelHealthPair{a.Group, a.Model})
	}
	now := boundary.Unix()
	start := now - 86400
	// Manual refresh rebuilds completed hours too, so cards never use a partial hour.
	var logs []ChannelHealthLog
	query := LOG_DB.WithContext(ctx).Model(&Log{}).Select("id, created_at, type, model_name, "+commonGroupCol+", use_time, prompt_tokens, request_id, other").Where("created_at >= ? AND created_at < ? AND type IN ?", start, now, []int{LogTypeConsume, LogTypeError})

	err = query.Order("created_at DESC, id DESC").Scan(&logs).Error
	if err != nil {
		refreshErr = err
		return
	}
	result := buildChannelHealthThrough(logs, pairs, now, start, cfg)
	result.RefreshSeconds = 3600
	result.UpdatedAt = boundary.Unix()
	result.CapturedAt = time.Now().Unix()
	result.NextUpdateAt = boundary.Add(time.Hour).Unix()
	snapshot = &result
}
func CachedChannelHealth() (*ChannelHealthSnapshot, error) {
	healthState.Lock()
	defer healthState.Unlock()
	if healthState.data == nil {
		if healthState.err != nil {
			return nil, healthState.err
		}
		return nil, errors.New("channel health snapshot is not ready")
	}
	s := *healthState.data
	s.Rows = append([]ChannelHealthRow(nil), s.Rows...)
	s.Refreshing = healthState.refreshing
	s.LastRefreshFailed = healthState.err != nil
	// The explicit snapshot timestamp remains visible; old results are retained
	// on refresh failures instead of silently pretending to have a newer time.
	return &s, nil
}
func StartChannelHealthMonitor() {
	// Local operator-only refresh: no public endpoint, no API authentication
	// exception, and no model calls. Docker access is required to send USR1.
	manual := make(chan os.Signal, 1)
	signal.Notify(manual, syscall.SIGUSR1)
	go func() {
		for range manual {
			refreshChannelHealth(true)
		}
	}()
	go func() {
		RefreshChannelHealth()
		for {
			next := time.Now().Truncate(time.Hour).Add(time.Hour)
			timer := time.NewTimer(time.Until(next))
			<-timer.C
			RefreshChannelHealth()
		}
	}()
}
