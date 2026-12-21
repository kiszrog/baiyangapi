package service

import (
	"context"
	"fmt"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/require"
)

func smartTestSetup(t *testing.T) (*miniredis.Miniredis, func(time.Duration)) {
	t.Helper()
	server := miniredis.RunT(t)
	oldDB, oldEnabled, oldNow := common.RDB, common.RedisEnabled, smartRouteNow
	common.RDB = redis.NewClient(&redis.Options{Addr: server.Addr(), MaxRetries: -1})
	common.RedisEnabled = true
	now := time.Date(2026, 11, 27, 0, 0, 0, 0, time.UTC)
	smartRouteNow = func() time.Time { return now }
	t.Cleanup(func() {
		_ = common.RDB.Close()
		common.RDB = oldDB
		common.RedisEnabled = oldEnabled
		smartRouteNow = oldNow
	})
	return server, func(d time.Duration) { now = now.Add(d); server.FastForward(d) }
}
func smartTestRequest(uid int) *smartRouteRequest {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Set("id", uid)
	return newSmartRouteRequest(c, smartRoutePair{Group: "ds反代", Primary: 91, Backup: 112}, "Deepseek-v4-pro")
}
func smartTestOp(t *testing.T, r *smartRouteRequest, op string, args ...string) []interface{} {
	t.Helper()
	v, err := smartRouteRedis(r, op, args...)
	require.NoError(t, err)
	return v
}
func smartTestOpen(t *testing.T) {
	t.Helper()
	for i := 0; i < 6; i++ {
		r := smartTestRequest(100 + i)
		smartTestOp(t, r, "failure")
		out := smartTestOp(t, r, "backup_success", "0", "1")
		if i < 5 {
			require.Equal(t, "0", fmt.Sprint(out[0]))
		} else {
			require.Equal(t, "1", fmt.Sprint(out[0]))
		}
	}
}
func TestSmartRouteFixedBindingDoesNotRenew(t *testing.T) {
	server, advance := smartTestSetup(t)
	r := smartTestRequest(1)
	smartTestOp(t, r, "bind", "112", "0")
	require.Equal(t, 10*time.Minute, server.TTL(r.Sticky))
	advance(8 * time.Minute)
	smartTestOp(t, r, "bind", "112", "0")
	require.Equal(t, 2*time.Minute, server.TTL(r.Sticky))
	require.Equal(t, "backup", smartTestOp(t, r, "select")[0])
	advance(2 * time.Minute)
	require.Equal(t, "primary", smartTestOp(t, r, "select")[0])
	require.Equal(t, "primary", smartTestOp(t, smartTestRequest(2), "select")[0])
}
func TestSmartRouteSlidingWindowRequiresSixAndFallbackSuccess(t *testing.T) {
	_, advance := smartTestSetup(t)
	r := smartTestRequest(1)
	for i := 0; i < 5; i++ {
		smartTestOp(t, smartTestRequest(10+i), "failure")
	}
	require.Equal(t, "primary", smartTestOp(t, r, "select")[0])
	// A primary success must not clear cumulative 429s.
	smartTestOp(t, r, "primary_success", "")
	sixth := smartTestRequest(20)
	smartTestOp(t, sixth, "failure")
	require.Equal(t, "primary", smartTestOp(t, r, "select")[0])
	require.Equal(t, "1", fmt.Sprint(smartTestOp(t, sixth, "backup_success", "0", "1")[0]))
	require.Equal(t, "backup", smartTestOp(t, r, "select")[0])
	advance(5 * time.Minute)
	fresh := smartTestRequest(30)
	require.Equal(t, "probe", smartTestOp(t, fresh, "select")[1])
	require.Equal(t, "probe", smartTestOp(t, fresh, "select")[1]) // same request is idempotent
	require.Equal(t, "backup", smartTestOp(t, smartTestRequest(31), "select")[0])
}
func TestSmartRouteOldFailuresExpire(t *testing.T) {
	_, advance := smartTestSetup(t)
	for i := 0; i < 5; i++ {
		smartTestOp(t, smartTestRequest(i+1), "failure")
	}
	advance(5 * time.Minute)
	r := smartTestRequest(8)
	smartTestOp(t, r, "failure")
	require.Equal(t, "0", smartTestOp(t, r, "backup_success", "0", "1")[0])
	require.Equal(t, "primary", smartTestOp(t, r, "select")[0])
}
func TestSmartRouteBackoffAndRecovery(t *testing.T) {
	_, advance := smartTestSetup(t)
	smartTestOpen(t)
	for stage, wait := range []time.Duration{5 * time.Minute, 15 * time.Minute, 30 * time.Minute, 60 * time.Minute} {
		advance(wait)
		p := smartTestRequest(500 + stage)
		selected := smartTestOp(t, p, "select")
		require.Equal(t, "probe", selected[1])
		if stage < 3 {
			smartTestOp(t, p, "failure")
			require.Equal(t, strconv.Itoa(stage+2), fmt.Sprint(smartTestOp(t, p, "backup_success", "1", "1")[0]))
			// Normal late success cannot reset an open breaker.
			smartTestOp(t, smartTestRequest(900), "primary_success", "")
			require.Equal(t, "backup", smartTestOp(t, smartTestRequest(901), "select")[0])
		} else {
			require.Equal(t, "recovered", smartTestOp(t, p, "primary_success", fmt.Sprint(selected[2]))[0])
			require.Equal(t, "primary", smartTestOp(t, smartTestRequest(902), "select")[0])
		}
	}
}
func TestSmartRouteBoundBackupNotUsedForRecoveryProbe(t *testing.T) {
	_, advance := smartTestSetup(t)
	smartTestOpen(t)
	advance(4 * time.Minute)
	bound := smartTestRequest(7)
	smartTestOp(t, bound, "bind", "112", "0")
	advance(time.Minute)
	require.Equal(t, "sticky", smartTestOp(t, bound, "select")[1])
	require.Equal(t, "probe", smartTestOp(t, smartTestRequest(8), "select")[1])
}
func TestSmartRouteOnlyOneConcurrentProbe(t *testing.T) {
	_, advance := smartTestSetup(t)
	smartTestOpen(t)
	advance(5 * time.Minute)
	var wg sync.WaitGroup
	results := make(chan string, 24)
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			r := smartTestRequest(i + 800)
			out, err := smartRouteRedis(r, "select")
			if err != nil {
				results <- "error"
				return
			}
			results <- fmt.Sprint(out[1])
		}(i)
	}
	wg.Wait()
	close(results)
	probes := 0
	for v := range results {
		require.NotEqual(t, "error", v)
		if v == "probe" {
			probes++
		}
	}
	require.Equal(t, 1, probes)
}
func TestSmartRouteProbeLeaseReleaseAndReplacementBinding(t *testing.T) {
	server, advance := smartTestSetup(t)
	smartTestOpen(t)
	advance(5 * time.Minute)
	r := smartTestRequest(1)
	smartTestOp(t, r, "select")
	smartTestOp(t, r, "probe_failed")
	require.Equal(t, "backup", smartTestOp(t, smartTestRequest(2), "select")[0])
	advance(30 * time.Second)
	require.Equal(t, "probe", smartTestOp(t, smartTestRequest(3), "select")[1])
	smartTestOp(t, r, "bind", "91", "0")
	smartTestOp(t, r, "unbind", "91")
	smartTestOp(t, r, "bind", "112", "91")
	value, err := server.Get(r.Sticky)
	require.NoError(t, err)
	require.Equal(t, "112", value)
	// A slow completion on the previous primary must not replace new affinity.
	smartTestOp(t, r, "bind", "91", "0")
	value, err = server.Get(r.Sticky)
	require.NoError(t, err)
	require.Equal(t, "112", value)
}
func TestSmartRouteSelectionScopePinsAndFailureHooks(t *testing.T) {
	db := setupChannelSelectAutoGroupsTest(t)
	_, advance := smartTestSetup(t)
	configuredSmartRoutes() // settle sync.Once before overriding for this test
	oldPairs := smartRoutePairs
	smartRoutePairs = []smartRoutePair{{Group: "ds反代", Primary: 91, Backup: 112}}
	t.Cleanup(func() { smartRoutePairs = oldPairs })
	createChannelSelectAutoGroupsChannel(t, db, 91, "ds反代", "Deepseek-v4-pro")
	createChannelSelectAutoGroupsChannel(t, db, 112, "ds反代", "Deepseek-v4-pro")
	model.InitChannelCache()
	ctx := func(uid int) *gin.Context {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Set("id", uid)
		return c
	}
	selectCh := func(c *gin.Context) (*model.Channel, bool, error) {
		return selectSmartChannel(&RetryParam{Ctx: c, TokenGroup: "ds反代", ModelName: "Deepseek-v4-pro"})
	}
	e := types.NewErrorWithStatusCode(fmt.Errorf("limited"), types.ErrorCodeDoRequestFailed, 429)
	for i := 0; i < 6; i++ {
		c := ctx(100 + i)
		ch, handled, err := selectCh(c)
		require.NoError(t, err)
		require.True(t, handled)
		require.Equal(t, 91, ch.Id)
		recordSmartFailure(c, 91, e, "upstream")
		// one 429 attempt cannot be counted twice
		recordSmartFailure(c, 91, e, "upstream")
		ch, handled, err = selectCh(c)
		require.NoError(t, err)
		require.True(t, handled)
		require.Equal(t, 112, ch.Id)
		recordSmartSuccess(c, 112)
	}
	c := ctx(999)
	ch, handled, err := selectCh(c)
	require.NoError(t, err)
	require.True(t, handled)
	require.Equal(t, 112, ch.Id)
	advance(5 * time.Minute)
	// The previous fallback user remains on backup; a fresh user probes primary.
	bound := ctx(105)
	ch, _, err = selectCh(bound)
	require.NoError(t, err)
	require.Equal(t, 112, ch.Id)
	fresh := ctx(1000)
	ch, _, err = selectCh(fresh)
	require.NoError(t, err)
	require.Equal(t, 91, ch.Id)
	// Recovery 429 must retain probe ownership through actual fallback selection.
	recordSmartFailure(fresh, 91, e, "upstream")
	ch, _, err = selectCh(fresh)
	require.NoError(t, err)
	require.Equal(t, 112, ch.Id)
	recordSmartSuccess(fresh, 112)
	stage, err := common.RDB.HGet(context.Background(), smartRequest(fresh).Prefix+":state", "stage").Result()
	require.NoError(t, err)
	require.Equal(t, "2", stage)
	advance(15 * time.Minute)
	recovered := ctx(1003)
	ch, _, err = selectCh(recovered)
	require.NoError(t, err)
	require.Equal(t, 91, ch.Id)
	recordSmartSuccess(recovered, 91)
	pinned := ctx(1001)
	GetChannelConstraints(pinned).AddPin(dto.ChannelPin{ChannelId: 91, Source: dto.PinSourceToken})
	_, handled, err = selectCh(pinned)
	require.NoError(t, err)
	require.False(t, handled)
	_, handled, err = selectSmartChannel(&RetryParam{Ctx: ctx(1), TokenGroup: "ds特惠", ModelName: "Deepseek-v4-pro"})
	require.NoError(t, err)
	require.False(t, handled)
	_, handled, err = selectSmartChannel(&RetryParam{Ctx: ctx(1), TokenGroup: "ds反代", ModelName: "deepseek-search"})
	require.NoError(t, err)
	require.False(t, handled)
	// Local rate limiting is not counted as upstream 429.
	local := ctx(1002)
	_, _, err = selectCh(local)
	require.NoError(t, err)
	recordSmartFailure(local, 91, e, "local")
	require.False(t, smartRequest(local).PrimaryFailure)
}

