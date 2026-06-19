package scheduler

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/crawler/master/internal/alerter"
	"github.com/crawler/master/internal/cache"
	"github.com/crawler/master/internal/config"
	"github.com/crawler/master/internal/models"
)

type Scheduler struct {
	cfg     *config.Config
	db      *gorm.DB
	cache   *cache.Cache
	alerter *alerter.Alerter
	mu      sync.RWMutex
	ctx     context.Context
	cancel  context.CancelFunc
}

func New(cfg *config.Config, db *gorm.DB, cache *cache.Cache, alerter *alerter.Alerter) *Scheduler {
	ctx, cancel := context.WithCancel(context.Background())
	return &Scheduler{
		cfg:     cfg,
		db:      db,
		cache:   cache,
		alerter: alerter,
		ctx:     ctx,
		cancel:  cancel,
	}
}

func (s *Scheduler) Start() {
	if err := s.Recover(); err != nil {
		log.Printf("[Scheduler] Recovery warning: %v", err)
	}

	go s.startTimeoutScanner()
	go s.startHeartbeatChecker()
}

func (s *Scheduler) Stop() {
	s.cancel()
}

func (s *Scheduler) CreateTasks(ctx context.Context, urls []string, priority int32, maxRetries int32) ([]*models.Task, error) {
	if maxRetries <= 0 {
		maxRetries = int32(s.cfg.Scheduler.MaxRetries)
	}

	tasks := make([]*models.Task, 0, len(urls))
	now := time.Now()

	for _, url := range urls {
		locked, _, err := s.cache.CheckURLLocked(ctx, url)
		if err != nil {
			return nil, err
		}
		if locked {
			continue
		}

		var existingTask models.Task
		result := s.db.Where("url = ? AND status IN (?)", url, []models.TaskStatus{models.TaskPending, models.TaskRunning}).First(&existingTask)
		if result.Error == nil {
			continue
		}

		task := &models.Task{
			ID:         uuid.New().String(),
			URL:        url,
			Priority:   priority,
			MaxRetries: maxRetries,
			RetryCount: 0,
			Status:     models.TaskPending,
			CreatedAt:  now,
			LockKey:    generateLockKey(url),
		}

		if err := s.db.Create(task).Error; err != nil {
			return nil, fmt.Errorf("create task: %w", err)
		}

		if err := s.cache.EnqueueTask(ctx, task.ID, int(priority)); err != nil {
			return nil, fmt.Errorf("enqueue task: %w", err)
		}

		tasks = append(tasks, task)
	}

	return tasks, nil
}

func (s *Scheduler) FetchTasks(ctx context.Context, workerID string, maxTasks int) ([]*models.Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	taskIDs, err := s.cache.DequeueTasks(ctx, maxTasks)
	if err != nil {
		return nil, err
	}
	if len(taskIDs) == 0 {
		return []*models.Task{}, nil
	}

	var tasks []*models.Task
	if err := s.db.Where("id IN ?", taskIDs).Find(&tasks).Error; err != nil {
		return nil, fmt.Errorf("find tasks: %w", err)
	}

	now := time.Now()
	validTasks := make([]*models.Task, 0)
	lockTTL := time.Duration(s.cfg.Scheduler.TaskTimeout) * time.Second

	for _, task := range tasks {
		ok, err := s.cache.AcquireURLLock(ctx, task.URL, task.ID, lockTTL)
		if err != nil {
			continue
		}
		if !ok {
			continue
		}

		task.Status = models.TaskRunning
		task.Phase = models.PhaseQueuing
		task.ScheduledAt = &now
		task.AssignedWorkerID = workerID
		task.LockExpiresAt = &[]time.Time{now.Add(lockTTL)}[0]

		if err := s.db.Save(task).Error; err != nil {
			s.cache.ReleaseURLLock(ctx, task.URL, task.ID)
			continue
		}

		if err := s.cache.AddRunningTask(ctx, task.ID); err != nil {
			continue
		}

		validTasks = append(validTasks, task)
	}

	return validTasks, nil
}

