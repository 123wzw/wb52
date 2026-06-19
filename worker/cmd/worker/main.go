package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/google/uuid"

	"github.com/crawler/worker/internal/config"
	"github.com/crawler/worker/internal/crawler"
	"github.com/crawler/worker/internal/grpcclient"
	crawlerpb "github.com/crawler/worker/proto"
)

const (
	statusLogInterval = 30 * time.Second
)

type Worker struct {
	cfg             *config.Config
	client          *grpcclient.Client
	engine          *crawler.Engine
	taskSem         chan struct{}
	activeTasks     int32
	completedTasks int64
	failedTasks    int64
	lostResults    int64
	startedAt       time.Time
	hostname        string
	ip              string
	running         atomic.Bool
	paused          atomic.Bool

	connStateMu     sync.RWMutex
	lastConnState   grpcclient.ConnState
	lastStateChange time.Time
	disconnectedAt  time.Time

	stateLogTimer *time.Timer
}

func NewWorker(cfg *config.Config) (*Worker, error) {
	if cfg.Worker.ID == "" {
		cfg.Worker.ID = uuid.New().String()
	}

	hostname, _ := os.Hostname()
	ip := getOutboundIP()

	client := grpcclient.New(cfg,
		grpcclient.WithInitialBackoff(1*time.Second),
		grpcclient.WithMaxBackoff(60*time.Second),
		grpcclient.WithMultiplier(2.0),
		grpcclient.WithJitter(0.2),
		grpcclient.WithMaxRetries(0),
	)

	engine := crawler.NewEngine(&cfg.Crawler)

	w := &Worker{
		cfg:             cfg,
		client:          client,
		engine:          engine,
		taskSem:         make(chan struct{}, cfg.Worker.MaxConcurrentTasks),
		startedAt:       time.Now(),
		hostname:        hostname,
		ip:              ip,
		lastConnState:   grpcclient.StateDisconnected,
		lastStateChange: time.Now(),
	}

	engine.SetPhaseCallback(func(taskID string, phase crawlerpb.TaskPhase) {
		go w.reportPhase(taskID, phase)
	})

	w.running.Store(false)
	w.paused.Store(false)

	return w, nil
}

func (w *Worker) Start() error {
	if !w.running.CompareAndSwap(false, true) {
		return fmt.Errorf("worker already running")
	}

	log.Println("[Worker] Connecting to master...")
	if err := w.client.Connect(); err != nil {
		log.Printf("[Worker] Initial connection failed: %v", err)
		log.Println("[Worker] Will continue trying to reconnect in background...")
	}

	w.updateConnState()

	go w.heartbeatLoop()
	go w.fetchLoop()
	go w.commandLoop()
	go w.connStateMonitor()
	go w.statusLogger()

	return nil
}

func (w *Worker) Stop() {
	if !w.running.CompareAndSwap(true, false) {
		return
	}

	log.Println("[Worker] Shutting down...")

	w.client.Disconnect()
	w.engine.Close()

	active := atomic.LoadInt32(&w.activeTasks)
	completed := atomic.LoadInt64(&w.completedTasks)
	failed := atomic.LoadInt64(&w.failedTasks)
	lost := atomic.LoadInt64(&w.lostResults)

	log.Printf("[Worker] Final stats:")
	log.Printf("[Worker]   Uptime: %v", time.Since(w.startedAt))
	log.Printf("[Worker]   Active tasks: %d", active)
	log.Printf("[Worker]   Completed: %d", completed)
	log.Printf("[Worker]   Failed: %d", failed)
	log.Printf("[Worker]   Results lost (disconnect): %d", lost)

	log.Println("[Worker] Shutdown complete")
}

