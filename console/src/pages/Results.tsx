import React, { useState, useEffect } from 'react'
import {
  Table,
  Button,
  Tag,
  Space,
  message,
  Select,
  Input,
  Modal,
  Descriptions
} from 'antd'
import { ReloadOutlined, EyeOutlined } from '@ant-design/icons'
import { resultsApi, TaskResult } from '../services/api'
import dayjs from 'dayjs'

const { Option } = Select

const Results: React.FC = () => {
  const [results, setResults] = useState<TaskResult[]>([])
  const [loading, setLoading] = useState(false)
  const [total, setTotal] = useState(0)
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(20)
  const [success, setSuccess] = useState<boolean | undefined>()
  const [workerId, setWorkerId] = useState<string>()
  const [detailModal, setDetailModal] = useState<{ visible: boolean; record: TaskResult | null }>({ visible: false, record: null })

  const fetchResults = async () => {
    try {
      setLoading(true)
      const res = await resultsApi.list({ page, page_size: pageSize, success, worker_id: workerId })
      setResults(res.data.items)
      setTotal(res.data.total)
    } catch (error) {
      message.error('获取结果列表失败')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    fetchResults()
  }, [page, pageSize, success, workerId])

  const getStatusTag = (success: boolean) => {
    return success
      ? <Tag color="success">成功</Tag>
      : <Tag color="error">失败</Tag>
  }

  const columns = [
    {
      title: 'ID',
      dataIndex: 'id',
      key: 'id',
      width: 80
    },
    {
      title: '任务ID',
      dataIndex: 'task_id',
      key: 'task_id',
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
      title: '状态',
      dataIndex: 'success',
      key: 'success',
      width: 80,
      render: (success: boolean) => getStatusTag(success)
    },
    {
      title: 'HTTP状态',
      dataIndex: 'http_status',
      key: 'http_status',
      width: 100,
      render: (status: number) => status || '-'
    },
    {
      title: '耗时',
      dataIndex: 'latency_ms',
      key: 'latency_ms',
      width: 100,
      render: (ms: number) => `${ms}ms`
    },
    {
      title: '节点ID',
      dataIndex: 'worker_id',
      key: 'worker_id',
      width: 150,
      ellipsis: true
    },
    {
      title: '完成时间',
      dataIndex: 'completed_at',
      key: 'completed_at',
      width: 180,
      render: (text: string) => dayjs(text).format('YYYY-MM-DD HH:mm:ss')
    },
    {
      title: '操作',
      key: 'action',
      width: 100,
      render: (_: unknown, record: TaskResult) => (
        <Button
          size="small"
          icon={<EyeOutlined />}
          onClick={() => setDetailModal({ visible: true, record })}
        >
          详情
        </Button>
      )
    }
  ]

  return (
    <div>
      <div style={{ marginBottom: 16, display: 'flex', gap: 12 }}>
        <Select
          placeholder="筛选状态"
          style={{ width: 150 }}
          allowClear
          value={success !== undefined ? String(success) : undefined}
          onChange={(v) => {
            setSuccess(v !== undefined ? v === 'true' : undefined)
            setPage(1)
          }}
        >
          <Option value="true">成功</Option>
          <Option value="false">失败</Option>
        </Select>
        <Input
          placeholder="节点ID"
          style={{ width: 250 }}
          allowClear
          value={workerId}
          onChange={(e) => setWorkerId(e.target.value || undefined)}
          onPressEnter={() => setPage(1)}
        />
        <Button icon={<ReloadOutlined />} onClick={fetchResults}>刷新</Button>
      </div>

      <Table
        columns={columns}
        dataSource={results}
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
        title="抓取结果详情"
        open={detailModal.visible}
        onCancel={() => setDetailModal({ visible: false, record: null })}
        footer={[
          <Button key="close" onClick={() => setDetailModal({ visible: false, record: null })}>
            关闭
          </Button>
        ]}
        width={800}
      >
        {detailModal.record && (
          <Descriptions bordered column={1} size="small">
            <Descriptions.Item label="ID">{detailModal.record.id}</Descriptions.Item>
            <Descriptions.Item label="任务ID">{detailModal.record.task_id}</Descriptions.Item>
            <Descriptions.Item label="URL">{detailModal.record.url}</Descriptions.Item>
            <Descriptions.Item label="状态">
              {getStatusTag(detailModal.record.success)}
            </Descriptions.Item>
            <Descriptions.Item label="HTTP状态码">{detailModal.record.http_status || '-'}</Descriptions.Item>
            <Descriptions.Item label="耗时">{detailModal.record.latency_ms}ms</Descriptions.Item>
            <Descriptions.Item label="节点ID">{detailModal.record.worker_id}</Descriptions.Item>
            <Descriptions.Item label="完成时间">
              {dayjs(detailModal.record.completed_at).format('YYYY-MM-DD HH:mm:ss')}
            </Descriptions.Item>
            {!detailModal.record.success && detailModal.record.error_message && (
              <Descriptions.Item label="错误信息">
                <span style={{ color: '#f5222d' }}>{detailModal.record.error_message}</span>
              </Descriptions.Item>
            )}
            {detailModal.record.content && (
              <Descriptions.Item label="内容摘要">
                <div style={{ maxHeight: 200, overflow: 'auto', background: '#f5f5f5', padding: 8, borderRadius: 4 }}>
                  <pre style={{ margin: 0, whiteSpace: 'pre-wrap', wordBreak: 'break-all' }}>
                    {detailModal.record.content.substring(0, 500)}
                    {detailModal.record.content.length > 500 && '...'}
                  </pre>
                </div>
              </Descriptions.Item>
            )}
          </Descriptions>
        )}
      </Modal>
    </div>
  )
}

export default Results