func (s *Scheduler) SubmitResult(ctx context.Context, result *models.TaskResult) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	var task models.Task
	if err := s.db.Where("id = ?", result.TaskID).First(&task).Error; err != nil {
		return fmt.Errorf("task not found: %w", err)
	}

	if err := s.db.Create(result).Error; err != nil {
		return fmt.Errorf("create result: %w", err)
	}

	now := time.Now()
	task.CompletedAt = &now

	if result.Success {
		task.Status = models.TaskCompleted
	} else {
		task.RetryCount++
		if task.RetryCount >= task.MaxRetries {
			task.Status = models.TaskFailed
		} else {
			task.Status = models.TaskPending
			task.Phase = models.PhaseQueuing
			task.ScheduledAt = nil
			task.AssignedWorkerID = ""
		}
	}

	if err := s.db.Save(&task).Error; err != nil {
		return fmt.Errorf("update task: %w", err)
	}

	s.cache.ReleaseURLLock(ctx, task.URL, task.ID)
	s.cache.RemoveRunningTask(ctx, task.ID)

	if task.Status == models.TaskPending {
		if err := s.cache.EnqueueTask(ctx, task.ID, int(task.Priority)); err != nil {
			return fmt.Errorf("requeue task: %w", err)
		}
	}

	if result.Success {
		s.cache.IncrementStats(ctx, "completed", 1)
		s.alerter.OnTaskSuccess(ctx, result.WorkerID)
	} else if task.Status == models.TaskFailed {
		s.cache.IncrementStats(ctx, "failed", 1)
		s.alerter.OnTaskFailure(ctx, result.WorkerID)
	} else {
		s.alerter.OnTaskFailure(ctx, result.WorkerID)
	}

	return nil
}

func (s *Scheduler) startTimeoutScanner() {
	ticker := time.NewTicker(time.Duration(s.cfg.Scheduler.ScanInterval) * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			s.reclaimTimedOutTasks()
		}
	}
}

func (s *Scheduler) reclaimTimedOutTasks() {
	ctx := context.Background()
	now := time.Now()
	timeout := time.Duration(s.cfg.Scheduler.TaskTimeout) * time.Second
	cutoff := now.Add(-timeout)

	var timedOutTasks []models.Task
	s.db.Where("status = ? AND scheduled_at < ?", models.TaskRunning, cutoff).Find(&timedOutTasks)

	for _, task := range timedOutTasks {
		s.mu.Lock()

		locked, holder := s.cache.CheckURLLocked(ctx, task.URL)
		if locked && holder != task.ID {
			s.mu.Unlock()
			continue
		}

		task.RetryCount++
		if task.RetryCount >= task.MaxRetries {
			task.Status = models.TaskFailed
			task.CompletedAt = &now
		} else {
			task.Status = models.TaskPending
			task.Phase = models.PhaseQueuing
			task.ScheduledAt = nil
			task.AssignedWorkerID = ""
		}

		s.db.Save(&task)
		s.cache.ReleaseURLLock(ctx, task.URL, task.ID)
		s.cache.RemoveRunningTask(ctx, task.ID)

		if task.Status == models.TaskPending {
			s.cache.EnqueueTask(ctx, task.ID, int(task.Priority))
		} else {
			s.cache.IncrementStats(ctx, "failed", 1)
		}

		s.mu.Unlock()
	}
}

func (s *Scheduler) startHeartbeatChecker() {
	ticker := time.NewTicker(time.Duration(s.cfg.Scheduler.HeartbeatTimeout) * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			s.checkNodeHeartbeats()
		}
	}
}

