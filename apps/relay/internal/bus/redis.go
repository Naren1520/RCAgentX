package bus

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

const (
	redisPrefix = "rcagentx:relay:"

	redisOpTimeout      = 2 * time.Second
	redisHealthInterval = 3 * time.Second
	redisQueueSize      = 8192
	redisBatch          = 256 // messages or scripts per round trip
	redisInboxSize      = 4096
)

// The scripts read the clock from Redis so copies never compare their own
// clocks. Numbers are written with %.0f because Lua would otherwise print a
// large number in a rounded form.
var (
	// KEYS: owner, online set, sequence. ARGV: connection id, ttl ms, device id.
	claimScript = redis.NewScript(`
local t = redis.call('TIME')
local now = t[1] * 1000000 + t[2]
local last = tonumber(redis.call('GET', KEYS[3]) or '0')
if now <= last then now = last + 1 end
local seq = string.format('%.0f', now)
redis.call('SET', KEYS[3], seq)
redis.call('SET', KEYS[1], seq .. ':' .. ARGV[1], 'PX', ARGV[2])
local ms = math.floor(now / 1000)
redis.call('ZREMRANGEBYSCORE', KEYS[2], '-inf', string.format('%.0f', ms))
redis.call('ZADD', KEYS[2], string.format('%.0f', ms + ARGV[2]), ARGV[3])
redis.call('PEXPIRE', KEYS[2], ARGV[2] + 1000)
return seq`)

	// KEYS: owner, online set. ARGV: "seq:conn", seq, ttl ms, device id.
	refreshScript = redis.NewScript(`
local cur = redis.call('GET', KEYS[1])
if cur and cur ~= ARGV[1] then
  local seq = tonumber(string.match(cur, '^(%d+):') or '0')
  if seq > tonumber(ARGV[2]) then return 0 end
end
redis.call('SET', KEYS[1], ARGV[1], 'PX', ARGV[3])
local t = redis.call('TIME')
local ms = t[1] * 1000 + math.floor(t[2] / 1000)
redis.call('ZADD', KEYS[2], string.format('%.0f', ms + ARGV[3]), ARGV[4])
redis.call('PEXPIRE', KEYS[2], ARGV[3] + 1000)
return 1`)

	// KEYS: owner, online set. ARGV: "seq:conn", device id.
	releaseScript = redis.NewScript(`
if redis.call('GET', KEYS[1]) == ARGV[1] then
  redis.call('DEL', KEYS[1])
  redis.call('ZREM', KEYS[2], ARGV[2])
  return 1
end
return 0`)

	// KEYS: online set.
	onlineScript = redis.NewScript(`
local t = redis.call('TIME')
local ms = t[1] * 1000 + math.floor(t[2] / 1000)
return redis.call('ZRANGEBYSCORE', KEYS[1], '(' .. string.format('%.0f', ms), '+inf')`)
)

// Redis is the bus shared by several relay copies. Envelopes travel over
// pub/sub; presence lives in keys that expire unless the owning copy keeps
// refreshing them, so a copy that dies takes its laptops offline by itself.
type Redis struct {
	rdb  *redis.Client
	node string // marks our own publications so we can skip them

	healthy atomic.Bool
	out     chan queued
	wake    chan struct{}

	mu       sync.Mutex
	started  bool
	closed   bool
	sink     Sink
	ps       *redis.PubSub
	cancel   context.CancelFunc
	watched  map[string]watch // channel -> who it is for
	add, del map[string]struct{}
	want     uint64 // bumped by every watch change
	applied  uint64 // the value of want the subscriber has caught up to
	caughtUp chan struct{}

	wg sync.WaitGroup
}

// watch is where a channel's messages go. It comes from ids this copy
// verified when it subscribed, never from the message.
type watch struct {
	direction Direction
	userID    string
	deviceID  string // ToDevice only
}

type queued struct {
	channel string
	payload []byte
}

