package httpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/crawler/master/internal/alerter"
	"github.com/crawler/master/internal/cache"
	"github.com/crawler/master/internal/config"
	"github.com/crawler/master/internal/grpcserver"
	"github.com/crawler/master/internal/heartbeat"
	"github.com/crawler/master/internal/models"
	"github.com/crawler/master/internal/scheduler"
)

type Server struct {
	cfg       *config.Config
	db        *gorm.DB
	cache     *cache.Cache
	scheduler *scheduler.Scheduler
	heartbeat *heartbeat.Manager
	grpc      *grpcserver.Server
	alerter   *alerter.Alerter
	engine    *gin.Engine
	http      *http.Server
}

func New(cfg *config.Config, db *gorm.DB, cache *cache.Cache,
	scheduler *scheduler.Scheduler, heartbeat *heartbeat.Manager, grpcServer *grpcserver.Server, alerterMgr *alerter.Alerter) *Server {

	gin.SetMode(gin.ReleaseMode)
	engine := gin.New()

	engine.Use(gin.Recovery())
	engine.Use(cors.New(cors.Config{
		AllowAllOrigins:  true,
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"*"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}))

	s := &Server{
		cfg:       cfg,
		db:        db,
		cache:     cache,
		scheduler: scheduler,
		heartbeat: heartbeat,
		grpc:      grpcServer,
		alerter:   alerterMgr,
		engine:    engine,
	}

	s.registerRoutes()
	return s
}

func (s *Server) registerRoutes() {
	api := s.engine.Group("/api/v1")
	{
		stats := api.Group("/stats")
		{
			stats.GET("/overview", s.getOverviewStats)
			stats.GET("/task", s.getTaskStats)
			stats.GET("/node", s.getNodeStats)
			stats.GET("/trend", s.getTrendStats)
		}

		tasks := api.Group("/tasks")
		{
			tasks.GET("", s.listTasks)
			tasks.GET("/:id", s.getTask)
			tasks.POST("", s.createTasks)
			tasks.POST("/batch", s.createTasks)
			tasks.GET("/:id/results", s.getTaskResults)
		}

		nodes := api.Group("/nodes")
		{
			nodes.GET("", s.listNodes)
			nodes.GET("/:id", s.getNode)
			nodes.POST("/:id/command", s.sendCommand)
			nodes.POST("/:id/enable", s.enableNode)
		}

		results := api.Group("/results")
		{
			results.GET("", s.listResults)
		}

		alerts := api.Group("/alerts")
		{
			alerts.GET("", s.listAlerts)
			alerts.GET("/active", s.getActiveAlerts)
			alerts.PUT("/:id/ack", s.acknowledgeAlert)
		}

		stats.GET("/phases", s.getPhaseStats)
	}

	s.engine.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
}

func (s *Server) Start() error {
	addr := fmt.Sprintf(":%d", s.cfg.Server.HTTPPort)
	s.http = &http.Server{
		Addr:    addr,
		Handler: s.engine,
	}

	go func() {
		if err := s.http.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			fmt.Printf("HTTP server error: %v\n", err)
		}
	}()

	fmt.Printf("HTTP server started on :%d\n", s.cfg.Server.HTTPPort)
	return nil
}

func (s *Server) Stop() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return s.http.Shutdown(ctx)
}

func (s *Server) getOverviewStats(c *gin.Context) {
	ctx := c.Request.Context()

	taskStats, err := s.scheduler.GetTaskStats(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	nodeStats, err := s.scheduler.GetNodeStats(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	queueLen, _ := s.cache.GetQueueLength(ctx)
	activeTasks := s.heartbeat.GetActiveTasksCount(ctx)

	c.JSON(http.StatusOK, gin.H{
		"task_stats":    taskStats,
		"node_stats":    nodeStats,
		"queue_length":  queueLen,
		"active_tasks":  activeTasks,
	})
}

func (s *Server) getTaskStats(c *gin.Context) {
	ctx := c.Request.Context()
	stats, err := s.scheduler.GetTaskStats(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, stats)
}

func (s *Server) getNodeStats(c *gin.Context) {
	ctx := c.Request.Context()
	stats, err := s.scheduler.GetNodeStats(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, stats)
}

func (s *Server) getTrendStats(c *gin.Context) {
	ctx := c.Request.Context()
	hours := 24
	if h := c.Query("hours"); h != "" {
		if val, err := strconv.Atoi(h); err == nil && val > 0 {
			hours = val
		}
	}

	type TrendPoint struct {
		Time      string `json:"time"`
		Completed int64  `json:"completed"`
		Failed    int64  `json:"failed"`
	}

	points := make([]TrendPoint, 0, hours)
	now := time.Now().Truncate(time.Hour)

	for i := hours - 1; i >= 0; i-- {
		t := now.Add(-time.Duration(i) * time.Hour)
		nextT := t.Add(time.Hour)

		var completed, failed int64
		s.db.Model(&models.TaskResult{}).
			Where("success = ? AND completed_at BETWEEN ? AND ?", true, t, nextT).
			Count(&completed)
		s.db.Model(&models.TaskResult{}).
			Where("success = ? AND completed_at BETWEEN ? AND ?", false, t, nextT).
			Count(&failed)

		points = append(points, TrendPoint{
			Time:      t.Format("2006-01-02 15:00"),
			Completed: completed,
			Failed:    failed,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"trend": points,
	})
}

func (s *Server) listTasks(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	status := c.Query("status")

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	query := s.db.Model(&models.Task{})
	if status != "" {
		if s, err := strconv.Atoi(status); err == nil {
			query = query.Where("status = ?", s)
		}
	}

	var total int64
	query.Count(&total)

	var tasks []models.Task
	offset := (page - 1) * pageSize
	query.Order("created_at DESC").Offset(offset).Limit(pageSize).Find(&tasks)

	c.JSON(http.StatusOK, gin.H{
		"items": tasks,
		"total": total,
		"page":  page,
		"size":  pageSize,
	})
}

func (s *Server) getTask(c *gin.Context) {
	id := c.Param("id")
	var task models.Task
	if err := s.db.Where("id = ?", id).First(&task).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "task not found"})
		return
	}
	c.JSON(http.StatusOK, task)
}