func (s *Scheduler) checkNodeHeartbeats() {
	now := time.Now()
	timeout := time.Duration(s.cfg.Scheduler.HeartbeatTimeout*2) * time.Second
	cutoff := now.Add(-timeout)

	var nodes []models.Node
	s.db.Where("status = ?", models.NodeOnline).Find(&nodes)

	for _, node := range nodes {
		if node.LastHeartbeat.Before(cutoff) {
			node.Status = models.NodeOffline
			s.db.Save(&node)

			var runningTasks []models.Task
			s.db.Where("assigned_worker_id = ? AND status = ?", node.ID, models.TaskRunning).Find(&runningTasks)

			for _, task := range runningTasks {
				ctx := context.Background()
				s.mu.Lock()

				task.RetryCount++
				if task.RetryCount >= task.MaxRetries {
					task.Status = models.TaskFailed
					task.CompletedAt = &now
				} else {
					task.Status = models.TaskPending
					task.Phase = models.PhaseQueuing
					task.ScheduledAt = nil
					task.AssignedWorkerID = ""
				}

				s.db.Save(&task)
				s.cache.ReleaseURLLock(ctx, task.URL, task.ID)
				s.cache.RemoveRunningTask(ctx, task.ID)

				if task.Status == models.TaskPending {
					s.cache.EnqueueTask(ctx, task.ID, int(task.Priority))
				} else {
					s.cache.IncrementStats(ctx, "failed", 1)
				}

				s.mu.Unlock()
			}
		}
	}
}

func (s *Scheduler) GetTaskStats(ctx context.Context) (*models.TaskStats, error) {
	var stats models.TaskStats

	s.db.Model(&models.Task{}).Count(&stats.TotalTasks)
	s.db.Model(&models.Task{}).Where("status = ?", models.TaskPending).Count(&stats.PendingTasks)
	s.db.Model(&models.Task{}).Where("status = ?", models.TaskRunning).Count(&stats.RunningTasks)
	s.db.Model(&models.Task{}).Where("status = ?", models.TaskCompleted).Count(&stats.CompletedTasks)
	s.db.Model(&models.Task{}).Where("status = ?", models.TaskFailed).Count(&stats.FailedTasks)

	return &stats, nil
}

func (s *Scheduler) UpdateTaskPhase(ctx context.Context, taskID string, workerID string, phase models.TaskPhase) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	var task models.Task
	if err := s.db.Where("id = ? AND assigned_worker_id = ?", taskID, workerID).First(&task).Error; err != nil {
		return fmt.Errorf("task not found or not assigned to worker: %w", err)
	}

	if task.Status != models.TaskRunning {
		return fmt.Errorf("task is not running")
	}

	task.Phase = phase
	if err := s.db.Save(&task).Error; err != nil {
		return fmt.Errorf("update task phase: %w", err)
	}

	return nil
}

func (s *Scheduler) GetPhaseStats(ctx context.Context) (*models.PhaseStats, error) {
	var stats models.PhaseStats
	s.db.Model(&models.Task{}).Where("status = ? AND phase = ?", models.TaskRunning, models.PhaseQueuing).Count(&stats.Queuing)
	s.db.Model(&models.Task{}).Where("status = ? AND phase = ?", models.TaskRunning, models.PhaseDownloading).Count(&stats.Downloading)
	s.db.Model(&models.Task{}).Where("status = ? AND phase = ?", models.TaskRunning, models.PhaseParsing).Count(&stats.Parsing)
	s.db.Model(&models.Task{}).Where("status = ? AND phase = ?", models.TaskRunning, models.PhaseWriting).Count(&stats.Writing)
	s.db.Model(&models.Task{}).Where("status = ? AND phase = ?", models.TaskCompleted, models.PhaseCompleted).Count(&stats.Completed)
	return &stats, nil
}