// wire is the pub/sub payload.
type wire struct {
	Origin   string          `json:"o"`
	Kind     Kind            `json:"k"`
	DeviceID string          `json:"dev,omitempty"`
	Online   bool            `json:"on,omitempty"`
	Seq      uint64          `json:"s,omitempty"`
	Data     json.RawMessage `json:"d,omitempty"`
}

// clientLog sends the Redis client's own messages to the debug log. During
// an outage it repeats the same dial error every few seconds; the bus logs
// the outage once itself.
type clientLog struct{}

func (clientLog) Printf(_ context.Context, format string, v ...any) {
	slog.Debug("redis client: " + fmt.Sprintf(format, v...))
}

var quietClient sync.Once

// NewRedis prepares a bus for a redis:// or rediss:// address. It does not
// connect: an unreachable server is reported by Healthy and retried.
func NewRedis(url string) (*Redis, error) {
	quietClient.Do(func() { redis.SetLogger(clientLog{}) })
	opt, err := redis.ParseURL(url)
	if err != nil {
		// The parse error repeats the address, which can hold a password.
		return nil, errors.New("RELAY_BUS_URL is not a valid redis:// address")
	}
	opt.DialTimeout = 3 * time.Second
	opt.ReadTimeout = redisOpTimeout
	opt.WriteTimeout = redisOpTimeout
	opt.MaxRetries = 1
	return &Redis{
		rdb:      redis.NewClient(opt),
		node:     uuid.NewString(),
		out:      make(chan queued, redisQueueSize),
		wake:     make(chan struct{}, 1),
		watched:  make(map[string]watch),
		add:      make(map[string]struct{}),
		del:      make(map[string]struct{}),
		caughtUp: make(chan struct{}),
	}, nil
}

func (r *Redis) Name() string { return "redis" }

func (r *Redis) Start(ctx context.Context, sink Sink) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return ErrClosed
	}
	if r.started {
		return errors.New("relay bus already started")
	}
	r.started, r.sink = true, sink

	ctx, r.cancel = context.WithCancel(ctx)
	r.ps = r.rdb.Subscribe(ctx)
	inbox := r.ps.Channel(redis.WithChannelSize(redisInboxSize), redis.WithChannelHealthCheckInterval(redisHealthInterval))

	r.check(ctx)
	r.wg.Add(4)
	go r.receiveLoop(ctx, inbox)
	go r.subscribeLoop(ctx)
	go r.publishLoop(ctx)
	go r.healthLoop(ctx)
	return nil
}

// Close stops the bus. It is safe to call more than once.
func (r *Redis) Close() error {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return nil
	}
	r.closed = true
	cancel, ps := r.cancel, r.ps
	r.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	var err error
	if ps != nil {
		err = ps.Close()
	}
	r.wg.Wait()
	r.healthy.Store(false)
	if cerr := r.rdb.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("close relay bus: %w", err)
	}
	return nil
}

func (r *Redis) Healthy() bool { return r.healthy.Load() }

// --- health ---------------------------------------------------------------

func (r *Redis) healthLoop(ctx context.Context) {
	defer r.wg.Done()
	t := time.NewTicker(redisHealthInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			r.check(ctx)
		}
	}
}

func (r *Redis) check(ctx context.Context) {
	pingCtx, cancel := context.WithTimeout(ctx, redisOpTimeout)
	err := r.rdb.Ping(pingCtx).Err()
	cancel()
	if ctx.Err() != nil {
		return
	}
	r.setHealthy(err)
}

// setHealthy records the outcome of talking to Redis and logs only when the
// state changes. Errors from the client name the host, never the password.
func (r *Redis) setHealthy(err error) {
	if err == nil {
		if !r.healthy.Swap(true) {
			slog.Info("relay bus connected")
		}
		return
	}
	if errors.Is(err, context.Canceled) {
		return
	}
	if r.healthy.Swap(false) {
		slog.Error("relay bus unreachable; only connections on the same relay copy can reach each other until it returns", "err", err)
	}
}

