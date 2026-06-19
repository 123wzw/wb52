package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Worker   WorkerConfig   `yaml:"worker"`
	Master   MasterConfig   `yaml:"master"`
	Crawler  CrawlerConfig  `yaml:"crawler"`
}

type WorkerConfig struct {
	ID                 string `yaml:"id"`
	MaxConcurrentTasks int    `yaml:"max_concurrent_tasks"`
	HeartbeatInterval  int    `yaml:"heartbeat_interval"`
	FetchInterval      int    `yaml:"fetch_interval"`
	TaskBatchSize      int    `yaml:"task_batch_size"`
}

type MasterConfig struct {
	Host string `yaml:"host"`
	Port int    `yaml:"port"`
}

type CrawlerConfig struct {
	Timeout         int      `yaml:"timeout"`
	UserAgent       string   `yaml:"user_agent"`
	MaxDepth        int      `yaml:"max_depth"`
	AllowedDomains  []string `yaml:"allowed_domains"`
	FollowLinks     bool     `yaml:"follow_links"`
	ExtractPatterns []string `yaml:"extract_patterns"`
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config file: %w", err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config file: %w", err)
	}

	cfg.applyDefaults()
	return &cfg, nil
}

func (c *Config) applyDefaults() {
	if c.Worker.MaxConcurrentTasks == 0 {
		c.Worker.MaxConcurrentTasks = 10
	}
	if c.Worker.HeartbeatInterval == 0 {
		c.Worker.HeartbeatInterval = 10
	}
	if c.Worker.FetchInterval == 0 {
		c.Worker.FetchInterval = 5
	}
	if c.Worker.TaskBatchSize == 0 {
		c.Worker.TaskBatchSize = 5
	}
	if c.Master.Host == "" {
		c.Master.Host = "127.0.0.1"
	}
	if c.Master.Port == 0 {
		c.Master.Port = 50051
	}
	if c.Crawler.Timeout == 0 {
		c.Crawler.Timeout = 30
	}
	if c.Crawler.UserAgent == "" {
		c.Crawler.UserAgent = "CrawlerWorker/1.0"
	}
	if c.Crawler.MaxDepth == 0 {
		c.Crawler.MaxDepth = 3
	}
}

func (c *MasterConfig) Address() string {
	return fmt.Sprintf("%s:%d", c.Host, c.Port)
}