type CreateTasksRequest struct {
	URLs       []string `json:"urls" binding:"required,min=1"`
	Priority   int32    `json:"priority"`
	MaxRetries int32    `json:"max_retries"`
}

func (s *Server) createTasks(c *gin.Context) {
	var req CreateTasksRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	ctx := c.Request.Context()
	tasks, err := s.scheduler.CreateTasks(ctx, req.URLs, req.Priority, req.MaxRetries)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"created": len(tasks),
		"total":   len(req.URLs),
		"tasks":   tasks,
	})
}

func (s *Server) getTaskResults(c *gin.Context) {
	taskID := c.Param("id")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))

	var results []models.TaskResult
	var total int64

	query := s.db.Model(&models.TaskResult{}).Where("task_id = ?", taskID)
	query.Count(&total)
	query.Order("completed_at DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&results)

	for i := range results {
		if results[i].ExtractedData != "" {
			var data map[string]interface{}
			if err := json.Unmarshal([]byte(results[i].ExtractedData), &data); err == nil {
				results[i].ExtractedData = ""
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"items": results,
		"total": total,
		"page":  page,
		"size":  pageSize,
	})
}

func (s *Server) listNodes(c *gin.Context) {
	ctx := c.Request.Context()
	nodes, err := s.heartbeat.GetAllNodes(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": nodes})
}

func (s *Server) getNode(c *gin.Context) {
	ctx := c.Request.Context()
	id := c.Param("id")
	node, err := s.heartbeat.GetNode(ctx, id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "node not found"})
		return
	}
	c.JSON(http.StatusOK, node)
}

type SendCommandRequest struct {
	Command string `json:"command" binding:"required"`
}

func (s *Server) sendCommand(c *gin.Context) {
	nodeID := c.Param("id")
	var req SendCommandRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := s.grpc.SendCommand(nodeID, req.Command); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "sent"})
}

func (s *Server) listResults(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	success := c.Query("success")
	workerID := c.Query("worker_id")

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	query := s.db.Model(&models.TaskResult{})
	if success != "" {
		if s, err := strconv.ParseBool(success); err == nil {
			query = query.Where("success = ?", s)
		}
	}
	if workerID != "" {
		query = query.Where("worker_id = ?", workerID)
	}

	var total int64
	query.Count(&total)

	var results []models.TaskResult
	offset := (page - 1) * pageSize
	query.Order("completed_at DESC").Offset(offset).Limit(pageSize).Find(&results)

	c.JSON(http.StatusOK, gin.H{
		"items": results,
		"total": total,
		"page":  page,
		"size":  pageSize,
	})
}

func (s *Server) getPhaseStats(c *gin.Context) {
	ctx := c.Request.Context()
	stats, err := s.scheduler.GetPhaseStats(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, stats)
}

func (s *Server) listAlerts(c *gin.Context) {
	ctx := c.Request.Context()
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	alerts, total, err := s.alerter.GetAllAlerts(ctx, page, pageSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"items": alerts,
		"total": total,
		"page":  page,
		"size":  pageSize,
	})
}

func (s *Server) getActiveAlerts(c *gin.Context) {
	ctx := c.Request.Context()
	alerts, err := s.alerter.GetActiveAlerts(ctx, 50)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": alerts})
}

type AckAlertRequest struct {
	AckedBy string `json:"acked_by"`
}

func (s *Server) acknowledgeAlert(c *gin.Context) {
	ctx := c.Request.Context()
	alertID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid alert id"})
		return
	}

	var req AckAlertRequest
	ackedBy := "admin"
	if c.ShouldBindJSON(&req) == nil && req.AckedBy != "" {
		ackedBy = req.AckedBy
	}

	if err := s.alerter.AcknowledgeAlert(ctx, alertID, ackedBy); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "acknowledged"})
}

func (s *Server) enableNode(c *gin.Context) {
	ctx := c.Request.Context()
	nodeID := c.Param("id")

	if err := s.alerter.EnableNode(ctx, nodeID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "enabled"})
}