func (w *Worker) updateConnState() {
	w.connStateMu.Lock()
	defer w.connStateMu.Unlock()

	newState := w.client.GetState()
	if newState != w.lastConnState {
		oldState := w.lastConnState
		w.lastConnState = newState
		w.lastStateChange = time.Now()

		if newState == grpcclient.StateDisconnected || newState == grpcclient.StateReconnecting {
			w.disconnectedAt = time.Now()
		}

		log.Printf("[Worker] Connection state: %s -> %s", oldState, newState)

		if newState == grpcclient.StateConnected && oldState != grpcclient.StateConnecting {
			disconnectDuration := time.Since(w.disconnectedAt)
			log.Printf("[Worker] Reconnected after %v", disconnectDuration)
		}
	}
}

func (w *Worker) connStateMonitor() {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	for w.running.Load() {
		<-ticker.C
		w.updateConnState()
	}
}

func (w *Worker) statusLogger() {
	ticker := time.NewTicker(statusLogInterval)
	defer ticker.Stop()

	for w.running.Load() {
		<-ticker.C

		active := atomic.LoadInt32(&w.activeTasks)
		completed := atomic.LoadInt64(&w.completedTasks)
		failed := atomic.LoadInt64(&w.failedTasks)
		lost := atomic.LoadInt64(&w.lostResults)
		state := w.client.GetState()
		retryCount := w.client.GetRetryCount()
		connectedFor := time.Duration(0)
		if w.client.IsConnected() {
			connectedFor = time.Since(w.client.GetConnectedAt())
		}

		log.Printf("[Worker] Status:")
		log.Printf("[Worker]   State: %s, Retries: %d", state, retryCount)
		log.Printf("[Worker]   Connected: %v", connectedFor)
		log.Printf("[Worker]   Tasks: active=%d, completed=%d, failed=%d, lost=%d",
			active, completed, failed, lost)
		log.Printf("[Worker]   Uptime: %v", time.Since(w.startedAt))
	}
}

func (w *Worker) heartbeatLoop() {
	ticker := time.NewTicker(time.Duration(w.cfg.Worker.HeartbeatInterval) * time.Second)
	defer ticker.Stop()

	consecutiveFailures := 0

	for w.running.Load() {
		<-ticker.C

		if !w.client.IsConnected() {
			continue
		}

		nodeInfo := w.getNodeInfo()
		if err := w.client.SendHeartbeat(nodeInfo); err != nil {
			consecutiveFailures++
			if consecutiveFailures == 1 || consecutiveFailures%5 == 0 {
				log.Printf("[Worker] Send heartbeat failed (%d consecutive): %v", consecutiveFailures, err)
			}
			continue
		}

		if consecutiveFailures > 0 {
			log.Printf("[Worker] Heartbeat recovered after %d failures", consecutiveFailures)
		}
		consecutiveFailures = 0
	}
}

func (w *Worker) fetchLoop() {
	ticker := time.NewTicker(time.Duration(w.cfg.Worker.FetchInterval) * time.Second)
	defer ticker.Stop()

	consecutiveFailures := 0

	for w.running.Load() {
		<-ticker.C

		if w.paused.Load() {
			continue
		}

		if !w.client.IsConnected() {
			if consecutiveFailures == 0 {
				state := w.client.GetState()
				log.Printf("[Worker] Not connected (%s), pausing task fetch", state)
			}
			consecutiveFailures++
			continue
		}

		if consecutiveFailures > 0 {
			log.Printf("[Worker] Connection restored, resuming task fetch after %d missed cycles", consecutiveFailures)
		}
		consecutiveFailures = 0

		active := atomic.LoadInt32(&w.activeTasks)
		available := w.cfg.Worker.MaxConcurrentTasks - int(active)

		if available <= 0 {
			continue
		}

		if available > w.cfg.Worker.TaskBatchSize {
			available = w.cfg.Worker.TaskBatchSize
		}

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		tasks, hasMore, err := w.client.FetchTasks(ctx, w.cfg.Worker.ID, int32(available))
		cancel()

		if err != nil {
			log.Printf("[Worker] Fetch tasks failed: %v", err)
			continue
		}

		if len(tasks) > 0 {
			log.Printf("[Worker] Fetched %d tasks (has_more=%v)", len(tasks), hasMore)
		}

		for _, task := range tasks {
			select {
			case w.taskSem <- struct{}{}:
				atomic.AddInt32(&w.activeTasks, 1)
				go w.executeTask(task)
			default:
				log.Printf("[Worker] Task semaphore full, dropping task %s", task.GetId())
			}
		}

		if hasMore {
			time.Sleep(100 * time.Millisecond)
		}
	}
}

