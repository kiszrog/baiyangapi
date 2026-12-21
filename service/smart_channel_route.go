package service

// Optional upstream-failure routing. Only explicitly configured pairs participate;
// ordinary routing, billing model names and explicit channel pins are unchanged.
import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
)

type smartRoutePair struct {
	Group   string `json:"group"`
	Primary int    `json:"primary"`
	Backup  int    `json:"backup"`
}

const smartRouteContextKey = "smart_channel_route_v1"

var smartRouteConfigOnce sync.Once
var smartRoutePairs []smartRoutePair
var smartRouteNow = time.Now

func configuredSmartRoutes() []smartRoutePair {
	smartRouteConfigOnce.Do(func() {
		raw := os.Getenv("SMART_CHANNEL_ROUTES")
		if raw == "" {
			return
		}
		var pairs []smartRoutePair
		if err := json.Unmarshal([]byte(raw), &pairs); err != nil {
			common.SysError("SMART_CHANNEL_ROUTES is invalid; smart routing disabled")
			return
		}
		groups := make(map[string]bool)
		for _, p := range pairs {
			if p.Group == "" || p.Group == "auto" || p.Primary <= 0 || p.Backup <= 0 || p.Primary == p.Backup || groups[p.Group] {
				common.SysError("SMART_CHANNEL_ROUTES contains invalid/duplicate pairs; smart routing disabled")
				return
			}
			groups[p.Group] = true
		}
		smartRoutePairs = pairs
	})
	return smartRoutePairs
}

type smartRouteRequest struct {
	Pair            smartRoutePair
	Model           string
	Prefix          string
	Sticky          string
	Token           string
	Tried           map[int]bool
	PrimaryFailure  bool
	FailureStatus   int
	FailureRecorded bool
	Probe           bool
	ProbeGeneration string
	FailedSticky    int
}

// One atomic Redis operation per route decision/result. The ZSET is an actual
// sliding five-minute window (successful primary calls do not clear it). The
// breaker opens only after a retryable upstream failure and a successful fallback. Generation
// and probe tokens prevent late in-flight completions undoing a newer cooldown.
var smartRouteScript = redis.NewScript(`
local op = ARGV[1]
local now = tonumber(ARGV[2])
local token = ARGV[3]
local primary = ARGV[4]
local backup = ARGV[5]
local state = KEYS[1]
local failures = KEYS[2]
local sticky = KEYS[3]
local cooldowns = {300000, 900000, 1800000, 3600000}
local window = 300000
local function touch() redis.call('PEXPIRE', state, 604800000) end
local function prune()
 redis.call('ZREMRANGEBYSCORE', failures, '-inf', now-window)
 return redis.call('ZCARD', failures)
end
local function open(advance)
 local stage = tonumber(redis.call('HGET', state, 'stage') or '0')
 if advance then stage = math.min(stage+1, 4) end
 if stage < 1 then stage = 1 end
 redis.call('HINCRBY', state, 'generation', 1)
 redis.call('HSET', state, 'stage', stage, 'until', now+cooldowns[stage])
 redis.call('HDEL', state, 'probe', 'probe_until')
 touch()
 return stage
end
if op == 'select' then
 local bound = sticky ~= state and redis.call('GET', sticky) or false
 local untilAt = tonumber(redis.call('HGET', state, 'until') or '0')
 local stage = tonumber(redis.call('HGET', state, 'stage') or '0')
 if stage > 0 then
  if untilAt > now then return {'backup', 'cooldown', ''} end
  -- Do not sacrifice a user's still-valid backup binding for a recovery probe.
  if bound == backup then return {'backup', 'sticky', ''} end
  if redis.call('HGET', state, 'probe') == token then return {'primary', 'probe', redis.call('HGET', state, 'generation') or '0'} end
  local probeUntil = tonumber(redis.call('HGET', state, 'probe_until') or '0')
  if probeUntil > now then return {'backup', 'probe_busy', ''} end
  redis.call('HSET', state, 'probe', token, 'probe_until', now+600000)
  touch()
  return {'primary', 'probe', redis.call('HGET', state, 'generation') or '0'}
 end
 if bound == backup then return {'backup', 'sticky', ''} end
 return {'primary', bound == primary and 'sticky' or 'priority', ''}
elseif op == 'failure' then
 redis.call('ZADD', failures, 'NX', now, token)
 redis.call('PEXPIRE', failures, window)
 return {tostring(prune())}
elseif op == 'backup_success' then
 local stage = tonumber(redis.call('HGET', state, 'stage') or '0')
 local ownedProbe = ARGV[6] == '1' and redis.call('HGET', state, 'probe') == token
 if ARGV[7] == '1' then
  if ownedProbe then return {tostring(open(true))} end
  if stage == 0 and prune() >= 6 then return {tostring(open(true))} end
 end
 return {'0'}
elseif op == 'primary_success' then
 if ARGV[6] ~= '' and redis.call('HGET', state, 'probe') == token and (redis.call('HGET', state, 'generation') or '0') == ARGV[6] then
  redis.call('DEL', state, failures)
  return {'recovered'}
 end
 return {'unchanged'}
elseif op == 'probe_failed' then
 if redis.call('HGET', state, 'probe') == token then
  -- Ineligible failures never increase the backoff. Briefly defer probing
  -- rather than throwing every new request at a broken primary.
  redis.call('HSET', state, 'until', now+30000)
  redis.call('HDEL', state, 'probe', 'probe_until')
  touch()
 end
 return {'unchanged'}
elseif op == 'bind' then
 if sticky == state then return {'anonymous'} end
 local channel = ARGV[6]
 local current = redis.call('GET', sticky)
 -- Fixed ten minutes from first success on this channel: no renewal.
 if current == channel then return {'retained'} end
 -- Avoid an old concurrent success overwriting a newly selected binding.
 if not current or current == ARGV[7] then
  redis.call('SET', sticky, channel, 'PX', 600000)
  return {'bound'}
 end
 return {'retained'}
elseif op == 'unbind' then
 if sticky ~= state and redis.call('GET', sticky) == ARGV[6] then redis.call('DEL', sticky) end
 return {'unbound'}
end
return {'unknown'}
`)

