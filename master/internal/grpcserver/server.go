package grpcserver

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/keepalive"

	"github.com/crawler/master/internal/config"
	"github.com/crawler/master/internal/heartbeat"
	"github.com/crawler/master/internal/models"
	"github.com/crawler/master/internal/scheduler"
	crawler "github.com/crawler/master/proto"
)

type Server struct {
	crawler.UnimplementedCrawlerServiceServer
	cfg       *config.Config
	scheduler *scheduler.Scheduler
	heartbeat *heartbeat.Manager
	grpc      *grpc.Server
	mu        sync.RWMutex
	streams   map[string]crawler.CrawlerService_HeartbeatServer
}

func New(cfg *config.Config, scheduler *scheduler.Scheduler, heartbeat *heartbeat.Manager) *Server {
	opts := []grpc.ServerOption{
		grpc.KeepaliveParams(keepalive.ServerParameters{
			MaxConnectionIdle: 5 * time.Minute,
			Time:              2 * time.Minute,
			Timeout:           20 * time.Second,
		}),
		grpc.KeepaliveEnforcementPolicy(keepalive.EnforcementPolicy{
			MinTime:             30 * time.Second,
			PermitWithoutStream: true,
		}),
		grpc.MaxRecvMsgSize(1024 * 1024 * 50),
		grpc.MaxSendMsgSize(1024 * 1024 * 50),
	}

	return &Server{
		cfg:       cfg,
		scheduler: scheduler,
		heartbeat: heartbeat,
		grpc:      grpc.NewServer(opts...),
		streams:   make(map[string]crawler.CrawlerService_HeartbeatServer),
	}
}

func (s *Server) Start() error {
	crawler.RegisterCrawlerServiceServer(s.grpc, s)

	addr := fmt.Sprintf(":%d", s.cfg.Server.GRPCPort)
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", addr, err)
	}

	go func() {
		if err := s.grpc.Serve(lis); err != nil {
			fmt.Printf("gRPC server error: %v\n", err)
		}
	}()

	fmt.Printf("gRPC server started on :%d\n", s.cfg.Server.GRPCPort)
	return nil
}

func (s *Server) Stop() {
	s.grpc.GracefulStop()
}

func (s *Server) Heartbeat(stream crawler.CrawlerService_HeartbeatServer) error {
	var workerID string
	defer func() {
		if workerID != "" {
			s.mu.Lock()
			delete(s.streams, workerID)
			s.mu.Unlock()
			ctx := context.Background()
			s.heartbeat.MarkNodeOffline(ctx, workerID)
		}
	}()

	for {
		req, err := stream.Recv()
		if err != nil {
			return err
		}

		nodeInfo := req.GetNode()
		if nodeInfo == nil {
			continue
		}

		workerID = nodeInfo.GetId()

		s.mu.Lock()
		s.streams[workerID] = stream
		s.mu.Unlock()

		ctx := stream.Context()
		node, err := s.heartbeat.HandleHeartbeat(ctx, nodeInfo)
		if err != nil {
			fmt.Printf("handle heartbeat error: %v\n", err)
			continue
		}

		resp := &crawler.HeartbeatResponse{
			Accepted:   true,
			ServerTime: time.Now().Unix(),
			Message:    "ok",
		}

		if err := stream.Send(resp); err != nil {
			return err
		}
	}
}

func (s *Server) FetchTask(ctx context.Context, req *crawler.FetchTaskRequest) (*crawler.FetchTaskResponse, error) {
	workerID := req.GetWorkerId()
	maxTasks := int(req.GetMaxTasks())

	if maxTasks <= 0 {
		maxTasks = 1
	}
	if maxTasks > 100 {
		maxTasks = 100
	}

	tasks, err := s.scheduler.FetchTasks(ctx, workerID, maxTasks)
	if err != nil {
		return nil, fmt.Errorf("fetch tasks: %w", err)
	}

	protoTasks := make([]*crawler.Task, 0, len(tasks))
	for _, task := range tasks {
		protoTasks = append(protoTasks, toProtoTask(task))
	}

	hasMore := len(tasks) == maxTasks

	return &crawler.FetchTaskResponse{
		Tasks:   protoTasks,
		HasMore: hasMore,
	}, nil
}

