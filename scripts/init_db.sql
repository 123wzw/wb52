CREATE DATABASE IF NOT EXISTS crawler DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

USE crawler;

CREATE TABLE IF NOT EXISTS tasks (
    id VARCHAR(36) NOT NULL PRIMARY KEY,
    url VARCHAR(2048) NOT NULL,
    priority INT NOT NULL DEFAULT 0,
    status TINYINT NOT NULL DEFAULT 0 COMMENT '0: pending, 1: running, 2: completed, 3: failed',
    phase TINYINT NOT NULL DEFAULT 0 COMMENT '0: queuing, 1: downloading, 2: parsing, 3: writing, 4: completed',
    retry_count INT NOT NULL DEFAULT 0,
    max_retries INT NOT NULL DEFAULT 3,
    assigned_worker_id VARCHAR(36),
    started_at DATETIME,
    completed_at DATETIME,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_status (status),
    INDEX idx_phase (phase),
    INDEX idx_priority (priority),
    INDEX idx_worker (assigned_worker_id),
    INDEX idx_created (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS task_results (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    task_id VARCHAR(36) NOT NULL,
    url VARCHAR(2048) NOT NULL,
    success TINYINT(1) NOT NULL,
    http_status INT,
    latency_ms INT NOT NULL,
    phase TINYINT NOT NULL DEFAULT 0 COMMENT '0: queuing, 1: downloading, 2: parsing, 3: writing, 4: completed',
    content LONGTEXT,
    content_length INT,
    extracted_data JSON,
    error_message VARCHAR(1024),
    worker_id VARCHAR(36) NOT NULL,
    completed_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_task_id (task_id),
    INDEX idx_success (success),
    INDEX idx_worker_id (worker_id),
    INDEX idx_completed_at (completed_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS nodes (
    id VARCHAR(36) NOT NULL PRIMARY KEY,
    hostname VARCHAR(255),
    ip VARCHAR(64),
    status TINYINT NOT NULL DEFAULT 1 COMMENT '0: online, 1: offline, 2: busy, 3: disabled',
    cpu_cores INT,
    memory_total BIGINT,
    memory_used BIGINT,
    max_concurrent_tasks INT NOT NULL DEFAULT 10,
    active_tasks INT NOT NULL DEFAULT 0,
    consecutive_failures INT NOT NULL DEFAULT 0,
    tasks_completed BIGINT NOT NULL DEFAULT 0,
    tasks_failed BIGINT NOT NULL DEFAULT 0,
    disabled_at DATETIME,
    disabled_reason VARCHAR(512),
    last_heartbeat DATETIME NOT NULL,
    connected_at DATETIME NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_status (status),
    INDEX idx_last_heartbeat (last_heartbeat)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS node_commands (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    node_id VARCHAR(36) NOT NULL,
    command VARCHAR(32) NOT NULL,
    status TINYINT NOT NULL DEFAULT 0 COMMENT '0: pending, 1: sent, 2: executed, 3: failed',
    result VARCHAR(1024),
    sent_at DATETIME,
    executed_at DATETIME,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_node_id (node_id),
    INDEX idx_status (status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS alerts (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    level TINYINT NOT NULL DEFAULT 0 COMMENT '0: warning, 1: critical',
    alert_status TINYINT NOT NULL DEFAULT 0 COMMENT '0: active, 1: acknowledged, 2: resolved',
    node_id VARCHAR(36),
    node_name VARCHAR(256),
    title VARCHAR(256) NOT NULL,
    message TEXT,
    threshold INT,
    actual_value INT,
    resolved_at DATETIME,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    acked_by VARCHAR(64),
    acked_at DATETIME,
    INDEX idx_alert_status (alert_status),
    INDEX idx_node_id (node_id),
    INDEX idx_level (level),
    INDEX idx_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
