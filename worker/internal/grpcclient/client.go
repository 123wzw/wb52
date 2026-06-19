package grpcclient

import (
	"context"
	"fmt"
	"io"
	"log"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/status"

	"github.com/crawler/worker/internal/config"
	crawler "github.com/crawler/worker/proto"
)

const (
	defaultInitialBackoff = 1 * time.Second
	defaultMaxBackoff     = 60 * time.Second
	defaultMaxRetries     = 0
	defaultMultiplier     = 2.0
	defaultJitter         = 0.2
)

type ConnState int32

const (
	StateDisconnected ConnState = iota
	StateConnecting
	StateConnected
	StateReconnecting
)

func (s ConnState) String() string {
	switch s {
	case StateDisconnected:
		return "DISCONNECTED"
	case StateConnecting:
		return "CONNECTING"
	case StateConnected:
		return "CONNECTED"
	case StateReconnecting:
		return "RECONNECTING"
	default:
		return "UNKNOWN"
	}
}

type Client struct {
	cfg       *config.Config
	conn      *grpc.ClientConn
	client    crawler.CrawlerServiceClient
	heartbeat crawler.CrawlerService_HeartbeatClient

	connState     atomic.Int32
	retryCount    atomic.Int32
	lastError     atomic.Value
	connectedAt   atomic.Value
	lastReconnect atomic.Value

	hbMutex   sync.Mutex
	hbCancel  context.CancelFunc
	connMutex sync.RWMutex
	running   atomic.Bool
	commandCh chan string

	initialBackoff time.Duration
	maxBackoff     time.Duration
	maxRetries     int
	multiplier     float64
	jitter         float64

	reconnectCh chan struct{}
	doneCh      chan struct{}
	wg          sync.WaitGroup
}

type ClientOption func(*Client)

func WithInitialBackoff(d time.Duration) ClientOption {
	return func(c *Client) { c.initialBackoff = d }
}

func WithMaxBackoff(d time.Duration) ClientOption {
	return func(c *Client) { c.maxBackoff = d }
}

func WithMaxRetries(n int) ClientOption {
	return func(c *Client) { c.maxRetries = n }
}

func WithMultiplier(m float64) ClientOption {
	return func(c *Client) { c.multiplier = m }
}

func WithJitter(j float64) ClientOption {
	return func(c *Client) { c.jitter = j }
}

func New(cfg *config.Config, opts ...ClientOption) *Client {
	c := &Client{
		cfg:            cfg,
		commandCh:      make(chan string, 100),
		initialBackoff: defaultInitialBackoff,
		maxBackoff:     defaultMaxBackoff,
		maxRetries:     defaultMaxRetries,
		multiplier:     defaultMultiplier,
		jitter:         defaultJitter,
		reconnectCh:    make(chan struct{}, 1),
		doneCh:         make(chan struct{}),
	}

	for _, opt := range opts {
		opt(c)
	}

	c.setState(StateDisconnected)
	return c
}

func (c *Client) Connect() error {
	if !c.running.CompareAndSwap(false, true) {
		return fmt.Errorf("client already running")
	}

	if err := c.connect(); err != nil {
		return err
	}

	c.wg.Add(2)
	go c.reconnectLoop()
	go c.heartbeatLoop()

	return nil
}