func (s *Scheduler) GetNodeStats(ctx context.Context) (*models.NodeStats, error) {
	var stats models.NodeStats

	s.db.Model(&models.Node{}).Count(&stats.TotalNodes)
	s.db.Model(&models.Node{}).Where("status = ?", models.NodeOnline).Count(&stats.OnlineNodes)
	s.db.Model(&models.Node{}).Where("status = ?", models.NodeOffline).Count(&stats.OfflineNodes)
	s.db.Model(&models.Node{}).Where("status = ?", models.NodeDisabled).Count(&stats.DisabledNodes)

	var completed, failed int64
	s.db.Model(&models.TaskResult{}).Where("success = ?", true).Count(&completed)
	s.db.Model(&models.TaskResult{}).Where("success = ?", false).Count(&failed)

	stats.TotalCompleted = completed
	stats.TotalFailed = failed

	return &stats, nil
}

func (s *Scheduler) Recover() error {
	ctx := context.Background()
	now := time.Now()

	log.Println("[Scheduler] Starting recovery process...")

	if err := s.cache.ClearAllURLLocks(ctx); err != nil {
		log.Printf("[Scheduler] Warning: failed to clear URL locks: %v", err)
	}
	log.Println("[Scheduler] Cleared all URL locks from Redis")

	var runningTasks []models.Task
	if err := s.db.Where("status = ?", models.TaskRunning).Find(&runningTasks).Error; err != nil {
		return fmt.Errorf("find running tasks: %w", err)
	}

	recovered := 0
	failed := 0

	for _, task := range runningTasks {
		s.mu.Lock()

		task.RetryCount++
		if task.RetryCount >= task.MaxRetries {
			task.Status = models.TaskFailed
			task.CompletedAt = &now
			failed++
		} else {
			task.Status = models.TaskPending
			task.Phase = models.PhaseQueuing
			task.ScheduledAt = nil
			task.AssignedWorkerID = ""
			recovered++
		}

		if err := s.db.Save(&task).Error; err != nil {
			log.Printf("[Scheduler] Failed to recover task %s: %v", task.ID, err)
			s.mu.Unlock()
			continue
		}

		s.cache.RemoveRunningTask(ctx, task.ID)

		if task.Status == models.TaskPending {
			if err := s.cache.EnqueueTask(ctx, task.ID, int(task.Priority)); err != nil {
				log.Printf("[Scheduler] Failed to requeue task %s: %v", task.ID, err)
			}
		} else {
			s.cache.IncrementStats(ctx, "failed", 1)
		}

		s.mu.Unlock()
	}

	log.Printf("[Scheduler] Recovered %d running tasks, %d marked as failed", recovered, failed)

	var pendingTasks []models.Task
	if err := s.db.Where("status = ?", models.TaskPending).Find(&pendingTasks).Error; err != nil {
		return fmt.Errorf("find pending tasks: %w", err)
	}

	requeued := 0
	for _, task := range pendingTasks {
		exists, err := s.cache.IsTaskInQueue(ctx, task.ID)
		if err != nil {
			log.Printf("[Scheduler] Check task in queue failed: %v", err)
			continue
		}
		if !exists {
			if err := s.cache.EnqueueTask(ctx, task.ID, int(task.Priority)); err != nil {
				log.Printf("[Scheduler] Failed to requeue pending task %s: %v", task.ID, err)
				continue
			}
			requeued++
		}
	}

	log.Printf("[Scheduler] Requeued %d pending tasks to Redis", requeued)

	result := s.db.Model(&models.Node{}).
		Where("status = ?", models.NodeOnline).
		Update("status", models.NodeOffline)
	if result.Error != nil {
		log.Printf("[Scheduler] Warning: failed to mark nodes offline: %v", result.Error)
	} else {
		log.Printf("[Scheduler] Marked %d nodes as offline, waiting for reconnection", result.RowsAffected)
	}

	log.Println("[Scheduler] Recovery complete")
	return nil
}

func generateLockKey(url string) string {
	h := sha256.New()
	h.Write([]byte(url))
	return hex.EncodeToString(h.Sum(nil))[:16]
}