// ready gates calls that would otherwise wait on a dead server.
func (r *Redis) ready(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !r.healthy.Load() {
		return ErrUnavailable
	}
	return nil
}

// --- subscriptions --------------------------------------------------------

func browsersChannel(userID string) string { return redisPrefix + "b:" + userID }
func deviceChannel(userID, deviceID string) string {
	return redisPrefix + "d:" + userID + ":" + deviceID
}
func ownerKey(userID, deviceID string) string { return redisPrefix + "own:" + userID + ":" + deviceID }
func onlineKey(userID string) string          { return redisPrefix + "on:" + userID }

const sequenceKey = redisPrefix + "seq"

func (r *Redis) WatchBrowsers(userID string) {
	r.watch(browsersChannel(userID), watch{direction: ToBrowsers, userID: userID})
}

func (r *Redis) UnwatchBrowsers(userID string) { r.unwatch(browsersChannel(userID)) }

func (r *Redis) WatchDevice(userID, deviceID string) {
	r.watch(deviceChannel(userID, deviceID), watch{direction: ToDevice, userID: userID, deviceID: deviceID})
}

func (r *Redis) UnwatchDevice(userID, deviceID string) { r.unwatch(deviceChannel(userID, deviceID)) }

func (r *Redis) watch(channel string, w watch) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.watched[channel]; ok {
		return
	}
	r.watched[channel] = w
	delete(r.del, channel)
	r.add[channel] = struct{}{}
	r.changed()
}

func (r *Redis) unwatch(channel string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.watched[channel]; !ok {
		return
	}
	delete(r.watched, channel)
	delete(r.add, channel)
	r.del[channel] = struct{}{}
	r.changed()
}

// changed must be called with r.mu held.
func (r *Redis) changed() {
	r.want++
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

func (r *Redis) Sync(ctx context.Context) {
	r.mu.Lock()
	target := r.want
	for r.started && !r.closed && r.applied < target && r.healthy.Load() {
		wait := r.caughtUp
		r.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-wait:
		}
		r.mu.Lock()
	}
	r.mu.Unlock()
}

// subscribeLoop applies watch changes to the pub/sub connection. A failed
// call is not retried here: the client remembers the channel list and
// subscribes again by itself when it reconnects.
func (r *Redis) subscribeLoop(ctx context.Context) {
	defer r.wg.Done()
	for {
		select {
		case <-ctx.Done():
			return
		case <-r.wake:
		}
		r.mu.Lock()
		add, del, target := r.add, r.del, r.want
		r.add, r.del = make(map[string]struct{}), make(map[string]struct{})
		r.mu.Unlock()

		for _, batch := range batches(del) {
			if err := r.ps.Unsubscribe(ctx, batch...); err != nil {
				slog.Debug("relay bus unsubscribe failed", "err", err)
			}
		}
		for _, batch := range batches(add) {
			if err := r.ps.Subscribe(ctx, batch...); err != nil {
				slog.Debug("relay bus subscribe failed; it is retried on reconnect", "err", err)
			}
		}

		r.mu.Lock()
		r.applied = target
		close(r.caughtUp)
		r.caughtUp = make(chan struct{})
		r.mu.Unlock()
	}
}

func batches(set map[string]struct{}) [][]string {
	var out [][]string
	var cur []string
	for name := range set {
		cur = append(cur, name)
		if len(cur) == redisBatch {
			out, cur = append(out, cur), nil
		}
	}
	if len(cur) > 0 {
		out = append(out, cur)
	}
	return out
}

func (r *Redis) receiveLoop(ctx context.Context, inbox <-chan *redis.Message) {
	defer r.wg.Done()
	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-inbox:
			if !ok {
				return
			}
			r.dispatch(msg)
		}
	}
}

