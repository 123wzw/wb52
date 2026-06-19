package alerter

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	"gorm.io/gorm"

	"github.com/crawler/master/internal/cache"
	"github.com/crawler/master/internal/config"
	"github.com/crawler/master/internal/models"
)

type Alerter struct {
	cfg   *config.Config
	db    *gorm.DB
	cache *cache.Cache
}

func New(cfg *config.Config, db *gorm.DB, cache *cache.Cache) *Alerter {
	return &Alerter{
		cfg:   cfg,
		db:    db,
		cache: cache,
	}
}

func (a *Alerter) OnTaskSuccess(ctx context.Context, workerID string) {
	key := "crawler:node:failures:" + workerID
	a.cache.Client().Del(ctx, key)

	var node models.Node
	if err := a.db.Where("id = ?", workerID).First(&node).Error; err != nil {
		return
	}
	if node.ConsecutiveFailures > 0 {
		node.ConsecutiveFailures = 0
		a.db.Save(&node)
		log.Printf("[Alerter] Node %s consecutive failures reset to 0", workerID)
	}
}

func (a *Alerter) OnTaskFailure(ctx context.Context, workerID string) {
	key := "crawler:node:failures:" + workerID
	count, _ := a.cache.Client().Incr(ctx, key).Result()
	a.cache.Client().Expire(ctx, key, time.Duration(a.cfg.Scheduler.HeartbeatTimeout*4)*time.Second)

	threshold := int32(a.cfg.Alert.FailureThreshold)
	if threshold <= 0 {
		threshold = 3
	}

	if int32(count) >= threshold {
		a.disableNode(ctx, workerID, int(count), threshold)
	} else {
		var node models.Node
		if err := a.db.Where("id = ?", workerID).First(&node).Error; err == nil {
			node.ConsecutiveFailures = int32(count)
			a.db.Save(&node)
		}
		log.Printf("[Alerter] Node %s consecutive failures: %d/%d", workerID, count, threshold)
	}
}

func (a *Alerter) disableNode(ctx context.Context, workerID string, count int32, threshold int32) {
	var node models.Node
	if err := a.db.Where("id = ?", workerID).First(&node).Error; err != nil {
		log.Printf("[Alerter] Node %s not found in DB, cannot disable", workerID)
		return
	}

	if node.Status == models.NodeDisabled {
		return
	}

	now := time.Now()
	node.Status = models.NodeDisabled
	node.ConsecutiveFailures = count
	node.DisabledAt = &now
	node.DisabledReason = fmt.Sprintf("连续抓取失败 %d 次，超过阈值 %d", count, threshold)

	if err := a.db.Save(&node).Error; err != nil {
		log.Printf("[Alerter] Failed to disable node %s: %v", workerID, err)
		return
	}

	log.Printf("[Alerter] ⚠️ Node %s DISABLED: %d consecutive failures (threshold: %d)",
		workerID, count, threshold)

	alert := &models.Alert{
		Level:       models.AlertCritical,
		Status:      models.AlertActive,
		NodeID:      workerID,
		NodeName:    fmt.Sprintf("%s (%s)", node.Hostname, node.IP),
		Title:       fmt.Sprintf("节点 %s 已被自动禁用", node.Hostname),
		Message:     fmt.Sprintf("节点 %s (%s) 连续抓取失败 %d 次，超过阈值 %d，已被自动标记为不可用。请检查节点状态并排查原因。", node.Hostname, node.IP, count, threshold),
		Threshold:   int(threshold),
		ActualValue: int(count),
		CreatedAt:   now,
	}

	if err := a.db.Create(alert).Error; err != nil {
		log.Printf("[Alerter] Failed to create alert: %v", err)
	}

	a.sendWebhook(ctx, alert)

	a.reassignNodeTasks(ctx, workerID)
}