func smartRouteRedis(r *smartRouteRequest, op string, extra ...string) ([]interface{}, error) {
	if !common.RedisEnabled || common.RDB == nil {
		return nil, fmt.Errorf("smart routing requires Redis")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	args := []interface{}{op, smartRouteNow().UnixMilli(), r.Token, r.Pair.Primary, r.Pair.Backup}
	for _, v := range extra {
		args = append(args, v)
	}
	result, err := smartRouteScript.Run(ctx, common.RDB, []string{r.Prefix + ":state", r.Prefix + ":failures", r.Sticky}, args...).Slice()
	if err != nil {
		return nil, err
	}
	return result, nil
}

func newSmartRouteRequest(c *gin.Context, p smartRoutePair, modelName string) *smartRouteRequest {
	hash := sha256.Sum256([]byte(p.Group + "\x00" + strconv.Itoa(p.Primary) + "\x00" + strconv.Itoa(p.Backup) + "\x00" + ratio_setting.RoutingMatchModelName(modelName)))
	// Common hash tag also keeps all keys in the same Redis Cluster slot.
	prefix := "smart_route:v1:{" + hex.EncodeToString(hash[:16]) + "}"
	token := make([]byte, 16)
	if _, err := rand.Read(token); err != nil {
		return nil
	}
	r := &smartRouteRequest{Pair: p, Model: modelName, Prefix: prefix, Sticky: prefix + ":state", Token: hex.EncodeToString(token), Tried: make(map[int]bool)}
	if uid := c.GetInt("id"); uid > 0 {
		r.Sticky = prefix + ":user:" + strconv.Itoa(uid)
	}
	return r
}

func smartChannelCovers(ch *model.Channel, group, modelName string) bool {
	return ch != nil && slices.Contains(strings.Split(ch.Group, ","), group) && (slices.Contains(ch.GetModels(), modelName) || slices.Contains(ch.GetModels(), ratio_setting.RoutingMatchModelName(modelName)))
}

// Called before legacy affinity and before retry priority selection. It never
// overrides explicit token/task pins or widens model/group/path permissions.
func selectSmartChannel(param *RetryParam) (*model.Channel, bool, error) {
	c := param.Ctx
	if c == nil || !common.RedisEnabled || common.RDB == nil {
		return nil, false, nil
	}
	if _, pinned, _ := GetChannelConstraints(c).ResolvedPin(); pinned {
		return nil, false, nil
	}
	var pair smartRoutePair
	found := false
	for _, p := range configuredSmartRoutes() {
		if p.Group == param.TokenGroup {
			pair = p
			found = true
			break
		}
	}
	if !found {
		return nil, false, nil
	}
	primary, err := model.CacheGetChannel(pair.Primary)
	if err != nil {
		return nil, false, nil
	}
	backup, err := model.CacheGetChannel(pair.Backup)
	if err != nil {
		return nil, false, nil
	}
	// No pretend fallback for search/fetch or any other unsupported model.
	if !smartChannelCovers(primary, pair.Group, param.ModelName) || !smartChannelCovers(backup, pair.Group, param.ModelName) {
		return nil, false, nil
	}
	var r *smartRouteRequest
	if value, ok := c.Get(smartRouteContextKey); ok {
		r, _ = value.(*smartRouteRequest)
		if r != nil && (r.Pair != pair || r.Model != param.ModelName) {
			r = nil
		}
	}
	if r == nil {
		r = newSmartRouteRequest(c, pair, param.ModelName)
		if r == nil {
			return nil, false, nil
		}
		c.Set(smartRouteContextKey, r)
	}
	usable := func(ch *model.Channel) bool {
		if ch == nil || ch.Status != common.ChannelStatusEnabled || r.Tried[ch.Id] || !model.IsChannelEnabledForGroupModel(pair.Group, param.ModelName, ch.Id) {
			return false
		}
		ok, _ := model.ChannelSatisfiesFilters(ch, param.ModelName, GetChannelConstraints(c).Filters)
		return ok
	}
	// A retry of the half-open primary must preserve its probe lease until the
	// backup result is known; reacquiring/releasing it here would lose escalation.
	if r.Tried[pair.Primary] {
		if usable(backup) {
			return backup, true, nil
		}
		return nil, true, fmt.Errorf("no eligible fallback in configured smart route")
	}
	result, err := smartRouteRedis(r, "select")
	if err != nil {
		// Redis outage fails open to existing routing, not to an unavailable gateway.
		c.Set(smartRouteContextKey, (*smartRouteRequest)(nil))
		return nil, false, nil
	}
	choice, reason, generation := fmt.Sprint(result[0]), fmt.Sprint(result[1]), fmt.Sprint(result[2])
	ch := primary
	if choice == "backup" {
		ch = backup
	}
	if !usable(ch) {
		if ch.Id == primary.Id {
			if reason == "probe" {
				_, _ = smartRouteRedis(r, "probe_failed")
			}
			ch = backup
		} else if reason == "sticky" && usable(primary) {
			ch = primary
		} else {
			ch = nil
		}
	}
	if ch == nil || !usable(ch) {
		return nil, true, fmt.Errorf("no eligible channel in configured smart route")
	}
	// Retain probe ownership across the fallback attempt in this request.
	if ch.Id == primary.Id && reason == "probe" {
		r.Probe = true
		r.ProbeGeneration = generation
	}
	RequestPolicy(c).AddEvent(PolicyEvent{ChannelID: ch.Id, Group: pair.Group, Decision: PolicyDecision{Action: "select", Reason: "smart_" + reason, Source: "smart_route"}})
	return ch, true, nil
}

func smartRequest(c *gin.Context) *smartRouteRequest {
	if c == nil {
		return nil
	}
	value, _ := c.Get(smartRouteContextKey)
	r, _ := value.(*smartRouteRequest)
	return r
}

func recordSmartFailure(c *gin.Context, channelID int, err *types.NewAPIError, source string) {
	r := smartRequest(c)
	if r == nil || err == nil || (channelID != r.Pair.Primary && channelID != r.Pair.Backup) {
		return
	}
	r.Tried[channelID] = true
	r.FailedSticky = channelID
	_, _ = smartRouteRedis(r, "unbind", strconv.Itoa(channelID))
	// Share the existing retry policy instead of maintaining a second status list.
	// A positive budget asks whether the error is eligible, not whether this
	// request has attempts left. Opening still requires successful fallback.
	if channelID == r.Pair.Primary && source != "local" && DecideRelayRetry(c, err, 1).Action == "retry" {
		r.PrimaryFailure = true
		r.FailureStatus = err.StatusCode
		if !r.FailureRecorded {
			_, _ = smartRouteRedis(r, "failure")
			r.FailureRecorded = true
		}
	} else if channelID == r.Pair.Primary && r.Probe {
		_, _ = smartRouteRedis(r, "probe_failed")
	}
}

func recordSmartSuccess(c *gin.Context, channelID int) {
	r := smartRequest(c)
	if r == nil || (channelID != r.Pair.Primary && channelID != r.Pair.Backup) {
		return
	}
	if channelID == r.Pair.Primary {
		_, _ = smartRouteRedis(r, "primary_success", r.ProbeGeneration)
	} else {
		probe, limited := "0", "0"
		if r.Probe {
			probe = "1"
		}
		if r.PrimaryFailure {
			limited = "1"
		}
		result, err := smartRouteRedis(r, "backup_success", probe, limited)
		if err == nil && len(result) > 0 && fmt.Sprint(result[0]) != "0" {
			RequestPolicy(c).AddEvent(PolicyEvent{ChannelID: r.Pair.Primary, Group: r.Pair.Group, Status: r.FailureStatus, Decision: PolicyDecision{Action: "cooldown", Reason: "upstream_failure_stage_" + fmt.Sprint(result[0]), Source: "smart_route"}})
			common.SysLog(fmt.Sprintf("smart_route cooldown group=%q model=%q primary=%d backup=%d stage=%v", r.Pair.Group, r.Model, r.Pair.Primary, r.Pair.Backup, result[0]))
		}
	}
	_, _ = smartRouteRedis(r, "bind", strconv.Itoa(channelID), strconv.Itoa(r.FailedSticky))
}

// Release the half-open lease even for cancellation, failed fallback, or a
// truncated stream. This does not extend a ten-minute user binding.
func FinishSmartRoute(c *gin.Context) {
	r := smartRequest(c)
	if r != nil && r.Probe {
		_, _ = smartRouteRedis(r, "probe_failed")
	}
}