func (r *Redis) dispatch(msg *redis.Message) {
	r.mu.Lock()
	to, ok := r.watched[msg.Channel]
	receive := r.sink.Receive
	r.mu.Unlock()
	if !ok || receive == nil {
		return
	}
	var w wire
	if err := json.Unmarshal([]byte(msg.Payload), &w); err != nil {
		slog.Warn("relay bus message could not be read", "err", err)
		return
	}
	if w.Origin == r.node {
		return
	}
	m := Message{Kind: w.Kind, Direction: to.direction, UserID: to.userID, Online: w.Online, Seq: w.Seq, Data: w.Data}
	switch {
	case to.direction == ToDevice && (w.Kind == Envelope || w.Kind == Takeover):
		m.DeviceID = to.deviceID
	case to.direction == ToBrowsers && (w.Kind == Envelope || w.Kind == Presence) && w.DeviceID != "":
		m.DeviceID = w.DeviceID
	default:
		return
	}
	receive(m)
}

// --- publishing -----------------------------------------------------------

func (r *Redis) Publish(ctx context.Context, m Message) (int, error) {
	if err := r.ready(ctx); err != nil {
		return 0, err
	}
	payload, err := json.Marshal(wire{Origin: r.node, Kind: m.Kind, DeviceID: m.DeviceID, Online: m.Online, Seq: m.Seq, Data: m.Data})
	if err != nil {
		return 0, fmt.Errorf("encode relay bus message: %w", err)
	}

	if m.Direction == ToBrowsers {
		// Queued so a slow or dead bus never stalls a laptop's read loop.
		// One sender keeps a laptop's messages in order.
		select {
		case r.out <- queued{channel: browsersChannel(m.UserID), payload: payload}:
			return 0, nil
		default:
			return 0, ErrBacklog
		}
	}

	ctx, cancel := context.WithTimeout(ctx, redisOpTimeout)
	defer cancel()
	n, err := r.rdb.Publish(ctx, deviceChannel(m.UserID, m.DeviceID), payload).Result()
	if err != nil {
		r.setHealthy(err)
		return 0, fmt.Errorf("publish to relay bus: %w", err)
	}
	return int(n), nil
}

func (r *Redis) publishLoop(ctx context.Context) {
	defer r.wg.Done()
	batch := make([]queued, 0, redisBatch)
	for {
		batch = batch[:0]
		select {
		case <-ctx.Done():
			return
		case q := <-r.out:
			batch = append(batch, q)
		}
	fill:
		for len(batch) < redisBatch {
			select {
			case q := <-r.out:
				batch = append(batch, q)
			default:
				break fill
			}
		}

		err := r.ready(ctx)
		if err == nil {
			pipe := r.rdb.Pipeline()
			for _, q := range batch {
				pipe.Publish(ctx, q.channel, q.payload)
			}
			sendCtx, cancel := context.WithTimeout(ctx, redisOpTimeout)
			_, err = pipe.Exec(sendCtx)
			cancel()
			if err != nil {
				r.setHealthy(err)
			}
		}
		if err != nil && ctx.Err() == nil {
			r.mu.Lock()
			dropped := r.sink.Dropped
			r.mu.Unlock()
			if dropped != nil {
				dropped(ToBrowsers, len(batch), err)
			}
		}
	}
}

// --- presence -------------------------------------------------------------

func claimValue(c Claim) string { return strconv.FormatUint(c.Seq, 10) + ":" + c.ConnID }

func (r *Redis) Claim(ctx context.Context, c Claim, ttl time.Duration) (uint64, error) {
	if err := r.ready(ctx); err != nil {
		return 0, err
	}
	ctx, cancel := context.WithTimeout(ctx, redisOpTimeout)
	defer cancel()
	text, err := claimScript.Run(ctx, r.rdb,
		[]string{ownerKey(c.UserID, c.DeviceID), onlineKey(c.UserID), sequenceKey},
		c.ConnID, ttl.Milliseconds(), c.DeviceID).Text()
	if err != nil {
		return 0, fmt.Errorf("claim device on relay bus: %w", err)
	}
	seq, err := strconv.ParseUint(text, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("claim device on relay bus: unexpected reply: %w", err)
	}
	return seq, nil
}

