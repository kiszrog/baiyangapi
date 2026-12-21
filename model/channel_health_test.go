package model

import (
	"encoding/json"
 "fmt"
 "errors"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestChannelHealthGroupIsolationAndRetry(t *testing.T) {
	now := int64(200000)
	cfg := DefaultChannelHealthConfig()
	cfg.MinimumSamples = 1
	pairs := []ChannelHealthPair{{"cheap", "same"}, {"stable", "same"}, {"empty", "same"}}
	logs := []ChannelHealthLog{
		{Id: 1, CreatedAt: now - 10, Type: LogTypeError, Group: "cheap", ModelName: "same", RequestId: "retry"},
		{Id: 2, CreatedAt: now - 9, Type: LogTypeConsume, Group: "cheap", ModelName: "same", RequestId: "retry", PromptTokens: 100, Other: `{"frt":1200,"cache_tokens":50}`, UseTime: 2},
		{Id: 3, CreatedAt: now - 8, Type: LogTypeError, Group: "stable", ModelName: "same", RequestId: "retry"},
		{Id: 4, CreatedAt: now - 7, Type: LogTypeError, Group: "stable", ModelName: "same", RequestId: "retry"},
		{Id: 5, CreatedAt: now - 90000, Type: LogTypeError, Group: "cheap", ModelName: "same", RequestId: "old"},
	}
	s := BuildChannelHealth(logs, pairs, now, cfg)
	for _, r := range s.Rows {
		switch r.Group {
		case "cheap":
			if *r.SuccessRate != 100 || r.Status != "healthy" || *r.TTFTMs != 1200 || *r.DurationMs != 2000 || *r.CacheRate != 50 {
				t.Fatalf("cheap: %+v", r)
			}
		case "stable":
			if *r.SuccessRate != 0 || r.Status != "critical" {
				t.Fatalf("stable: %+v", r)
			}
		case "empty":
			if r.SuccessRate != nil || r.Status != "unknown" {
				t.Fatalf("empty: %+v", r)
			}
		}
		if len(r.Buckets) != 24 {
			t.Fatal("timeline length")
		}
	}
	b, _ := json.Marshal(s)
	for _, sensitive := range []string{"request_id", "channel_id", "api_key", "prompt_tokens"} {
		if strings.Contains(string(b), sensitive) {
			t.Fatal("private field", sensitive)
		}
	}
}
func TestChannelHealthUnknownAndMissingMetrics(t *testing.T) {
	cfg := DefaultChannelHealthConfig()
	now := int64(200000)
	logs := []ChannelHealthLog{{Id: 1, CreatedAt: now - 10, Type: LogTypeConsume, Group: "a", ModelName: "image", Other: `{broken`}}
	s := BuildChannelHealth(logs, []ChannelHealthPair{{"a", "image"}}, now, cfg)
	r := s.Rows[0]
	if *r.SuccessRate != 100 || r.Status != "unknown" || r.CacheRate != nil || r.TTFTMs != nil || r.DurationMs != nil {
		t.Fatalf("unexpected metrics: %+v", r)
	}
	// Zero output tokens do not turn a billed image/embedding call into failure.
}
func TestChannelHealthConfigValidation(t *testing.T) {
	c := DefaultChannelHealthConfig()
	if c.Validate() != nil {
		t.Fatal("default invalid")
	}
	c.WarningRate = 99
	if c.Validate() == nil {
		t.Fatal("threshold order")
	}
}

func TestChannelHealthLegacyAndWeightedCache(t *testing.T) {
	cfg := DefaultChannelHealthConfig()
	cfg.MinimumSamples = 1
	now := int64(200000)
	logs := []ChannelHealthLog{
		{Id: 1, CreatedAt: now - 3, Type: LogTypeConsume, Group: "a", ModelName: "m", PromptTokens: 100, Other: `{"cache_tokens":90,"frt":1000}`},
		{Id: 2, CreatedAt: now - 2, Type: LogTypeConsume, Group: "a", ModelName: "m", PromptTokens: 900, Other: `{"cache_tokens":90,"frt":3000}`},
		{Id: 3, CreatedAt: now - 1, Type: LogTypeError, Group: "a", ModelName: "m"},
	}
	r := BuildChannelHealth(logs, []ChannelHealthPair{{"a", "m"}}, now, cfg).Rows[0]
	if *r.SuccessRate < 66.6 || *r.SuccessRate > 66.7 || *r.CacheRate != 50 || *r.TTFTMs != 2000 {
		t.Fatalf("weighted metrics: %+v", r)
	}
}

func TestChannelHealthCacheRateExcludesZeroUsage(t *testing.T) {
	for _, tc := range []struct {
		name     string
		positive bool
	}{
		{name: "mixed cache usage", positive: true},
		{name: "no positive cache usage"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := DefaultChannelHealthConfig()
			cfg.MinimumSamples = 1
			now := int64(200000)
			logs := []ChannelHealthLog{
				{Id: 1, CreatedAt: now - 10, Type: LogTypeConsume, Group: "a", ModelName: "m", PromptTokens: 9000, Other: `{"cache_tokens":0,"frt":1000}`, UseTime: 2},
			}
			if tc.positive {
				logs = append(logs,
					ChannelHealthLog{Id: 2, CreatedAt: now - 9, Type: LogTypeConsume, Group: "a", ModelName: "m", PromptTokens: 100, Other: `{"cache_tokens":90,"frt":3000}`, UseTime: 4},
					ChannelHealthLog{Id: 3, CreatedAt: now - 8, Type: LogTypeConsume, Group: "a", ModelName: "m", PromptTokens: 900, Other: `{"cache_tokens":90,"frt":5000}`, UseTime: 6},
				)
			}
			snapshot := BuildChannelHealth(logs, []ChannelHealthPair{{"a", "m"}}, now, cfg)
			require.Len(t, snapshot.Rows, 1)
			row := snapshot.Rows[0]
			require.NotNil(t, row.SuccessRate)
			assert.Equal(t, float64(100), *row.SuccessRate)
			assert.Equal(t, "healthy", row.Status)
			require.Len(t, row.Buckets, 24)
			require.NotNil(t, row.TTFTMs)
			require.NotNil(t, row.DurationMs)
			if tc.positive {
				require.NotNil(t, row.CacheRate)
				assert.Equal(t, float64(50), *row.CacheRate)
				require.NotNil(t, row.Buckets[23].CacheRate)
				assert.Equal(t, float64(50), *row.Buckets[23].CacheRate)
				assert.Equal(t, float64(3000), *row.TTFTMs)
				assert.Equal(t, float64(4000), *row.DurationMs)
				assert.Equal(t, float64(4000), *row.Buckets[23].DurationMs)
			} else {
				assert.Nil(t, row.CacheRate)
				assert.Nil(t, row.Buckets[23].CacheRate)
				assert.Equal(t, float64(1000), *row.TTFTMs)
				assert.Equal(t, float64(2000), *row.DurationMs)
			}
		})
	}
}