func (c *Client) connect() error {
	c.setState(StateConnecting)

	opts := []grpc.DialOption{
		grpc.WithInsecure(),
		grpc.WithKeepaliveParams(keepalive.ClientParameters{
			Time:                30 * time.Second,
			Timeout:             10 * time.Second,
			PermitWithoutStream: true,
		}),
		grpc.WithDefaultCallOptions(
			grpc.MaxCallRecvMsgSize(1024 * 1024 * 50),
			grpc.MaxCallSendMsgSize(1024 * 1024 * 50),
		),
		grpc.WithBlock(),
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	conn, err := grpc.DialContext(ctx, c.cfg.Master.Address(), opts...)
	if err != nil {
		c.setState(StateDisconnected)
		c.lastError.Store(fmt.Errorf("dial master: %w", err))
		return fmt.Errorf("dial master: %w", err)
	}

	c.connMutex.Lock()
	if c.conn != nil {
		c.conn.Close()
	}
	c.conn = conn
	c.client = crawler.NewCrawlerServiceClient(conn)
	c.connMutex.Unlock()

	c.connectedAt.Store(time.Now())
	c.setState(StateConnected)
	c.retryCount.Store(0)
	c.lastError.Store(nil)

	log.Printf("[gRPC] Connected to master at %s", c.cfg.Master.Address())
	return nil
}

func (c *Client) Disconnect() {
	if !c.running.CompareAndSwap(true, false) {
		return
	}

	close(c.doneCh)

	c.hbMutex.Lock()
	if c.hbCancel != nil {
		c.hbCancel()
	}
	c.hbMutex.Unlock()

	c.connMutex.Lock()
	if c.conn != nil {
		c.conn.Close()
		c.conn = nil
	}
	c.client = nil
	c.connMutex.Unlock()

	c.wg.Wait()
	close(c.commandCh)
	c.setState(StateDisconnected)
	log.Println("[gRPC] Client disconnected")
}

func (c *Client) triggerReconnect() {
	select {
	case c.reconnectCh <- struct{}{}:
	default:
	}
}

func (c *Client) reconnectLoop() {
	defer c.wg.Done()

	for c.running.Load() {
		select {
		case <-c.doneCh:
			return

		case <-c.reconnectCh:
			c.handleReconnect()
		}
	}
}

func (c *Client) handleReconnect() {
	if !c.running.Load() {
		return
	}

	c.setState(StateReconnecting)
	c.lastReconnect.Store(time.Now())

	for c.running.Load() {
		retryCount := c.retryCount.Add(1)

		if c.maxRetries > 0 && int(retryCount) > c.maxRetries {
			log.Printf("[gRPC] Max retries (%d) exceeded, giving up", c.maxRetries)
			c.setState(StateDisconnected)
			return
		}

		backoff := c.calculateBackoff(int(retryCount))
		log.Printf("[gRPC] Reconnect attempt %d, waiting %v...", retryCount, backoff)

		select {
		case <-c.doneCh:
			return
		case <-time.After(backoff):
		}

		if err := c.connect(); err != nil {
			log.Printf("[gRPC] Reconnect attempt %d failed: %v", retryCount, err)
			continue
		}

		log.Printf("[gRPC] Reconnected successfully after %d attempts", retryCount)
		return
	}
}

func (c *Client) calculateBackoff(attempt int) time.Duration {
	backoff := float64(c.initialBackoff) * math.Pow(c.multiplier, float64(attempt-1))

	if c.jitter > 0 {
		jitterAmount := backoff * c.jitter
		backoff += (math.Mod(float64(time.Now().UnixNano()), 2*jitterAmount) - jitterAmount)
	}

	if backoff > float64(c.maxBackoff) {
		backoff = float64(c.maxBackoff)
	}

	return time.Duration(backoff)
}

func (c *Client) heartbeatLoop() {
	defer c.wg.Done()

	for c.running.Load() {
		select {
		case <-c.doneCh:
			return
		default:
		}

		if !c.IsConnected() {
			time.Sleep(100 * time.Millisecond)
			continue
		}

		if err := c.runHeartbeatStream(); err != nil {
			log.Printf("[gRPC] Heartbeat stream error: %v", err)
			c.triggerReconnect()

			select {
			case <-c.doneCh:
				return
			case <-time.After(500 * time.Millisecond):
			}
		}
	}
}

func (c *Client) runHeartbeatStream() error {
	c.connMutex.RLock()
	client := c.client
	c.connMutex.RUnlock()

	if client == nil {
		return fmt.Errorf("client not connected")
	}

	ctx, cancel := context.WithCancel(context.Background())
	c.hbMutex.Lock()
	c.hbCancel = cancel
	c.hbMutex.Unlock()

	defer func() {
		cancel()
		c.hbMutex.Lock()
		c.heartbeat = nil
		c.hbMutex.Unlock()
	}()

	stream, err := client.Heartbeat(ctx)
	if err != nil {
		return fmt.Errorf("create heartbeat stream: %w", err)
	}

	c.hbMutex.Lock()
	c.heartbeat = stream
	c.hbMutex.Unlock()

	log.Println("[gRPC] Heartbeat stream established")

	errCh := make(chan error, 1)
	go func() {
		errCh <- c.receiveHeartbeatResponses(stream)
	}()

	select {
	case <-c.doneCh:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case err := <-errCh:
		return err
	}
}

func (c *Client) receiveHeartbeatResponses(stream crawler.CrawlerService_HeartbeatClient) error {
	for {
		resp, err := stream.Recv()
		if err != nil {
			if err == io.EOF || status.Code(err) == codes.Canceled {
				return nil
			}
			return fmt.Errorf("heartbeat recv: %w", err)
		}

		if resp.GetMessage() != "ok" && resp.GetMessage() != "" {
			select {
			case c.commandCh <- resp.GetMessage():
				log.Printf("[gRPC] Received command: %s", resp.GetMessage())
			default:
				log.Printf("[gRPC] Command channel full, dropping: %s", resp.GetMessage())
			}
		}
	}
}

func (c *Client) SendHeartbeat(nodeInfo *crawler.NodeInfo) error {
	c.hbMutex.Lock()
	defer c.hbMutex.Unlock()

	if c.heartbeat == nil {
		return fmt.Errorf("heartbeat stream not ready")
	}

	req := &crawler.HeartbeatRequest{
		Node: nodeInfo,
	}

	if err := c.heartbeat.Send(req); err != nil {
		c.triggerReconnect()
		return fmt.Errorf("send heartbeat: %w", err)
	}

	return nil
}

func (c *Client) FetchTasks(ctx context.Context, workerID string, maxTasks int32) ([]*crawler.Task, bool, error) {
	if !c.IsConnected() {
		return nil, false, fmt.Errorf("not connected to master")
	}

	c.connMutex.RLock()
	client := c.client
	c.connMutex.RUnlock()

	if client == nil {
		return nil, false, fmt.Errorf("client not initialized")
	}

	req := &crawler.FetchTaskRequest{
		WorkerId: workerID,
		MaxTasks: maxTasks,
	}

	resp, err := client.FetchTask(ctx, req)
	if err != nil {
		if isConnectionError(err) {
			c.triggerReconnect()
		}
		return nil, false, fmt.Errorf("fetch tasks: %w", err)
	}

	return resp.GetTasks(), resp.GetHasMore(), nil
}

func (c *Client) SubmitResult(ctx context.Context, result *crawler.TaskResult) (bool, string, error) {
	if !c.IsConnected() {
		return false, "", fmt.Errorf("not connected to master")
	}

	c.connMutex.RLock()
	client := c.client
	c.connMutex.RUnlock()

	if client == nil {
		return false, "", fmt.Errorf("client not initialized")
	}

	req := &crawler.SubmitResultRequest{
		Result: result,
	}

	resp, err := client.SubmitResult(ctx, req)
	if err != nil {
		if isConnectionError(err) {
			c.triggerReconnect()
		}
		return false, "", fmt.Errorf("submit result: %w", err)
	}

	return resp.GetAccepted(), resp.GetMessage(), nil
}

func (c *Client) UpdateTaskPhase(ctx context.Context, taskID string, workerID string, phase crawler.TaskPhase) (*crawler.UpdateTaskPhaseResponse, error) {
	if !c.IsConnected() {
		return nil, fmt.Errorf("not connected to master")
	}

	c.connMutex.RLock()
	client := c.client
	c.connMutex.RUnlock()

	if client == nil {
		return nil, fmt.Errorf("client not initialized")
	}

	req := &crawler.UpdateTaskPhaseRequest{
		TaskId:   taskID,
		WorkerId: workerID,
		Phase:    phase,
	}

	resp, err := client.UpdateTaskPhase(ctx, req)
	if err != nil {
		if isConnectionError(err) {
			c.triggerReconnect()
		}
		return nil, fmt.Errorf("update task phase: %w", err)
	}

	return resp, nil
}

func (c *Client) CommandChannel() <-chan string {
	return c.commandCh
}

func (c *Client) IsConnected() bool {
	return c.getState() == StateConnected
}

func (c *Client) GetState() ConnState {
	return c.getState()
}

func (c *Client) getState() ConnState {
	return ConnState(c.connState.Load())
}

func (c *Client) setState(s ConnState) {
	old := c.connState.Swap(int32(s))
	if ConnState(old) != s {
		log.Printf("[gRPC] State changed: %s -> %s", ConnState(old), s)
	}
}

func (c *Client) GetRetryCount() int {
	return int(c.retryCount.Load())
}

func (c *Client) GetLastError() error {
	if err, ok := c.lastError.Load().(error); ok {
		return err
	}
	return nil
}

func (c *Client) GetConnectedAt() time.Time {
	if t, ok := c.connectedAt.Load().(time.Time); ok {
		return t
	}
	return time.Time{}
}

func (c *Client) GetLastReconnect() time.Time {
	if t, ok := c.lastReconnect.Load().(time.Time); ok {
		return t
	}
	return time.Time{}
}

func isConnectionError(err error) bool {
	if err == nil {
		return false
	}

	code := status.Code(err)
	switch code {
	case codes.Unavailable, codes.DeadlineExceeded, codes.Canceled, codes.Internal:
		return true
	}

	return false
}