func (a *Alerter) reassignNodeTasks(ctx context.Context, workerID string) {
	var tasks []models.Task
	a.db.Where("assigned_worker_id = ? AND status = ?", workerID, models.TaskRunning).Find(&tasks)

	now := time.Now()
	reassigned := 0
	for _, task := range tasks {
		task.RetryCount++
		if task.RetryCount >= task.MaxRetries {
			task.Status = models.TaskFailed
			task.CompletedAt = &now
		} else {
			task.Status = models.TaskPending
			task.ScheduledAt = nil
			task.AssignedWorkerID = ""
			task.Phase = models.PhaseQueuing
		}

		a.db.Save(&task)
		a.cache.ReleaseURLLock(ctx, task.URL, task.ID)
		a.cache.RemoveRunningTask(ctx, task.ID)

		if task.Status == models.TaskPending {
			a.cache.EnqueueTask(ctx, task.ID, int(task.Priority))
			reassigned++
		} else {
			a.cache.IncrementStats(ctx, "failed", 1)
		}
	}

	log.Printf("[Alerter] Reassigned %d/%d tasks from disabled node %s", reassigned, len(tasks), workerID)
}

func (a *Alerter) sendWebhook(ctx context.Context, alert *models.Alert) {
	webhookURL := a.cfg.Alert.WebhookURL
	if webhookURL == "" {
		return
	}

	payload := map[string]interface{}{
		"level":        "critical",
		"node_id":      alert.NodeID,
		"node_name":    alert.NodeName,
		"title":        alert.Title,
		"message":      alert.Message,
		"threshold":    alert.Threshold,
		"actual_value": alert.ActualValue,
		"timestamp":    alert.CreatedAt.Format(time.RFC3339),
	}

	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, "POST", webhookURL, bytes.NewReader(body))
	if err != nil {
		log.Printf("[Alerter] Webhook request creation failed: %v", err)
		return
	}
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		log.Printf("[Alerter] Webhook send failed: %v", err)
		return
	}
	defer resp.Body.Close()

	log.Printf("[Alerter] Webhook sent, status: %d", resp.StatusCode)
}

func (a *Alerter) GetActiveAlerts(ctx context.Context, limit int) ([]models.Alert, error) {
	var alerts []models.Alert
	if limit <= 0 {
		limit = 50
	}
	err := a.db.Where("alert_status = ?", models.AlertActive).
		Order("created_at DESC").
		Limit(limit).
		Find(&alerts).Error
	return alerts, err
}

func (a *Alerter) GetAllAlerts(ctx context.Context, page, pageSize int) ([]models.Alert, int64, error) {
	var alerts []models.Alert
	var total int64

	query := a.db.Model(&models.Alert{})
	query.Count(&total)

	offset := (page - 1) * pageSize
	err := query.Order("created_at DESC").
		Offset(offset).
		Limit(pageSize).
		Find(&alerts).Error

	return alerts, total, err
}

func (a *Alerter) AcknowledgeAlert(ctx context.Context, alertID uint64, ackedBy string) error {
	now := time.Now()
	return a.db.Model(&models.Alert{}).
		Where("id = ? AND alert_status = ?", alertID, models.AlertActive).
		Updates(map[string]interface{}{
			"alert_status": models.AlertAcknowledged,
			"acked_by":     ackedBy,
			"acked_at":     now,
		}).Error
}

func (a *Alerter) EnableNode(ctx context.Context, workerID string) error {
	var node models.Node
	if err := a.db.Where("id = ?", workerID).First(&node).Error; err != nil {
		return fmt.Errorf("node not found: %w", err)
	}

	if node.Status != models.NodeDisabled {
		return fmt.Errorf("node is not disabled")
	}

	node.Status = models.NodeOffline
	node.ConsecutiveFailures = 0
	node.DisabledAt = nil
	node.DisabledReason = ""

	if err := a.db.Save(&node).Error; err != nil {
		return fmt.Errorf("save node: %w", err)
	}

	key := "crawler:node:failures:" + workerID
	a.cache.Client().Del(ctx, key)

	activeAlerts := []models.Alert{}
	a.db.Where("node_id = ? AND alert_status = ?", workerID, models.AlertActive).Find(&activeAlerts)
	now := time.Now()
	for _, alert := range activeAlerts {
		a.db.Model(&alert).Updates(map[string]interface{}{
			"alert_status": models.AlertResolved,
			"resolved_at":  now,
		})
	}

	log.Printf("[Alerter] Node %s re-enabled by admin", workerID)
	return nil
}