func TestChannelHealthDatabaseAndConfigRoundtrip(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	oldDB, oldLog, oldType := DB, LOG_DB, common.MainDatabaseType()
	DB, LOG_DB = db, db
	common.SetMainDatabaseType(common.DatabaseTypeSQLite)
	initCol()
	t.Cleanup(func() {
		DB, LOG_DB = oldDB, oldLog
		common.SetMainDatabaseType(oldType)
		initCol()
		healthState.Lock()
		healthState.data = nil
		healthState.next = time.Time{}
		healthState.err = nil
		healthState.Unlock()
	})
	if err = db.AutoMigrate(&Option{}, &Ability{}, &Log{}); err != nil {
		t.Fatal(err)
	}
	cfg, err := ReadChannelHealthConfig()
	if err != nil || cfg.MinimumSamples != 5 {
		t.Fatalf("default config: %+v %v", cfg, err)
	}
	cfg.MinimumSamples = 1
	cfg.Groups = []string{"a"}
	cfg.Models = []string{"m"}
	cfg.GroupModels = map[string][]string{"a": {"m"}}
	cfg.GroupOrder = []string{"a"}
	if err = SaveChannelHealthConfig(cfg); err != nil {
		t.Fatal(err)
	}
	loaded, err := ReadChannelHealthConfig()
	if err != nil || len(loaded.GroupOrder) != 1 || loaded.GroupOrder[0] != "a" || loaded.MinimumSamples != 1 || len(loaded.Groups) != 1 || len(loaded.Models) != 1 || loaded.Models[0] != "m" || len(loaded.GroupModels["a"]) != 1 {
		t.Fatal("config roundtrip", err)
	}
	a := Ability{Group: "a", Model: "m", ChannelId: 1, Enabled: true}
	if err = db.Create(&a).Error; err != nil {
		t.Fatal(err)
	}
	l := Log{CreatedAt: time.Now().Truncate(time.Hour).Unix() - 60, Group: "a", ModelName: "m", Type: LogTypeConsume, RequestId: "test", UseTime: 2, PromptTokens: 100, Other: `{"frt":500,"cache_tokens":25}`}
	if err = db.Create(&l).Error; err != nil {
		t.Fatal(err)
	}
	RefreshChannelHealth()
	s, err := CachedChannelHealth()
	if err != nil || len(s.Rows) != 1 {
		t.Fatalf("snapshot query: %+v %v", s, err)
	}
	if *s.Rows[0].SuccessRate != 100 || *s.Rows[0].CacheRate != 25 {
		t.Fatal("database metrics", s.Rows[0])
	}
	cfg.Enabled = false
	if err = SaveChannelHealthConfig(cfg); err != nil {
		t.Fatal(err)
	}
	RefreshChannelHealth()
	if _, err = CachedChannelHealth(); err == nil {
		t.Fatal("disabled monitor leaked old snapshot")
	}
}

