package models

import (
	"time"

	"gorm.io/gorm"
)

type TaskStatus int

const (
	TaskPending   TaskStatus = 0
	TaskRunning   TaskStatus = 1
	TaskCompleted TaskStatus = 2
	TaskFailed    TaskStatus = 3
)

type TaskPhase int

const (
	PhaseQueuing    TaskPhase = 0
	PhaseDownloading TaskPhase = 1
	PhaseParsing    TaskPhase = 2
	PhaseWriting    TaskPhase = 3
	PhaseCompleted  TaskPhase = 4
)

type NodeStatus int

const (
	NodeOnline   NodeStatus = 0
	NodeOffline  NodeStatus = 1
	NodeBusy     NodeStatus = 2
	NodeDisabled NodeStatus = 3
)

type AlertLevel int

const (
	AlertWarning AlertLevel = 0
	AlertCritical AlertLevel = 1
)

type AlertStatus int

const (
	AlertActive    AlertStatus = 0
	AlertAcknowledged AlertStatus = 1
	AlertResolved  AlertStatus = 2
)

type Task struct {
	ID               string         `gorm:"primaryKey;size:36" json:"id"`
	URL              string         `gorm:"size:2048;not null;index" json:"url"`
	Priority         int32          `gorm:"default:0;index" json:"priority"`
	MaxRetries       int32          `gorm:"default:3" json:"max_retries"`
	RetryCount       int32          `gorm:"default:0" json:"retry_count"`
	Status           TaskStatus     `gorm:"default:0;index" json:"status"`
	Phase            TaskPhase      `gorm:"default:0;index" json:"phase"`
	CreatedAt        time.Time      `json:"created_at"`
	ScheduledAt      *time.Time     `json:"scheduled_at"`
	CompletedAt      *time.Time     `json:"completed_at"`
	AssignedWorkerID string         `gorm:"size:36;index" json:"assigned_worker_id"`
	LockKey          string         `gorm:"size:64;index" json:"-"`
	LockExpiresAt    *time.Time     `json:"-"`
	DeletedAt        gorm.DeletedAt `gorm:"index" json:"-"`
}

type TaskResult struct {
	ID            uint64         `gorm:"primaryKey;autoIncrement" json:"id"`
	TaskID        string         `gorm:"size:36;index" json:"task_id"`
	URL           string         `gorm:"size:2048;not null" json:"url"`
	Success       bool           `gorm:"index" json:"success"`
	HTTPStatus    int32          `json:"http_status"`
	Content       string         `gorm:"type:text" json:"content"`
	ErrorMessage  string         `gorm:"size:1024" json:"error_message"`
	LatencyMs     int64          `json:"latency_ms"`
	Phase         TaskPhase      `gorm:"default:0" json:"phase"`
	CompletedAt   time.Time      `json:"completed_at"`
	WorkerID      string         `gorm:"size:36;index" json:"worker_id"`
	ExtractedData string         `gorm:"type:json" json:"extracted_data"`
}

type Node struct {
	ID                 string         `gorm:"primaryKey;size:36" json:"id"`
	Hostname           string         `gorm:"size:256" json:"hostname"`
	IP                 string         `gorm:"size:64;index" json:"ip"`
	CPUCores           int32          `json:"cpu_cores"`
	MemoryTotal        int64          `json:"memory_total"`
	MemoryUsed         int64          `json:"memory_used"`
	ActiveTasks        int32          `json:"active_tasks"`
	MaxConcurrentTasks int32          `json:"max_concurrent_tasks"`
	Status             NodeStatus     `gorm:"default:1;index" json:"status"`
	ConsecutiveFailures int32         `gorm:"default:0" json:"consecutive_failures"`
	LastHeartbeat      time.Time      `json:"last_heartbeat"`
	StartedAt          time.Time      `json:"started_at"`
	TasksCompleted     int64          `json:"tasks_completed"`
	TasksFailed        int64          `json:"tasks_failed"`
	DisabledAt         *time.Time     `json:"disabled_at"`
	DisabledReason     string         `gorm:"size:512" json:"disabled_reason"`
	DeletedAt          gorm.DeletedAt `gorm:"index" json:"-"`
}

type Alert struct {
	ID          uint64      `gorm:"primaryKey;autoIncrement" json:"id"`
	Level       AlertLevel  `gorm:"default:0;index" json:"level"`
	Status      AlertStatus `gorm:"default:0;index" json:"alert_status"`
	NodeID      string      `gorm:"size:36;index" json:"node_id"`
	NodeName    string      `gorm:"size:256" json:"node_name"`
	Title       string      `gorm:"size:256;not null" json:"title"`
	Message     string      `gorm:"type:text" json:"message"`
	Threshold   int         `json:"threshold"`
	ActualValue int         `json:"actual_value"`
	ResolvedAt  *time.Time  `json:"resolved_at"`
	CreatedAt   time.Time   `json:"created_at"`
	AckedBy     string      `gorm:"size:64" json:"acked_by"`
	AckedAt     *time.Time  `json:"acked_at"`
}

type TaskStats struct {
	TotalTasks     int64 `json:"total_tasks"`
	PendingTasks   int64 `json:"pending_tasks"`
	RunningTasks   int64 `json:"running_tasks"`
	CompletedTasks int64 `json:"completed_tasks"`
	FailedTasks    int64 `json:"failed_tasks"`
}

type PhaseStats struct {
	Queuing    int64 `json:"queuing"`
	Downloading int64 `json:"downloading"`
	Parsing    int64 `json:"parsing"`
	Writing    int64 `json:"writing"`
	Completed  int64 `json:"completed"`
}

type NodeStats struct {
	TotalNodes     int64 `json:"total_nodes"`
	OnlineNodes    int64 `json:"online_nodes"`
	OfflineNodes   int64 `json:"offline_nodes"`
	DisabledNodes  int64 `json:"disabled_nodes"`
	TotalCompleted int64 `json:"total_completed"`
	TotalFailed    int64 `json:"total_failed"`
}

type NodeCommand struct {
	ID         uint64     `gorm:"primaryKey;autoIncrement" json:"id"`
	NodeID     string     `gorm:"size:36;index" json:"node_id"`
	Command    string     `gorm:"size:32;not null" json:"command"`
	Status     int        `gorm:"default:0;index" json:"status"`
	Result     string     `gorm:"size:1024" json:"result"`
	SentAt     *time.Time `json:"sent_at"`
	ExecutedAt *time.Time `json:"executed_at"`
	CreatedAt  time.Time  `json:"created_at"`
}
