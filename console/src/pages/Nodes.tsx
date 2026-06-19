import React, { useState, useEffect } from 'react'
import {
  Table,
  Button,
  Tag,
  Space,
  message,
  Modal,
  Form,
  Select,
  Card,
  Statistic,
  Row,
  Col
} from 'antd'
import {
  DesktopOutlined,
  ReloadOutlined,
  PlayCircleOutlined,
  PauseCircleOutlined,
  StopOutlined,
  AlertOutlined
} from '@ant-design/icons'
import { nodesApi, Node } from '../services/api'
import dayjs from 'dayjs'

const { Option } = Select

const Nodes: React.FC = () => {
  const [nodes, setNodes] = useState<Node[]>([])
  const [loading, setLoading] = useState(false)
  const [commandModal, setCommandModal] = useState<{ visible: boolean; nodeId: string }>({ visible: false, nodeId: '' })
  const [form] = Form.useForm()

  const fetchNodes = async () => {
    try {
      setLoading(true)
      const res = await nodesApi.list()
      setNodes(res.data.items)
    } catch (error) {
      message.error('获取节点列表失败')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    fetchNodes()
    const timer = setInterval(fetchNodes, 5000)
    return () => clearInterval(timer)
  }, [])

  const handleSendCommand = async (values: any) => {
    try {
      await nodesApi.sendCommand(commandModal.nodeId, values.command)
      message.success('命令已发送')
      setCommandModal({ visible: false, nodeId: '' })
      form.resetFields()
    } catch (error) {
      message.error('发送命令失败')
    }
  }

  const getStatusTag = (status: number) => {
    const statusMap: Record<number, { text: string; color: string }> = {
      0: { text: '在线', color: 'success' },
      1: { text: '离线', color: 'error' },
      2: { text: '繁忙', color: 'warning' },
      3: { text: '已禁用', color: 'default' }
    }
    const s = statusMap[status] || { text: '未知', color: 'default' }
    return <Tag color={s.color}>{s.text}</Tag>
  }

  const formatBytes = (bytes: number) => {
    if (bytes < 1024) return bytes + ' B'
    if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(2) + ' KB'
    if (bytes < 1024 * 1024 * 1024) return (bytes / (1024 * 1024)).toFixed(2) + ' MB'
    return (bytes / (1024 * 1024 * 1024)).toFixed(2) + ' GB'
  }

  const onlineCount = nodes.filter(n => n.status === 0).length
  const busyCount = nodes.filter(n => n.status === 2).length
  const disabledCount = nodes.filter(n => n.status === 3).length
  const totalActive = nodes.reduce((sum, n) => sum + n.active_tasks, 0)
  const totalCompleted = nodes.reduce((sum, n) => sum + n.tasks_completed, 0)

  const columns = [
    {
      title: '节点ID',
      dataIndex: 'id',
      key: 'id',
      width: 280,
      ellipsis: true
    },
    {
      title: '主机名',
      dataIndex: 'hostname',
      key: 'hostname',
      width: 150
    },
    {
      title: 'IP地址',
      dataIndex: 'ip',
      key: 'ip',
      width: 130
    },
    {
      title: '状态',
      dataIndex: 'status',
      key: 'status',
      width: 80,
      render: (status: number) => getStatusTag(status)
    },
    {
      title: 'CPU核心',
      dataIndex: 'cpu_cores',
      key: 'cpu_cores',
      width: 100
    },
    {
      title: '内存使用',
      key: 'memory',
      width: 150,
      render: (_: unknown, record: Node) =>
        `${formatBytes(record.memory_used)} / ${formatBytes(record.memory_total)}`
    },
    {
      title: '并发任务',
      key: 'tasks',
      width: 120,
      render: (_: unknown, record: Node) =>
        `${record.active_tasks} / ${record.max_concurrent_tasks}`
    },
    {
      title: '完成/失败',
      key: 'stats',
      width: 120,
      render: (_: unknown, record: Node) => (
        <span>
          <span style={{ color: '#52c41a' }}>{record.tasks_completed}</span>
          {' / '}
          <span style={{ color: '#f5222d' }}>{record.tasks_failed}</span>
        </span>
      )
    },
    {
      title: '连续失败',
      dataIndex: 'consecutive_failures',
      key: 'consecutive_failures',
      width: 100,
      render: (failures: number) => {
        if (failures === 0) return <span style={{ color: '#52c41a' }}>0</span>
        if (failures >= 3) return <span style={{ color: '#f5222d', fontWeight: 'bold' }}>{failures}</span>
        return <span style={{ color: '#fa8c16' }}>{failures}</span>
      }
    },
    {
      title: '禁用原因',
      dataIndex: 'disabled_reason',
      key: 'disabled_reason',
      width: 200,
      ellipsis: true,
      render: (reason: string, record: Node) => reason || '-'
    },
    {
      title: '最后心跳',
      dataIndex: 'last_heartbeat',
      key: 'last_heartbeat',
      width: 180,
      render: (text: string) => dayjs(text).format('YYYY-MM-DD HH:mm:ss')
    },
    {
      title: '操作',
      key: 'action',
      width: 150,
      render: (_: unknown, record: Node) => (
        <Space>
          {record.status === 3 && (
            <Button
              size="small"
              type="primary"
              onClick={() => {
                nodesApi.enable(record.id).then(() => {
                  message.success('节点已重新启用')
                  fetchNodes()
                }).catch(() => message.error('启用失败'))
              }}
            >
              启用
            </Button>
          )}
          <Button
            size="small"
            icon={<PlayCircleOutlined />}
            onClick={() => {
              setCommandModal({ visible: true, nodeId: record.id })
              form.setFieldsValue({ command: 'resume' })
            }}
            disabled={record.status !== 0}
          >
            恢复
          </Button>
          <Button
            size="small"
            icon={<PauseCircleOutlined />}
            onClick={() => {
              setCommandModal({ visible: true, nodeId: record.id })
              form.setFieldsValue({ command: 'pause' })
            }}
            disabled={record.status !== 0}
          >
            暂停
          </Button>
        </Space>
      )
    }
  ]

  return (
    <div>
      <Row gutter={[16, 16]} style={{ marginBottom: 16 }}>
        <Col xs={12} sm={6}>
          <Card>
            <Statistic
              title="总节点数"
              value={nodes.length}
              prefix={<DesktopOutlined />}
            />
          </Card>
        </Col>
        <Col xs={12} sm={6}>
          <Card>
            <Statistic
              title="在线节点"
              value={onlineCount}
              valueStyle={{ color: '#52c41a' }}
              prefix={<DesktopOutlined style={{ color: '#52c41a' }} />}
            />
          </Card>
        </Col>
        <Col xs={12} sm={6}>
          <Card>
            <Statistic
              title="繁忙节点"
              value={busyCount}
              valueStyle={{ color: '#fa8c16' }}
              prefix={<DesktopOutlined style={{ color: '#fa8c16' }} />}
            />
          </Card>
        </Col>
        <Col xs={12} sm={6}>
          <Card>
            <Statistic
              title="禁用节点"
              value={disabledCount}
              valueStyle={{ color: '#8c8c8c' }}
              prefix={<DesktopOutlined style={{ color: '#8c8c8c' }} />}
            />
          </Card>
        </Col>
        <Col xs={12} sm={6}>
          <Card>
            <Statistic
              title="总完成任务"
              value={totalCompleted}
              valueStyle={{ color: '#1890ff' }}
            />
          </Card>
        </Col>
      </Row>

      <div style={{ marginBottom: 16, display: 'flex', justifyContent: 'space-between' }}>
        <Button icon={<ReloadOutlined />} onClick={fetchNodes}>刷新</Button>
      </div>

      <Table
        columns={columns}
        dataSource={nodes}
        rowKey="id"
        loading={loading}
        pagination={{
          showSizeChanger: true,
          showQuickJumper: true,
          showTotal: (total) => `共 ${total} 条`
        }}
      />

      <Modal
        title="发送命令"
        open={commandModal.visible}
        onCancel={() => setCommandModal({ visible: false, nodeId: '' })}
        footer={null}
      >
        <Form form={form} layout="vertical" onFinish={handleSendCommand}>
          <Form.Item
            name="command"
            label="选择命令"
            rules={[{ required: true, message: '请选择命令' }]}
          >
            <Select>
              <Option value="resume">恢复任务</Option>
              <Option value="pause">暂停任务</Option>
              <Option value="stop">停止节点</Option>
            </Select>
          </Form.Item>
          <Form.Item>
            <Space style={{ width: '100%', justifyContent: 'flex-end' }}>
              <Button onClick={() => setCommandModal({ visible: false, nodeId: '' })}>取消</Button>
              <Button type="primary" htmlType="submit">发送</Button>
            </Space>
          </Form.Item>
        </Form>
      </Modal>
    </div>
  )
}

export default Nodes