func (s *Server) SubmitResult(ctx context.Context, req *crawler.SubmitResultRequest) (*crawler.SubmitResultResponse, error) {
	protoResult := req.GetResult()
	if protoResult == nil {
		return &crawler.SubmitResultResponse{
			Accepted: false,
			Message:  "result is nil",
		}, nil
	}

	extractedDataJSON := ""
	if protoResult.GetExtractedData() != nil {
		if data, err := json.Marshal(protoResult.GetExtractedData()); err == nil {
			extractedDataJSON = string(data)
		}
	}

	result := &models.TaskResult{
		TaskID:        protoResult.GetTaskId(),
		URL:           protoResult.GetUrl(),
		Success:       protoResult.GetSuccess(),
		HTTPStatus:    protoResult.GetHttpStatus(),
		Content:       protoResult.GetContent(),
		ErrorMessage:  protoResult.GetErrorMessage(),
		LatencyMs:     protoResult.GetLatencyMs(),
		Phase:         models.TaskPhase(protoResult.GetPhase()),
		CompletedAt:   time.Unix(protoResult.GetCompletedAt(), 0),
		WorkerID:      protoResult.GetWorkerId(),
		ExtractedData: extractedDataJSON,
	}

	if err := s.scheduler.SubmitResult(ctx, result); err != nil {
		return &crawler.SubmitResultResponse{
			Accepted: false,
			Message:  err.Error(),
		}, nil
	}

	return &crawler.SubmitResultResponse{
		Accepted: true,
		Message:  "ok",
	}, nil
}

func (s *Server) UpdateTaskPhase(ctx context.Context, req *crawler.UpdateTaskPhaseRequest) (*crawler.UpdateTaskPhaseResponse, error) {
	taskID := req.GetTaskId()
	workerID := req.GetWorkerId()
	phase := models.TaskPhase(req.GetPhase())

	if taskID == "" || workerID == "" {
		return &crawler.UpdateTaskPhaseResponse{
			Accepted: false,
			Message:  "task_id and worker_id are required",
		}, nil
	}

	if err := s.scheduler.UpdateTaskPhase(ctx, taskID, workerID, phase); err != nil {
		return &crawler.UpdateTaskPhaseResponse{
			Accepted: false,
			Message:  err.Error(),
		}, nil
	}

	return &crawler.UpdateTaskPhaseResponse{
		Accepted: true,
		Message:  "ok",
	}, nil
}

func (s *Server) SendCommand(workerID string, command string) error {
	s.mu.RLock()
	stream, exists := s.streams[workerID]
	s.mu.RUnlock()

	if !exists {
		return fmt.Errorf("worker %s not connected", workerID)
	}

	resp := &crawler.HeartbeatResponse{
		Accepted:   true,
		ServerTime: time.Now().Unix(),
		Message:    command,
	}

	return stream.Send(resp)
}

func toProtoTask(task *models.Task) *crawler.Task {
	scheduledAt := int64(0)
	if task.ScheduledAt != nil {
		scheduledAt = task.ScheduledAt.Unix()
	}
	completedAt := int64(0)
	if task.CompletedAt != nil {
		completedAt = task.CompletedAt.Unix()
	}

	return &crawler.Task{
		Id:               task.ID,
		Url:              task.URL,
		Priority:         task.Priority,
		MaxRetries:       task.MaxRetries,
		RetryCount:       task.RetryCount,
		Status:           crawler.TaskStatus(task.Status),
		CreatedAt:        task.CreatedAt.Unix(),
		ScheduledAt:      scheduledAt,
		CompletedAt:      completedAt,
		AssignedWorkerId: task.AssignedWorkerID,
		Phase:            crawler.TaskPhase(task.Phase),
	}
}