func (w *Worker) executeTask(task *crawlerpb.Task) {
	defer atomic.AddInt32(&w.activeTasks, -1)
	defer func() { <-w.taskSem }()

	defer func() {
		if r := recover(); r != nil {
			log.Printf("[Worker] Task %s panicked: %v", task.GetId(), r)
			w.submitFailedResult(task, fmt.Sprintf("panic: %v", r))
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(w.cfg.Crawler.Timeout+5)*time.Second)
	defer cancel()

	result := w.engine.Crawl(ctx, task)

	pbResult := &crawlerpb.TaskResult{
		TaskId:        result.TaskID,
		Url:           result.URL,
		Success:       result.Success,
		HttpStatus:    result.HTTPStatus,
		Content:       result.Content,
		ErrorMessage:  result.ErrorMessage,
		LatencyMs:     result.LatencyMs,
		CompletedAt:   time.Now().Unix(),
		WorkerId:      w.cfg.Worker.ID,
		ExtractedData: result.ExtractedData,
	}

	if !w.client.IsConnected() {
		atomic.AddInt64(&w.lostResults, 1)
		log.Printf("[Worker] Not connected, cannot submit result for task %s (lost count: %d)",
			task.GetId(), atomic.LoadInt64(&w.lostResults))
		if result.Success {
			atomic.AddInt64(&w.completedTasks, 1)
		} else {
			atomic.AddInt64(&w.failedTasks, 1)
		}
		return
	}

	submitCtx, submitCancel := context.WithTimeout(context.Background(), 10*time.Second)
	accepted, message, err := w.client.SubmitResult(submitCtx, pbResult)
	submitCancel()

	if err != nil {
		atomic.AddInt64(&w.lostResults, 1)
		log.Printf("[Worker] Submit result failed for task %s: %v (lost count: %d)",
			task.GetId(), err, atomic.LoadInt64(&w.lostResults))
	} else if !accepted {
		log.Printf("[Worker] Result rejected for task %s: %s", task.GetId(), message)
	}

	if result.Success {
		atomic.AddInt64(&w.completedTasks, 1)
	} else {
		atomic.AddInt64(&w.failedTasks, 1)
	}

	if result.Success && w.cfg.Crawler.FollowLinks && len(result.FollowedURLs) > 0 {
		log.Printf("[Worker] Task %s completed, found %d links", task.GetId(), len(result.FollowedURLs))
	}
}

func (w *Worker) submitFailedResult(task *crawlerpb.Task, errMsg string) {
	if !w.client.IsConnected() {
		atomic.AddInt64(&w.lostResults, 1)
		log.Printf("[Worker] Not connected, cannot submit failure for task %s", task.GetId())
		return
	}

	pbResult := &crawlerpb.TaskResult{
		TaskId:        task.GetId(),
		Url:           task.GetUrl(),
		Success:       false,
		ErrorMessage:  errMsg,
		CompletedAt:   time.Now().Unix(),
		WorkerId:      w.cfg.Worker.ID,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	_, _, err := w.client.SubmitResult(ctx, pbResult)
	cancel()

	if err != nil {
		atomic.AddInt64(&w.lostResults, 1)
		log.Printf("[Worker] Submit failed result error: %v", err)
	}

	atomic.AddInt64(&w.failedTasks, 1)
}

func (w *Worker) reportPhase(taskID string, phase crawlerpb.TaskPhase) {
	if !w.client.IsConnected() {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := w.client.UpdateTaskPhase(ctx, taskID, w.cfg.Worker.ID, phase)
	if err != nil {
		if phase == crawlerpb.TaskPhase_PHASE_DOWNLOADING {
			log.Printf("[Worker] Report phase failed for task %s: %v (non-critical)", taskID, err)
		}
	}
}

func (w *Worker) commandLoop() {
	for cmd := range w.client.CommandChannel() {
		log.Printf("[Worker] Received command: %s", cmd)
		switch cmd {
		case "pause":
			if w.paused.CompareAndSwap(false, true) {
				log.Println("[Worker] Task fetching paused")
			}
		case "resume":
			if w.paused.CompareAndSwap(true, false) {
				log.Println("[Worker] Task fetching resumed")
			}
		case "stop":
			log.Println("[Worker] Stop command received")
			w.Stop()
			os.Exit(0)
		default:
			log.Printf("[Worker] Unknown command: %s", cmd)
		}
	}
}

func (w *Worker) getNodeInfo() *crawlerpb.NodeInfo {
	var memStats runtime.MemStats
	runtime.ReadMemStats(&memStats)

	active := atomic.LoadInt32(&w.activeTasks)
	completed := atomic.LoadInt64(&w.completedTasks)
	failed := atomic.LoadInt64(&w.failedTasks)

	status := crawlerpb.NodeStatus_NODE_ONLINE
	if int(active) >= w.cfg.Worker.MaxConcurrentTasks {
		status = crawlerpb.NodeStatus_NODE_BUSY
	}

	if !w.client.IsConnected() {
		status = crawlerpb.NodeStatus_NODE_OFFLINE
	}

	return &crawlerpb.NodeInfo{
		Id:                 w.cfg.Worker.ID,
		Hostname:           w.hostname,
		Ip:                 w.ip,
		CpuCores:           int32(runtime.NumCPU()),
		MemoryTotal:        int64(memStats.Sys),
		MemoryUsed:         int64(memStats.Alloc),
		ActiveTasks:        active,
		MaxConcurrentTasks: int32(w.cfg.Worker.MaxConcurrentTasks),
		Status:             status,
		LastHeartbeat:      time.Now().Unix(),
		StartedAt:          w.startedAt.Unix(),
		TasksCompleted:     completed,
		TasksFailed:        failed,
	}
}

func getOutboundIP() string {
	conn, err := net.Dial("udp", "8.8.8.8:80")
	if err != nil {
		return "127.0.0.1"
	}
	defer conn.Close()

	localAddr := conn.LocalAddr().(*net.UDPAddr)
	return localAddr.IP.String()
}

func main() {
	configPath := flag.String("config", "config.yaml", "path to config file")
	workerID := flag.String("id", "", "worker ID (optional, auto-generated if not set)")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("[Worker] Load config failed: %v", err)
	}

	if *workerID != "" {
		cfg.Worker.ID = *workerID
	}

	worker, err := NewWorker(cfg)
	if err != nil {
		log.Fatalf("[Worker] Create worker failed: %v", err)
	}

	if err := worker.Start(); err != nil {
		log.Fatalf("[Worker] Start failed: %v", err)
	}
	defer worker.Stop()

	fmt.Printf("\n========================================\n")
	fmt.Printf("  Crawler Worker Started\n")
	fmt.Printf("========================================\n")
	fmt.Printf("  Worker ID: %s\n", cfg.Worker.ID)
	fmt.Printf("  Hostname: %s\n", worker.hostname)
	fmt.Printf("  IP: %s\n", worker.ip)
	fmt.Printf("  Master: %s\n", cfg.Master.Address())
	fmt.Printf("  Max Concurrent: %d\n", cfg.Worker.MaxConcurrentTasks)
	fmt.Printf("  Heartbeat: %ds\n", cfg.Worker.HeartbeatInterval)
	fmt.Printf("  Fetch Interval: %ds\n", cfg.Worker.FetchInterval)
	fmt.Printf("========================================\n\n")

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	fmt.Println("\n[Worker] Received shutdown signal")
}