type scriptCall struct {
	keys []string
	args []any
}

func (r *Redis) Refresh(ctx context.Context, claims []Claim, ttl time.Duration) ([]bool, error) {
	calls := make([]scriptCall, len(claims))
	for i, c := range claims {
		calls[i] = scriptCall{
			keys: []string{ownerKey(c.UserID, c.DeviceID), onlineKey(c.UserID)},
			args: []any{claimValue(c), strconv.FormatUint(c.Seq, 10), ttl.Milliseconds(), c.DeviceID},
		}
	}
	return r.heldAnswers(ctx, "refresh", refreshScript, calls)
}

func (r *Redis) Release(ctx context.Context, claims []Claim) ([]bool, error) {
	calls := make([]scriptCall, len(claims))
	for i, c := range claims {
		calls[i] = scriptCall{
			keys: []string{ownerKey(c.UserID, c.DeviceID), onlineKey(c.UserID)},
			args: []any{claimValue(c), c.DeviceID},
		}
	}
	return r.heldAnswers(ctx, "release", releaseScript, calls)
}

func (r *Redis) heldAnswers(ctx context.Context, what string, script *redis.Script, calls []scriptCall) ([]bool, error) {
	cmds, err := r.runScripts(ctx, script, calls)
	if err != nil {
		return nil, fmt.Errorf("%s devices on relay bus: %w", what, err)
	}
	held := make([]bool, len(cmds))
	for i, cmd := range cmds {
		n, err := cmd.Int()
		if err != nil {
			return nil, fmt.Errorf("%s devices on relay bus: %w", what, err)
		}
		held[i] = n == 1
	}
	return held, nil
}

func (r *Redis) Online(ctx context.Context, userIDs []string) ([][]string, error) {
	calls := make([]scriptCall, len(userIDs))
	for i, id := range userIDs {
		calls[i] = scriptCall{keys: []string{onlineKey(id)}}
	}
	cmds, err := r.runScripts(ctx, onlineScript, calls)
	if err != nil {
		return nil, fmt.Errorf("list online devices on relay bus: %w", err)
	}
	out := make([][]string, len(cmds))
	for i, cmd := range cmds {
		if out[i], err = cmd.StringSlice(); err != nil {
			return nil, fmt.Errorf("list online devices on relay bus: %w", err)
		}
	}
	return out, nil
}

// runScripts runs one script many times, a batch per round trip.
func (r *Redis) runScripts(ctx context.Context, script *redis.Script, calls []scriptCall) ([]*redis.Cmd, error) {
	if err := r.ready(ctx); err != nil {
		return nil, err
	}
	cmds := make([]*redis.Cmd, 0, len(calls))
	for start := 0; start < len(calls); start += redisBatch {
		batch := calls[start:min(start+redisBatch, len(calls))]
		got, err := r.runBatch(ctx, script, batch)
		if err != nil {
			return nil, err
		}
		cmds = append(cmds, got...)
	}
	return cmds, nil
}

func (r *Redis) runBatch(ctx context.Context, script *redis.Script, calls []scriptCall) ([]*redis.Cmd, error) {
	ctx, cancel := context.WithTimeout(ctx, redisOpTimeout)
	defer cancel()
	for attempt := 0; ; attempt++ {
		pipe := r.rdb.Pipeline()
		cmds := make([]*redis.Cmd, len(calls))
		for i, c := range calls {
			cmds[i] = script.EvalSha(ctx, pipe, c.keys, c.args...)
		}
		_, err := pipe.Exec(ctx)
		if err == nil {
			return cmds, nil
		}
		// A restarted server has forgotten the script: load it and go again.
		if attempt == 0 && redis.HasErrorPrefix(err, "NOSCRIPT") {
			if err := script.Load(ctx, r.rdb).Err(); err != nil {
				return nil, err
			}
			continue
		}
		return nil, err
	}
}
