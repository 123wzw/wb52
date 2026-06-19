package heartbeat

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"gorm.io/gorm"

	"github.com/crawler/master/internal/cache"
	"github.com/crawler/master/internal/config"
	"github.com/crawler/master/internal/models"
	"github.com/crawler/master/proto"
)

type Manager struct {
	cfg       *config.Config
	db        *gorm.DB
	cache     *cache.Cache
	nodes     map[string]*models.Node
	mu        sync.RWMutex
	listeners []func(*models.Node)
}

func NewManager(cfg *config.Config, db *gorm.DB, cache *cache.Cache) *Manager {
	return &Manager{
		cfg:   cfg,
		db:    db,
		cache: cache,
		nodes: make(map[string]*models.Node),
	}
}

func (m *Manager) Start() {
	go m.loadExistingNodes()
}

func (m *Manager) loadExistingNodes() {
	var nodes []models.Node
	if err := m.db.Find(&nodes).Error; err == nil {
		m.mu.Lock()
		for i := range nodes {
			m.nodes[nodes[i].ID] = &nodes[i]
		}
		m.mu.Unlock()
	}
}

func (m *Manager) HandleHeartbeat(ctx context.Context, nodeInfo *crawler.NodeInfo) (*models.Node, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now()

	var node models.Node
	err := m.db.Where("id = ?", nodeInfo.GetId()).First(&node).Error

	if err == gorm.ErrRecordNotFound {
		node = models.Node{
			ID:                 nodeInfo.GetId(),
			Hostname:           nodeInfo.GetHostname(),
			IP:                 nodeInfo.GetIp(),
			CPUCores:           nodeInfo.GetCpuCores(),
			MemoryTotal:        nodeInfo.GetMemoryTotal(),
			MemoryUsed:         nodeInfo.GetMemoryUsed(),
			ActiveTasks:        nodeInfo.GetActiveTasks(),
			MaxConcurrentTasks: nodeInfo.GetMaxConcurrentTasks(),
			Status:             models.NodeStatus(nodeInfo.GetStatus()),
			LastHeartbeat:      now,
			StartedAt:          time.Unix(nodeInfo.GetStartedAt(), 0),
			TasksCompleted:     nodeInfo.GetTasksCompleted(),
			TasksFailed:        nodeInfo.GetTasksFailed(),
		}
		if err := m.db.Create(&node).Error; err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	} else {
		node.Hostname = nodeInfo.GetHostname()
		node.IP = nodeInfo.GetIp()
		node.CPUCores = nodeInfo.GetCpuCores()
		node.MemoryTotal = nodeInfo.GetMemoryTotal()
		node.MemoryUsed = nodeInfo.GetMemoryUsed()
		node.ActiveTasks = nodeInfo.GetActiveTasks()
		node.MaxConcurrentTasks = nodeInfo.GetMaxConcurrentTasks()
		node.Status = models.NodeStatus(nodeInfo.GetStatus())
		node.LastHeartbeat = now
		node.TasksCompleted = nodeInfo.GetTasksCompleted()
		node.TasksFailed = nodeInfo.GetTasksFailed()

		if err := m.db.Save(&node).Error; err != nil {
			return nil, err
		}
	}

	if node.Status == models.NodeOffline {
		node.Status = models.NodeOnline
		m.db.Save(&node)
	}

	m.nodes[node.ID] = &node

	nodeJSON, _ := json.Marshal(&node)
	m.cache.UpdateNodeHeartbeat(ctx, node.ID, nodeJSON)

	m.notifyListeners(&node)

	return &node, nil
}

func (m *Manager) GetNode(ctx context.Context, nodeID string) (*models.Node, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if node, exists := m.nodes[nodeID]; exists {
		return node, nil
	}

	var node models.Node
	if err := m.db.Where("id = ?", nodeID).First(&node).Error; err != nil {
		return nil, err
	}
	m.nodes[node.ID] = &node
	return &node, nil
}

func (m *Manager) GetAllNodes(ctx context.Context) ([]*models.Node, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if len(m.nodes) > 0 {
		nodes := make([]*models.Node, 0, len(m.nodes))
		for _, node := range m.nodes {
			nodes = append(nodes, node)
		}
		return nodes, nil
	}

	var nodes []models.Node
	if err := m.db.Find(&nodes).Error; err != nil {
		return nil, err
	}

	result := make([]*models.Node, len(nodes))
	for i := range nodes {
		result[i] = &nodes[i]
		m.nodes[nodes[i].ID] = &nodes[i]
	}
	return result, nil
}

func (m *Manager) GetOnlineNodes(ctx context.Context) ([]*models.Node, error) {
	nodes, err := m.GetAllNodes(ctx)
	if err != nil {
		return nil, err
	}

	online := make([]*models.Node, 0)
	for _, node := range nodes {
		if node.Status == models.NodeOnline {
			online = append(online, node)
		}
	}
	return online, nil
}

func (m *Manager) MarkNodeOffline(ctx context.Context, nodeID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	var node models.Node
	if err := m.db.Where("id = ?", nodeID).First(&node).Error; err != nil {
		return err
	}

	node.Status = models.NodeOffline
	if err := m.db.Save(&node).Error; err != nil {
		return err
	}

	m.nodes[nodeID] = &node
	m.notifyListeners(&node)

	return nil
}

func (m *Manager) AddListener(fn func(*models.Node)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.listeners = append(m.listeners, fn)
}

func (m *Manager) notifyListeners(node *models.Node) {
	for _, fn := range m.listeners {
		go fn(node)
	}
}

func (m *Manager) GetActiveTasksCount(ctx context.Context) int32 {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var total int32
	for _, node := range m.nodes {
		if node.Status == models.NodeOnline {
			total += node.ActiveTasks
		}
	}
	return total
}
