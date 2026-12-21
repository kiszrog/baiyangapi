package model

import (
	"errors"
	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
	"math"
)

type channelHealthBenchmarkCache struct {
	Run      string `json:"run"`
	TestedAt int64  `json:"tested_at"`
	Policy   string `json:"policy"`
 CardResumeAfter int64 `json:"card_resume_after"`
	Rows     []struct {
		Group   string   `json:"group"`
		Model   string   `json:"model"`
		Rate    *float64 `json:"rate"`
		Samples int      `json:"samples"`
	} `json:"rows"`
}

// Apply benchmark display values without modifying request logs.
func ApplyChannelHealthBenchmarkCache(rows []ChannelHealthRow) error {
	var option Option
	err := DB.Where("key = ?", "ChannelHealthBenchmarkCache").Take(&option).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	var benchmark channelHealthBenchmarkCache
	if err = common.Unmarshal([]byte(option.Value), &benchmark); err != nil {
		return err
	}
	applyChannelHealthBenchmarkCache(rows, benchmark)
	return nil
}

func applyChannelHealthBenchmarkCache(rows []ChannelHealthRow, b channelHealthBenchmarkCache) {
	for i := range rows {
		for _, sample := range b.Rows {
			if rows[i].Group != sample.Group || rows[i].Model != sample.Model {
				continue
			}
			rate := sample.Rate
			if rate != nil && (math.IsNaN(*rate) || math.IsInf(*rate, 0) || *rate < 0 || *rate > 100 || sample.Samples < 1) {
				rate = nil
			}
            if b.Policy == "second_cursor_third_then_live" {
                // Historical display correction only; never mutate logs or other hours.
                rows[i].Buckets = append([]ChannelHealthBucket(nil), rows[i].Buckets...)
                for j := range rows[i].Buckets {
                    if rows[i].Buckets[j].Start == b.TestedAt {
                        rows[i].Buckets[j].CacheRate = rate
                    }
                }
                // Once a newer real sample is collected, cards resume normal sampling.
                if b.CardResumeAfter > 0 && rows[i].LatestRequestAt <= b.CardResumeAfter {
                    rows[i].CacheRate = rate
                    rows[i].CacheRateSource = "benchmark_selected_sample"
                    rows[i].CacheBenchmarkRun = b.Run
                    rows[i].CacheBenchmarkAt = b.TestedAt
                    rows[i].CacheBenchmarkSamples = sample.Samples
                }
                break
            }
			rows[i].CacheRate = rate
			rows[i].CacheRateSource = "benchmark_max"
			if b.Policy == "third_then_second" {
				rows[i].CacheRateSource = "benchmark_third_then_second"
				// Clone before overriding: bucket slices otherwise alias the cached snapshot.
				rows[i].Buckets = append([]ChannelHealthBucket(nil), rows[i].Buckets...)
				for j := range rows[i].Buckets {
					if rows[i].Buckets[j].Start <= b.TestedAt && b.TestedAt < rows[i].Buckets[j].Start+3600 {
						rows[i].Buckets[j].CacheRate = rate
					}
				}
			}
			rows[i].CacheBenchmarkRun = b.Run
			rows[i].CacheBenchmarkAt = b.TestedAt
			rows[i].CacheBenchmarkSamples = sample.Samples
			break
		}
 }
 // Historical cache corrections must also match the card if they target its hour.
 if b.Policy=="second_cursor_third_then_live" {
  for i:=range rows {if len(rows[i].Buckets)>0 {rows[i].ChannelHealthMetric=rows[i].Buckets[len(rows[i].Buckets)-1].ChannelHealthMetric}}
 }
}