func TestChannelHealthModelAllowlist(t *testing.T) {
	cfg := DefaultChannelHealthConfig()
	if err := json.Unmarshal([]byte(`{"models":["gpt-6.1-sol"]}`), &cfg); err != nil {
		t.Fatal(err)
	}
	pairs := []ChannelHealthPair{{"a", "gpt-6.1-sol"}, {"b", "gpt-6.1-sol"}, {"a", "gpt-5.6"}}
	result := BuildChannelHealth(nil, pairs, 200000, cfg)
	if len(result.Rows) != 2 {
		t.Fatalf("expected only selected model across groups, got %d rows", len(result.Rows))
	}
	for _, r := range result.Rows {
		if r.Model != "gpt-6.1-sol" {
			t.Fatalf("unselected model leaked: %s", r.Model)
		}
	}
	encoded, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"models":["gpt-6.1-sol"]`) {
		t.Fatal("model selection not serialized", string(encoded))
	}
	if err = json.Unmarshal([]byte(`{"models":[]}`), &cfg); err != nil {
		t.Fatal(err)
	}
	if len(BuildChannelHealth(nil, pairs, 200000, cfg).Rows) != 3 {
		t.Fatal("empty model list must show all models")
	}
}

func TestChannelHealthGroupModelRules(t *testing.T) {
	cfg := DefaultChannelHealthConfig()
	if err := json.Unmarshal([]byte(`{"group_models":{"a":["same"],"b":["other"],"c":[]}}`), &cfg); err != nil {
		t.Fatal(err)
	}
	pairs := []ChannelHealthPair{{"a", "same"}, {"a", "other"}, {"b", "same"}, {"b", "other"}, {"c", "same"}, {"hidden", "same"}}
	rows := BuildChannelHealth(nil, pairs, 200000, cfg).Rows
	if len(rows) != 3 {
		t.Fatalf("want 3 selected pairs, got %+v", rows)
	}
	for _, r := range rows {
		if r.Group == "hidden" || (r.Group == "a" && r.Model != "same") || (r.Group == "b" && r.Model != "other") {
			t.Fatalf("wrong pair: %+v", r)
		}
	}
	encoded, _ := json.Marshal(cfg)
	if !strings.Contains(string(encoded), `"group_models"`) {
		t.Fatal("rules not persisted")
	}
}

func TestChannelHealthSaveKeepsSnapshotAvailable(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	previousDB := DB
	DB = db
	healthState.Lock()
	previousData, previousNext, previousErr := healthState.data, healthState.next, healthState.err
	healthState.data = &ChannelHealthSnapshot{UpdatedAt: time.Now().Unix(), RefreshSeconds: 60, Rows: []ChannelHealthRow{{Group: "default", Model: "m"}}}
	healthState.next = time.Now().Add(time.Minute)
	healthState.err = nil
	healthState.Unlock()
	t.Cleanup(func() {
		DB = previousDB
		healthState.Lock()
		healthState.data, healthState.next, healthState.err = previousData, previousNext, previousErr
		healthState.Unlock()
	})
	if err = db.AutoMigrate(&Option{}); err != nil {
		t.Fatal(err)
	}
	cfg := DefaultChannelHealthConfig()
	cfg.GroupModels = map[string][]string{"default": {"m"}}
	if err = SaveChannelHealthConfig(cfg); err != nil {
		t.Fatal(err)
	}
	snapshot, err := CachedChannelHealth()
	if err != nil {
		t.Fatalf("saving valid settings made the public snapshot unavailable: %v", err)
	}
	if len(snapshot.Rows) != 1 {
		t.Fatal("snapshot unexpectedly discarded")
	}
	healthState.Lock()
	defer healthState.Unlock()
	if !healthState.next.IsZero() {
		t.Fatal("save must schedule immediate refresh")
	}
}

func TestChannelHealthConfiguredDisplayOrder(t *testing.T) {
	cfg := DefaultChannelHealthConfig()
	if err := json.Unmarshal([]byte(`{"group_order":["vip","2","default"],"group_models":{"default":["z","a"],"2":["second","first"],"vip":[]}}`), &cfg); err != nil {
		t.Fatal(err)
	}
	rows := BuildChannelHealth(nil, []ChannelHealthPair{{"default", "a"}, {"2", "first"}, {"vip", "z"}, {"default", "z"}, {"2", "second"}, {"vip", "a"}}, 200000, cfg).Rows
	want := []ChannelHealthPair{{"vip", "a"}, {"vip", "z"}, {"2", "second"}, {"2", "first"}, {"default", "z"}, {"default", "a"}}
	for i, p := range want {
		if rows[i].Group != p.Group || rows[i].Model != p.Model {
			t.Fatalf("at %d: want %+v got %+v", i, p, rows[i])
		}
	}
	// Current configuration order must also reorder an older cached snapshot.
	if err := json.Unmarshal([]byte(`{"group_order":["default","2","vip"]}`), &cfg); err != nil {
		t.Fatal(err)
	}
	cfg.SortRows(rows)
	if rows[0].Group != "default" || rows[0].Model != "z" {
		t.Fatalf("old snapshot not reordered: %+v", rows)
	}
	cfg.GroupOrder = []string{"default", "default"}
	if cfg.Validate() == nil {
		t.Fatal("duplicate group order must be rejected")
	}
	cfg.GroupOrder = []string{"missing"}
	if cfg.Validate() == nil {
		t.Fatal("unconfigured order group must be rejected")
	}
}

func TestChannelHealthHourlyBucketBoundary(t *testing.T) {
	cfg := DefaultChannelHealthConfig()
	cfg.MinimumSamples = 1
	now := int64(200000)
	start := now - 86400
	logs := []ChannelHealthLog{{Id: 1, CreatedAt: start + 3599, Type: LogTypeConsume, Group: "a", ModelName: "m"}, {Id: 2, CreatedAt: start + 3600, Type: LogTypeError, Group: "a", ModelName: "m"}, {Id: 3, CreatedAt: now - 1, Type: LogTypeConsume, Group: "a", ModelName: "m"}}
	row := BuildChannelHealth(logs, []ChannelHealthPair{{"a", "m"}}, now, cfg).Rows[0]
	if len(row.Buckets) != 24 {
		t.Fatal("expected 24 hourly buckets")
	}
	for i, b := range row.Buckets {
		if b.Start != start+int64(i)*3600 {
			t.Fatalf("bucket %d has wrong start", i)
		}
	}
	if row.Buckets[0].Status != "healthy" || row.Buckets[1].Status != "critical" || row.Buckets[23].Status != "healthy" || row.Buckets[2].Status != "unknown" {
		t.Fatal("hour boundary or empty interval incorrect")
	}
}

func TestChannelHealthPlatformValidation(t *testing.T) {
 cfg := DefaultChannelHealthConfig()
 cfg.Platforms = []ChannelHealthPlatform{{Name:"OpenAI", Groups:[]string{"gpt"}}, {Name:"Anthropic", Groups:[]string{"claude"}}}
 require.NoError(t,cfg.Validate())
 for _, platforms := range [][]ChannelHealthPlatform{
  {{Name:"",Groups:[]string{"a"}}},
  {{Name:"Other"}}, {{Name:"其他"}},
  {{Name:"OpenAI"},{Name:"OpenAI"}},
  {{Name:"A",Groups:[]string{"same"}}, {Name:"B",Groups:[]string{"same"}}},
  {{Name:"A",Groups:[]string{"a","a"}}},
 } { cfg.Platforms=platforms;require.Error(t,cfg.Validate()) }
}
func TestChannelHealthVisiblePlatforms(t *testing.T) {
 cfg := DefaultChannelHealthConfig()
 cfg.Platforms=[]ChannelHealthPlatform{{Name:"OpenAI",Groups:[]string{"public","private"}},{Name:"Hidden",Groups:[]string{"secret"}}}
 visible:=cfg.VisiblePlatforms([]ChannelHealthRow{{Group:"public"}})
 require.Equal(t,[]ChannelHealthPlatform{{Name:"OpenAI",Groups:[]string{"public"}}},visible)
 require.Equal(t,[]string{"public","private"},cfg.Platforms[0].Groups)
 // Platform membership changes only layout, never visibility or existing metrics.
 require.True(t,cfg.AllowsPair("unassigned","model"))
 cfg.GroupModels=map[string][]string{"public":{"selected"}}
 require.False(t,cfg.AllowsPair("private","selected"))
 require.False(t,cfg.AllowsPair("public","other-model"))
}

func TestChannelHealthCacheUsageSemantics(t *testing.T) {
	tests := []struct {
		name   string
		prompt int
		meta   string
		total  float64
		valid  bool
	}{
		{"openai already includes cache", 10000, `{"cache_tokens":4096,"cache_creation_tokens":1000}`, 10000, true},
		{"anthropic reads and writes", 8, `{"usage_semantic":"anthropic","cache_tokens":8606,"cache_write_tokens":399,"cache_creation_tokens":392}`, 9013, true},
		{"anthropic legacy marker", 8, `{"claude":true,"cache_tokens":8606,"cache_creation_tokens":399}`, 9013, true},
		{"explicit total takes priority", 8, `{"usage_semantic":"anthropic","cache_tokens":8000,"cache_write_tokens":1000,"input_tokens_total":10000}`, 10000, true},
		{"zero ordinary input valid", 0, `{"usage_semantic":"anthropic","cache_tokens":8000,"cache_write_tokens":1000}`, 9000, true},
		{"legacy split not double counted", 8, `{"usage_semantic":"anthropic","cache_tokens":8000,"cache_creation_tokens":300,"cache_creation_tokens_5m":200,"cache_creation_tokens_1h":100}`, 8308, true},
		{"legacy incomplete split", 8, `{"usage_semantic":"anthropic","cache_tokens":8000,"cache_creation_tokens":300,"cache_creation_tokens_5m":100}`, 8308, true},
		{"no inference from model", 8, `{"cache_tokens":8000}`, 0, false},
		{"explicit non-anthropic beats legacy", 8, `{"usage_semantic":"openai","claude":true,"cache_tokens":8000}`, 0, false},
		{"zero cache excluded", 10000, `{"cache_tokens":0}`, 0, false},
		{"missing cache excluded", 10000, `{}`, 0, false},
		{"local estimates excluded", 10000, `{"cache_tokens":4096,"admin_info":{"local_count_tokens":true}}`, 0, false},
		{"negative cached excluded", 10000, `{"cache_tokens":-1}`, 0, false},
		{"negative write excluded", 8, `{"usage_semantic":"anthropic","cache_tokens":8000,"cache_write_tokens":-1}`, 0, false},
		{"negative split excluded", 8, `{"usage_semantic":"anthropic","cache_tokens":8000,"cache_creation_tokens_5m":-1}`, 0, false},
		{"invalid explicit total", 10000, `{"cache_tokens":4096,"input_tokens_total":0}`, 0, false},
		{"cache exceeds explicit total", 8, `{"usage_semantic":"anthropic","cache_tokens":8000,"input_tokens_total":100}`, 0, false},
		{"broken metadata", 10000, `{broken`, 0, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cached, total, ok := channelHealthCacheInput(ChannelHealthLog{PromptTokens: tc.prompt, Other: tc.meta})
			require.Equal(t, tc.valid, ok)
			if tc.valid {
				require.Equal(t, tc.total, total)
				require.Greater(t, cached, float64(0))
			}
		})
	}
}

func TestChannelHealthAnthropicWeightedCacheAndBucket(t *testing.T) {
	cfg := DefaultChannelHealthConfig()
	cfg.MinimumSamples = 1
	now := int64(200000)
	logs := []ChannelHealthLog{
		{Id: 1, CreatedAt: now - 3, Type: LogTypeConsume, Group: "claude", ModelName: "m", PromptTokens: 8, Other: `{"usage_semantic":"anthropic","cache_tokens":8000,"cache_write_tokens":400}`},
		{Id: 2, CreatedAt: now - 2, Type: LogTypeConsume, Group: "claude", ModelName: "m", PromptTokens: 8, Other: `{"usage_semantic":"anthropic","cache_tokens":9000,"cache_write_tokens":500}`},
		{Id: 3, CreatedAt: now - 1, Type: LogTypeConsume, Group: "claude", ModelName: "m", PromptTokens: 8, Other: `{"usage_semantic":"anthropic","cache_tokens":0,"cache_write_tokens":8000}`},
	}
	row := BuildChannelHealth(logs, []ChannelHealthPair{{"claude", "m"}}, now, cfg).Rows[0]
	require.NotNil(t, row.CacheRate)
	assert.InDelta(t,(8000.0/8408.0+9000.0/9508.0)*50,*row.CacheRate,0.000001)
	require.NotNil(t, row.Buckets[23].CacheRate)
	assert.InDelta(t,(8000.0/8408.0+9000.0/9508.0)*50,*row.Buckets[23].CacheRate,0.000001)
	// Semantic repair must not publish private token counts or request identifiers.
	encoded, err := json.Marshal(row)
	require.NoError(t, err)
	for _, private := range []string{"cache_write_tokens", "prompt_tokens", "usage_semantic", "request_id"} {
		assert.NotContains(t, string(encoded), private)
	}
}

func TestChannelHealthAnthropicZeroReadRate(t *testing.T) {
 cfg := DefaultChannelHealthConfig(); cfg.MinimumSamples = 1
 now := int64(200000)
 for _, tc := range []struct {name, meta string; prompt int; valid bool}{
  {"new write", `{"usage_semantic":"anthropic","cache_tokens":0,"cache_write_tokens":8000}`,8,true},
  {"ordinary input", `{"usage_semantic":"anthropic","cache_tokens":0}`,8000,true},
  {"legacy anthropic", `{"claude":true,"cache_tokens":0,"cache_creation_tokens":8000}`,8,true},
  {"explicit total", `{"usage_semantic":"anthropic","cache_tokens":0,"input_tokens_total":8000}`,8,true},
  {"zero input", `{"usage_semantic":"anthropic","cache_tokens":0}`,0,false},
  {"missing read unknown", `{"usage_semantic":"anthropic","cache_write_tokens":8000}`,8,false},
  {"local count unknown", `{"usage_semantic":"anthropic","cache_tokens":0,"admin_info":{"local_count_tokens":true}}`,8000,false},
 } { t.Run(tc.name,func(t *testing.T){
  row:=BuildChannelHealth([]ChannelHealthLog{{Id:1,CreatedAt:now-1,Type:LogTypeConsume,Group:"a",ModelName:"m",PromptTokens:tc.prompt,Other:tc.meta}},[]ChannelHealthPair{{"a","m"}},now,cfg).Rows[0]
  assert.Nil(t,row.CacheRate)
  assert.Nil(t,row.Buckets[23].CacheRate)
 })}
}


func TestChannelHealthThreeSamplesWithinTen(t *testing.T) {
 now:=int64(200000);logs:=[]ChannelHealthLog{}
 for i:=1;i<=12;i++ {logs=append(logs,ChannelHealthLog{Id:i,CreatedAt:now-int64(i),Type:LogTypeConsume,Group:"a",ModelName:"m",PromptTokens:100,RequestId:fmt.Sprintf("sample-%d",i),Other:fmt.Sprintf(`{"frt":%d,"cache_tokens":%d}`,i*100,i*10)})}
 logs[0].Type=LogTypeError
 logs[1].Other=`{"frt":0,"cache_tokens":0}`
 ttft,cache,nlat,ncache,examined:=channelHealthDisplaySamples(logs)
 require.NotNil(t,ttft);assert.Equal(t,float64(400),*ttft);assert.Equal(t,float64(40),*cache);assert.Equal(t,3,nlat);assert.Equal(t,3,ncache);assert.Equal(t,5,examined)
 // Any positive sample older than the ten-request bound must not be used.
 for i:=0;i<10;i++ {logs[i].Type=LogTypeConsume;logs[i].Other=`{"frt":0,"cache_tokens":0}`}
 ttft,cache,nlat,ncache,examined=channelHealthDisplaySamples(logs)
 assert.Equal(t,float64(0),*ttft);assert.Equal(t,float64(0),*cache);assert.Equal(t,0,nlat);assert.Equal(t,0,ncache);assert.Equal(t,10,examined)
 for i:=0;i<10;i++ {logs[i].Type=LogTypeError}
 ttft,cache,_,_,_=channelHealthDisplaySamples(logs);assert.Nil(t,ttft);assert.Nil(t,cache)
}
func TestChannelHealthSamplesIndependentAndWeighted(t *testing.T) {
 logs:=[]ChannelHealthLog{
 {Id:3,CreatedAt:3,Type:LogTypeConsume,PromptTokens:100,Other:`{"frt":-1000,"cache_tokens":90}`},
 {Id:2,CreatedAt:2,Type:LogTypeConsume,PromptTokens:900,Other:`{"frt":2000,"cache_tokens":90}`},
 {Id:1,CreatedAt:1,Type:LogTypeConsume,PromptTokens:100,Other:`{"frt":1000,"cache_tokens":0,"stream_status":{"status":"error"}}`},
 }
 ttft,cache,nlat,ncache,_:=channelHealthDisplaySamples(logs)
 assert.Equal(t,float64(2000),*ttft);assert.Equal(t,float64(18),*cache);assert.Equal(t,1,nlat);assert.Equal(t,2,ncache)
}
func TestChannelHealthCardsAllOutcomesAndSampleMetrics(t *testing.T) {
 cfg:=DefaultChannelHealthConfig();cfg.MinimumSamples=1;now:=int64(200000)
 logs:=[]ChannelHealthLog{
 {Id:1,CreatedAt:now-20,Type:LogTypeConsume,Group:"a",ModelName:"m",RequestId:"success",PromptTokens:100,Other:`{"frt":1500,"cache_tokens":25}`},
 {Id:2,CreatedAt:now-10,Type:LogTypeError,Group:"a",ModelName:"m",RequestId:"failure"},
 }
 row:=BuildChannelHealth(logs,[]ChannelHealthPair{{"a","m"}},now,cfg).Rows[0]
 assert.Equal(t,float64(50),*row.SuccessRate);assert.Equal(t,2,row.SampleCount);assert.Equal(t,float64(1500),*row.TTFTMs);assert.Equal(t,float64(25),*row.CacheRate);assert.Equal(t,1,row.TTFTSamples);assert.Equal(t,2,row.ExaminedSamples)
}
func TestChannelHealthReadersKeepOldSnapshotDuringRefresh(t *testing.T) {
 healthState.Lock();oldData,oldErr,oldRefreshing:=healthState.data,healthState.err,healthState.refreshing
 healthState.data=&ChannelHealthSnapshot{UpdatedAt:3600,Rows:[]ChannelHealthRow{{Group:"a",Model:"m"}}};healthState.refreshing=true;healthState.err=errors.New("refresh failed");healthState.Unlock()
 t.Cleanup(func(){healthState.Lock();healthState.data,healthState.err,healthState.refreshing=oldData,oldErr,oldRefreshing;healthState.Unlock()})
 s,err:=CachedChannelHealth();require.NoError(t,err);assert.True(t,s.Refreshing);assert.True(t,s.LastRefreshFailed);assert.Equal(t,int64(3600),s.UpdatedAt)
}

func TestChannelHealthManualRefreshIncludesCurrentHour(t *testing.T) {
 cfg:=DefaultChannelHealthConfig();cfg.MinimumSamples=1
 boundary:=int64(720000);now:=boundary+1800;start:=boundary-23*3600
 logs:=[]ChannelHealthLog{{Id:1,CreatedAt:boundary+100,Type:LogTypeConsume,Group:"a",ModelName:"m",RequestId:"new",PromptTokens:100,Other:`{"frt":500,"cache_tokens":50}`},{Id:2,CreatedAt:now+1,Type:LogTypeError,Group:"a",ModelName:"m",RequestId:"future"},{Id:3,CreatedAt:start-1,Type:LogTypeError,Group:"a",ModelName:"m",RequestId:"old"}}
 row:=buildChannelHealthThrough(logs,[]ChannelHealthPair{{"a","m"}},now,start,cfg).Rows[0]
 assert.Equal(t,1,row.SampleCount);assert.Equal(t,boundary,row.Buckets[23].Start);assert.Equal(t,1,row.Buckets[23].SampleCount);assert.Equal(t,float64(50),*row.CacheRate)
 for _,b:=range row.Buckets {assert.Equal(t,int64(0),b.Start%3600)}
}

func TestChannelHealthHourlyPositiveRequestMean(t *testing.T) {
 end:=int64(200000)
 logs:=[]ChannelHealthLog{}
 for i:=0;i<15;i++ {logs=append(logs,ChannelHealthLog{Id:i+1,CreatedAt:end-int64(i)-1,Type:LogTypeConsume,PromptTokens:100,Other:`{"cache_tokens":90}`})}
 // Equal request weights: include an older low-rate request with larger input.
 logs=append(logs,ChannelHealthLog{CreatedAt:end-3600,Type:LogTypeConsume,PromptTokens:900,Other:`{"cache_tokens":90}`})
 for _,l:=range []ChannelHealthLog{
 {CreatedAt:end-3601,Type:LogTypeConsume,PromptTokens:100,Other:`{"cache_tokens":1}`},
 {CreatedAt:end,Type:LogTypeConsume,PromptTokens:100,Other:`{"cache_tokens":1}`},
 {CreatedAt:end-1,Type:LogTypeConsume,PromptTokens:100,Other:`{"cache_tokens":0}`},
 {CreatedAt:end-1,Type:LogTypeConsume,PromptTokens:100,Other:`{}`},
 {CreatedAt:end-1,Type:LogTypeError,PromptTokens:100,Other:`{"cache_tokens":99}`},
 {CreatedAt:end-1,Type:LogTypeConsume,PromptTokens:100,Other:`{"cache_tokens":99,"stream_status":{"response_status":"incomplete"}}`},
 {CreatedAt:end-1,Type:LogTypeConsume,PromptTokens:100,Other:`{"cache_tokens":99,"admin_info":{"local_count_tokens":true}}`},
 } {logs=append(logs,l)}
 rate,count:=channelHealthHourCacheRate(logs,end)
 require.NotNil(t,rate);assert.Equal(t,16,count);assert.InDelta(t,85.0,*rate,0.000001)
 rate,count=channelHealthHourCacheRate(logs,end+7200);assert.Nil(t,rate);assert.Zero(t,count)
 rate,count=channelHealthHourCacheRate([]ChannelHealthLog{{CreatedAt:end-1,Type:LogTypeConsume,PromptTokens:100,Other:`{"cache_tokens":0}`}},end);assert.Nil(t,rate);assert.Zero(t,count)
}

func TestChannelHealthCardsMirrorHourlyAllRequests(t *testing.T) {
 end:=int64(720000);cfg:=DefaultChannelHealthConfig();cfg.MinimumSamples=1
 pairs:=[]ChannelHealthPair{{"a","chosen"},{"b","chosen"},{"a","other"}}
 logs:=[]ChannelHealthLog{}
 for i:=0;i<15;i++ {logs=append(logs,ChannelHealthLog{Id:i+1,CreatedAt:end-int64(i)-1,Type:LogTypeConsume,Group:"a",ModelName:"chosen",RequestId:fmt.Sprint(i),PromptTokens:100,Other:fmt.Sprintf(`{"frt":%d,"cache_tokens":90}`,(i+1)*100)})}
 logs=append(logs,
 ChannelHealthLog{Id:30,CreatedAt:end-3600,Type:LogTypeError,Group:"a",ModelName:"chosen",RequestId:"err",Other:`{"frt":2400}`},
 ChannelHealthLog{Id:31,CreatedAt:end-3601,Type:LogTypeConsume,Group:"a",ModelName:"chosen",RequestId:"prior",PromptTokens:100,Other:`{"frt":9999,"cache_tokens":1}`},
 ChannelHealthLog{Id:32,CreatedAt:end-1,Type:LogTypeConsume,Group:"a",ModelName:"other",PromptTokens:100,Other:`{"frt":9999,"cache_tokens":1}`},
 ChannelHealthLog{Id:33,CreatedAt:end-1,Type:LogTypeConsume,Group:"b",ModelName:"chosen",PromptTokens:100,Other:`{"frt":9999,"cache_tokens":1}`},
 ChannelHealthLog{Id:34,CreatedAt:end-1,Type:LogTypeConsume,Group:"a",ModelName:"chosen",RequestId:"zero",PromptTokens:100,Other:`{"cache_tokens":0}`},
 ChannelHealthLog{Id:35,CreatedAt:end-1,Type:LogTypeConsume,Group:"a",ModelName:"chosen",RequestId:"missing",PromptTokens:100,Other:`{}`})
 snap:=BuildChannelHealth(logs,pairs,end,cfg)
 for _,r:=range snap.Rows {assert.Equal(t,r.Buckets[23].ChannelHealthMetric,r.ChannelHealthMetric);if r.Group=="a"&&r.Model=="chosen" {assert.Equal(t,18,r.SampleCount);assert.Equal(t,17,r.SuccessCount);assert.Equal(t,1,r.FailureCount);assert.InDelta(t,17.0/18*100,*r.SuccessRate,0.00001);assert.InDelta(t,900.0,*r.TTFTMs,0.00001);assert.InDelta(t,90.0,*r.CacheRate,0.00001);assert.Equal(t,15,r.CacheSamples);assert.Equal(t,16,r.TTFTSamples)}}
 // Empty latest hour stays empty instead of falling back to an older hour.
 snap=BuildChannelHealth(logs,pairs,end+3600,cfg)
 for _,r:=range snap.Rows {assert.Zero(t,r.SampleCount);assert.Nil(t,r.SuccessRate);assert.Nil(t,r.TTFTMs);assert.Nil(t,r.CacheRate)}
}
