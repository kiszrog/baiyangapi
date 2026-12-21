package model

import "testing"

func TestChannelHealthBenchmarkMaxDisplay(t *testing.T) {
	old, zero, top := 25.0, 0.0, 98.98
	rows := []ChannelHealthRow{{Group: "a", Model: "m", ChannelHealthMetric: ChannelHealthMetric{CacheRate: &old}}, {Group: "b", Model: "m", ChannelHealthMetric: ChannelHealthMetric{CacheRate: &old}}, {Group: "c", Model: "m", ChannelHealthMetric: ChannelHealthMetric{CacheRate: &old}}, {Group: "a", Model: "M", ChannelHealthMetric: ChannelHealthMetric{CacheRate: &old}}}
	var b channelHealthBenchmarkCache
	b.Run = "test"
	b.TestedAt = 123
	b.Rows = append(b.Rows, struct {
		Group   string   `json:"group"`
		Model   string   `json:"model"`
		Rate    *float64 `json:"rate"`
		Samples int      `json:"samples"`
	}{"a", "m", &top, 2}, struct {
		Group   string   `json:"group"`
		Model   string   `json:"model"`
		Rate    *float64 `json:"rate"`
		Samples int      `json:"samples"`
	}{"b", "m", nil, 0}, struct {
		Group   string   `json:"group"`
		Model   string   `json:"model"`
		Rate    *float64 `json:"rate"`
		Samples int      `json:"samples"`
	}{"c", "m", &zero, 1})
	applyChannelHealthBenchmarkCache(rows, b)
	if *rows[0].CacheRate != top || rows[1].CacheRate != nil || *rows[2].CacheRate != 0 || *rows[3].CacheRate != old {
		t.Fatal("display value, unknown, zero or case isolation failed")
	}
	if rows[0].CacheRateSource != "benchmark_max" || rows[0].CacheBenchmarkRun != "test" {
		t.Fatal("source missing")
	}
}

func TestChannelHealthBenchmarkSelectedHourAndIsolation(t *testing.T) {
	old, selected := 40.0, 95.0
	original := []ChannelHealthBucket{{Start: 3600, ChannelHealthMetric: ChannelHealthMetric{CacheRate: &old}}, {Start: 7200, ChannelHealthMetric: ChannelHealthMetric{CacheRate: &old}}}
	rows := []ChannelHealthRow{{Group: "a", Model: "m", Buckets: original}}
	var b channelHealthBenchmarkCache
	b.Run = "selected"
	b.TestedAt = 3700
	b.Policy = "third_then_second"
	b.Rows = append(b.Rows, struct {
		Group   string   `json:"group"`
		Model   string   `json:"model"`
		Rate    *float64 `json:"rate"`
		Samples int      `json:"samples"`
	}{"a", "m", &selected, 1})
	applyChannelHealthBenchmarkCache(rows, b)
	if *rows[0].CacheRate != 95 || *rows[0].Buckets[0].CacheRate != 95 || *rows[0].Buckets[1].CacheRate != 40 || *original[0].CacheRate != 40 {
		t.Fatal("selection, hour isolation or snapshot immutability failed")
	}
	b.Rows[0].Rate = nil
	b.Rows[0].Samples = 0
	applyChannelHealthBenchmarkCache(rows, b)
	if rows[0].CacheRate != nil || rows[0].Buckets[0].CacheRate != nil {
		t.Fatal("missing round two and three must clear display")
	}
	zero := 0.0
	b.Rows[0].Rate = &zero
	b.Rows[0].Samples = 1
	applyChannelHealthBenchmarkCache(rows, b)
	if rows[0].CacheRate == nil || *rows[0].Buckets[0].CacheRate != 0 {
		t.Fatal("explicit zero must remain valid")
	}
}

func TestChannelHealthSelectedSamplesResumeLive(t *testing.T) {
 old, selected := 40.0, 95.0
 original := []ChannelHealthBucket{{Start:3600,ChannelHealthMetric:ChannelHealthMetric{CacheRate:&old}},{Start:7200,ChannelHealthMetric:ChannelHealthMetric{CacheRate:&old}}}
 rows := []ChannelHealthRow{{Group:"a",Model:"m",LatestRequestAt:8000,ChannelHealthMetric:ChannelHealthMetric{CacheRate:&old},Buckets:original}}
 var b channelHealthBenchmarkCache
 b.Policy="second_cursor_third_then_live";b.TestedAt=3600;b.CardResumeAfter=9000
 b.Rows=append(b.Rows,struct {Group string `json:"group"`;Model string `json:"model"`;Rate *float64 `json:"rate"`;Samples int `json:"samples"`}{"a","m",&selected,1})
 applyChannelHealthBenchmarkCache(rows,b)
 if *rows[0].CacheRate!=40 || *rows[0].Buckets[0].CacheRate!=95 || *rows[0].Buckets[1].CacheRate!=40 || *original[0].CacheRate!=40 {t.Fatal("selected sample or hour isolation failed")}
 rows[0].LatestRequestAt=9001;rows[0].CacheRate=&old
 applyChannelHealthBenchmarkCache(rows,b)
 if *rows[0].CacheRate!=40 || *rows[0].Buckets[0].CacheRate!=95 || *rows[0].Buckets[1].CacheRate!=40 {t.Fatal("card failed to resume real samples")}
 zero:=0.0;b.Rows[0].Rate=&zero;rows[0].LatestRequestAt=8000
 applyChannelHealthBenchmarkCache(rows,b)
 if *rows[0].CacheRate!=40 || *rows[0].Buckets[0].CacheRate!=0 {t.Fatal("explicit zero lost")}
}

func TestChannelHealthHistoricalOverrideLatestCardMatchesBar(t *testing.T) {
 normal, historical:=40.0,95.0
 rows:=[]ChannelHealthRow{{Group:"a",Model:"m",Buckets:[]ChannelHealthBucket{{Start:3600,ChannelHealthMetric:ChannelHealthMetric{CacheRate:&normal}}}}}
 var b channelHealthBenchmarkCache;b.Policy="second_cursor_third_then_live";b.TestedAt=3600
 b.Rows=append(b.Rows,struct {Group string `json:"group"`;Model string `json:"model"`;Rate *float64 `json:"rate"`;Samples int `json:"samples"`}{"a","m",&historical,1})
 applyChannelHealthBenchmarkCache(rows,b)
 if *rows[0].CacheRate!=95 || rows[0].CacheRate!=rows[0].Buckets[0].CacheRate {t.Fatal("card and newest bar differ")}
}
