import React, { useState, useEffect } from 'react'
import {
  Table,
  Button,
  Modal,
  Form,
  Input,
  InputNumber,
  Select,
  Tag,
  Space,
  message,
  Popconfirm
} from 'antd'
import { PlusOutlined, ReloadOutlined } from '@ant-design/icons'
import { tasksApi, Task } from '../services/api'
import dayjs from 'dayjs'

const { TextArea } = Input
const { Option } = Select

const Tasks: React.FC = () => {
  const [tasks, setTasks] = useState<Task[]>([])
  const [loading, setLoading] = useState(false)
  const [total, setTotal] = useState(0)
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(20)
  const [status, setStatus] = useState<number | undefined>()
  const [modalVisible, setModalVisible] = useState(false)
  const [form] = Form.useForm()

  const fetchTasks = async () => {
    try {
      setLoading(true)
      const res = await tasksApi.list({ page, page_size: pageSize, status })
      setTasks(res.data.items)
      setTotal(res.data.total)
    } catch (error) {
      message.error('获取任务列表失败')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    fetchTasks()
  }, [page, pageSize, status])

  const handleCreate = async (values: any) => {
    try {
      const urls = values.urls.split('\n').filter((url: string) => url.trim())
      if (urls.length === 0) {
        message.error('请输入至少一个URL')
        return
      }
      await tasksApi.create({
        urls,
        priority: values.priority,
        max_retries: values.max_retries
      })
      message.success(`成功创建 ${urls.length} 个任务`)
      setModalVisible(false)
      form.resetFields()
      fetchTasks()
    } catch (error) {
      message.error('创建任务失败')
    }
  }

  const getStatusTag = (status: number) => {
    const statusMap: Record<number, { text: string; color: string }> = {
      0: { text: '等待中', color: 'blue' },
      1: { text: '运行中', color: 'orange' },
      2: { text: '已完成', color: 'green' },
      3: { text: '失败', color: 'red' }
    }
    const s = statusMap[status] || { text: '未知', color: 'default' }
    return <Tag color={s.color}>{s.text}</Tag>
  }

  const columns = [
    {
      title: '任务ID',
      dataIndex: 'id',
      key: 'id',
      width: 280,
      ellipsis: true
    },
    {
      title: 'URL',
      dataIndex: 'url',
      key: 'url',
      ellipsis: true
    },
    {
      title: '优先级',
      dataIndex: 'priority',
      key: 'priority',
      width: 80
    },
    {
      title: '重试次数',
      dataIndex: 'retry_count',
      key: 'retry_count',
      width: 100,
      render: (text: number, record: Task) => `${text}/${record.max_retries}`
    },
    {
      title: '状态',
      dataIndex: 'status',
      key: 'status',
      width: 100,
      render: (status: number) => getStatusTag(status)
    },
    {
      title: '分配节点',
      dataIndex: 'assigned_worker_id',
      key: 'assigned_worker_id',
      width: 150,
      ellipsis: true,
      render: (text: string) => text || '-'
    },
    {
      title: '创建时间',
      dataIndex: 'created_at',
      key: 'created_at',
      width: 180,
      render: (text: string) => dayjs(text).format('YYYY-MM-DD HH:mm:ss')
    },
    {
      title: '操作',
      key: 'action',
      width: 120,
      render: (_: unknown, record: Task) => (
        <Space>
          <Button size="small" onClick={() => message.info('查看详情功能开发中')}>
            详情
          </Button>
        </Space>
      )
    }
  ]

  return (
    <div>
      <div style={{ marginBottom: 16, display: 'flex', justifyContent: 'space-between' }}>
        <Space>
          <Select
            placeholder="筛选状态"
            style={{ width: 150 }}
            allowClear
            value={status}
            onChange={(v) => { setStatus(v); setPage(1) }}
          >
            <Option value={0}>等待中</Option>
            <Option value={1}>运行中</Option>
            <Option value={2}>已完成</Option>
            <Option value={3}>失败</Option>
          </Select>
          <Button icon={<ReloadOutlined />} onClick={fetchTasks}>刷新</Button>
        </Space>
        <Button type="primary" icon={<PlusOutlined />} onClick={() => setModalVisible(true)}>
          创建任务
        </Button>
      </div>

      <Table
        columns={columns}
        dataSource={tasks}
        rowKey="id"
        loading={loading}
        pagination={{
          current: page,
          pageSize,
          total,
          showSizeChanger: true,
          showQuickJumper: true,
          showTotal: (total) => `共 ${total} 条`,
          onChange: (p, ps) => {
            setPage(p)
            setPageSize(ps)
          }
        }}
      />

      <Modal
        title="创建抓取任务"
        open={modalVisible}
        onCancel={() => setModalVisible(false)}
        footer={null}
        width={600}
      >
        <Form form={form} layout="vertical" onFinish={handleCreate}>
          <Form.Item
            name="urls"
            label="URL列表"
            rules={[{ required: true, message: '请输入URL' }]}
          >
            <TextArea
              rows={8}
              placeholder="每行一个URL，例如：&#10;https://example.com/1&#10;https://example.com/2"
            />
          </Form.Item>
          <div style={{ display: 'flex', gap: 16 }}>
            <Form.Item
              name="priority"
              label="优先级"
              style={{ flex: 1 }}
              initialValue={0}
            >
              <InputNumber min={0} max={10} style={{ width: '100%' }} />
            </Form.Item>
            <Form.Item
              name="max_retries"
              label="最大重试"
              style={{ flex: 1 }}
              initialValue={3}
            >
              <InputNumber min={0} max={10} style={{ width: '100%' }} />
            </Form.Item>
          </div>
          <Form.Item>
            <Space style={{ width: '100%', justifyContent: 'flex-end' }}>
              <Button onClick={() => setModalVisible(false)}>取消</Button>
              <Button type="primary" htmlType="submit">创建</Button>
            </Space>
          </Form.Item>
        </Form>
      </Modal>
    </div>
  )
}

export default Tasks