// The breaker must inherit ordinary retry eligibility, including explicit
// non-retryable errors, rather than silently introducing its own status policy.
func TestSmartRouteFailureEligibilityMatchesRetryPolicy(t *testing.T) {
	_, _ = smartTestSetup(t)
	cases := []struct {
		name   string
		code   int
		source string
		skip   bool
		want   bool
	}{
		{"auth", 401, "upstream", false, true},
		{"forbidden", 403, "upstream", false, true},
		{"missing_model", 404, "upstream", false, true},
		{"rate_limit", 429, "upstream", false, true},
		{"server_error", 500, "upstream", false, true},
		{"bad_gateway", 502, "upstream", false, true},
		{"unavailable", 503, "upstream", false, true},
		{"transport", 0, "transport", false, true},
		{"bad_request", 400, "upstream", false, false},
		{"request_timeout", 408, "upstream", false, false},
		{"gateway_timeout", 504, "upstream", false, false},
		{"edge_timeout", 524, "upstream", false, false},
		{"local_rate_limit", 429, "local", false, false},
		{"skip_retry", 503, "upstream", true, false},
	}
	for i, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Set("id", 10000+i)
			p := smartRoutePair{Group: "eligibility-" + tt.name, Primary: 91, Backup: 112}
			r := newSmartRouteRequest(c, p, "Deepseek-v4-pro")
			c.Set(smartRouteContextKey, r)
			var e *types.NewAPIError
			if tt.skip {
				e = types.NewErrorWithStatusCode(fmt.Errorf("upstream failed"), types.ErrorCodeDoRequestFailed, tt.code, types.ErrOptionWithSkipRetry())
			} else {
				e = types.NewErrorWithStatusCode(fmt.Errorf("upstream failed"), types.ErrorCodeDoRequestFailed, tt.code)
			}
			recordSmartFailure(c, 91, e, tt.source)
			require.Equal(t, tt.want, r.PrimaryFailure)
			n, err := common.RDB.ZCard(context.Background(), r.Prefix+":failures").Result()
			require.NoError(t, err)
			if tt.want {
				require.EqualValues(t, 1, n)
				require.Equal(t, tt.code, r.FailureStatus)
			} else {
				require.Zero(t, n)
			}
		})
	}
}

func TestSmartRouteMixedRetryableErrorsOpenAndEscalate(t *testing.T) {
	_, advance := smartTestSetup(t)
	for i, status := range []int{429, 502, 503, 401, 500, 403} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Set("id", 11000+i)
		r := newSmartRouteRequest(c, smartRoutePair{Group: "ds反代", Primary: 91, Backup: 112}, "Deepseek-v4-pro")
		c.Set(smartRouteContextKey, r)
		e := types.NewErrorWithStatusCode(fmt.Errorf("upstream failed"), types.ErrorCodeDoRequestFailed, status)
		recordSmartFailure(c, 91, e, "upstream")
		recordSmartSuccess(c, 112)
	}
	probe := smartTestRequest(12000)
	require.Equal(t, "backup", smartTestOp(t, probe, "select")[0])
	advance(5 * time.Minute)
	selected := smartTestOp(t, probe, "select")
	require.Equal(t, "probe", selected[1])
	probe.Probe = true
	probe.ProbeGeneration = fmt.Sprint(selected[2])
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Set(smartRouteContextKey, probe)
	e := types.NewErrorWithStatusCode(fmt.Errorf("bad gateway"), types.ErrorCodeDoRequestFailed, 502)
	recordSmartFailure(c, 91, e, "upstream")
	recordSmartSuccess(c, 112)
	stage, err := common.RDB.HGet(context.Background(), probe.Prefix+":state", "stage").Result()
	require.NoError(t, err)
	require.Equal(t, "2", stage)
	events := RequestPolicy(c).Events()
	require.NotEmpty(t, events)
	require.Equal(t, 502, events[len(events)-1].Status)
}
