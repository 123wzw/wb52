import React, { useEffect, useState, useRef } from 'react'
import { Row, Col, Card, Statistic, message, List, Badge, Button, Tag } from 'antd'
import {
  AlertOutlined,
  CheckCircleOutlined,
  ClockCircleOutlined,
  SyncOutlined,
  CloseCircleOutlined,
  DesktopOutlined,
  PlayCircleOutlined,
  WarningOutlined
} from '@ant-design/icons'
import ReactECharts from 'echarts-for-react'
import dayjs from 'dayjs'
import { statsApi, alertsApi, OverviewStats, TrendPoint, PhaseStats, Alert } from '../services/api'

const Dashboard: React.FC = () => {
  const [overview, setOverview] = useState<OverviewStats | null>(null)
  const [trendData, setTrendData] = useState<TrendPoint[]>([])
  const [phaseStats, setPhaseStats] = useState<PhaseStats | null>(null)
  const [activeAlerts, setActiveAlerts] = useState<Alert[]>([])
  const [loading, setLoading] = useState(false)
  const timerRef = useRef<ReturnType<typeof setInterval> | null>(null)

  const fetchData = async () => {
    try {
      setLoading(true)
      const [overviewRes, trendRes, phasesRes, alertsRes] = await Promise.all([
        statsApi.getOverview(),
        statsApi.getTrend(24),
        statsApi.getPhases(),
        alertsApi.getActive()
      ])
      setOverview(overviewRes.data)
      setTrendData(trendRes.data.trend)
      setPhaseStats(phasesRes.data)
      setActiveAlerts(alertsRes.data.items || [])
    } catch (error) {
      message.error('获取数据失败')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    fetchData()
    timerRef.current = setInterval(fetchData, 5000)
    return () => {
      if (timerRef.current) {
        clearInterval(timerRef.current)
      }
    }
  }, [])

  const handleAckAlert = async (id: number) => {
    try {
      await alertsApi.acknowledge(id)
      message.success('预警已确认')
      setActiveAlerts(prev => prev.filter(a => a.id !== id))
    } catch {
      message.error('确认失败')
    }
  }

  const getTrendChartOption = () => {
    const times = trendData.map(item => item.time.split(' ')[1])
    const completed = trendData.map(item => item.completed)
    const failed = trendData.map(item => item.failed)

    return {
      tooltip: {
        trigger: 'axis'
      },
      legend: {
        data: ['成功', '失败']
      },
      grid: {
        left: '3%',
        right: '4%',
        bottom: '3%',
        containLabel: true
      },
      xAxis: {
        type: 'category',
        boundaryGap: false,
        data: times
      },
      yAxis: {
        type: 'value'
      },
      series: [
        {
          name: '成功',
          type: 'line',
          smooth: true,
          areaStyle: {
            color: {
              type: 'linear',
              x: 0, y: 0, x2: 0, y2: 1,
              colorStops: [
                { offset: 0, color: 'rgba(82, 196, 26, 0.3)' },
                { offset: 1, color: 'rgba(82, 196, 26, 0.05)' }
              ]
            }
          },
          lineStyle: {
            color: '#52c41a',
            width: 2
          },
          itemStyle: {
            color: '#52c41a'
          },
          data: completed
        },
        {
          name: '失败',
          type: 'line',
          smooth: true,
          areaStyle: {
            color: {
              type: 'linear',
              x: 0, y: 0, x2: 0, y2: 1,
              colorStops: [
                { offset: 0, color: 'rgba(245, 34, 45, 0.3)' },
                { offset: 1, color: 'rgba(245, 34, 45, 0.05)' }
              ]
            }
          },
          lineStyle: {
            color: '#f5222d',
            width: 2
          },
          itemStyle: {
            color: '#f5222d'
          },
          data: failed
        }
      ]
    }
  }

  const getPhaseBarOption = () => {
    if (!phaseStats) return {}

    const categories = ['任务阶段']
    return {
      tooltip: {
        trigger: 'axis',
        axisPointer: {
          type: 'shadow'
        }
      },
      legend: {
        data: ['排队中', '下载中', '解析中', '写入中', '已完成']
      },
      grid: {
        left: '3%',
        right: '4%',
        bottom: '3%',
        top: '15%',
        containLabel: true
      },
      xAxis: {
        type: 'value'
      },
      yAxis: {
        type: 'category',
        data: categories
      },
      series: [
        {
          name: '排队中',
          type: 'bar',
          stack: 'total',
          data: [phaseStats.queuing],
          itemStyle: { color: '#1890ff' }
        },
        {
          name: '下载中',
          type: 'bar',
          stack: 'total',
          data: [phaseStats.downloading],
          itemStyle: { color: '#fa8c16' }
        },
        {
          name: '解析中',
          type: 'bar',
          stack: 'total',
          data: [phaseStats.parsing],
          itemStyle: { color: '#722ed1' }
        },
        {
          name: '写入中',
          type: 'bar',
          stack: 'total',
          data: [phaseStats.writing],
          itemStyle: { color: '#13c8c8' }
        },
        {
          name: '已完成',
          type: 'bar',
          stack: 'total',
          data: [phaseStats.completed],
          itemStyle: { color: '#52c41a' }
        }
      ]
    }
  }

  const getNodePieOption = () => {
    if (!overview) return {}

    return {
      tooltip: {
        trigger: 'item',
        formatter: '{b}: {c} ({d}%)'
      },
      legend: {
        orient: 'vertical',
        left: 'left'
      },
      series: [
        {
          type: 'pie',
          radius: ['40%', '70%'],
          avoidLabelOverlap: false,
          itemStyle: {
            borderRadius: 10,
            borderColor: '#fff',
            borderWidth: 2
          },
          label: {
            show: false,
            position: 'center'
          },
          emphasis: {
            label: {
              show: true,
              fontSize: 20,
              fontWeight: 'bold'
            }
          },
          labelLine: {
            show: false
          },
          data: [
            { value: overview.node_stats.online_nodes, name: '在线', itemStyle: { color: '#52c41a' } },
            { value: overview.node_stats.offline_nodes, name: '离线', itemStyle: { color: '#f5222d' } }
          ]
        }
      ]
    }
  }

  const getAlertLevelTag = (level: number) => {
    if (level >= 3) return <Tag color="red">严重</Tag>
    return <Tag color="orange">警告</Tag>
  }

  return (
    <div>
      <Row gutter={[16, 16]} style={{ marginBottom: 16 }}>
        <Col xs={12} sm={6}>
          <Card className="stat-card">
            <Statistic
              title="待执行任务"
              value={overview?.task_stats.pending_tasks || 0}
              prefix={<ClockCircleOutlined style={{ color: '#1890ff' }} />}
              valueStyle={{ color: '#1890ff' }}
            />
          </Card>
        </Col>
        <Col xs={12} sm={6}>
          <Card className="stat-card">
            <Statistic
              title="运行中任务"
              value={overview?.task_stats.running_tasks || 0}
              prefix={<SyncOutlined spin style={{ color: '#fa8c16' }} />}
              valueStyle={{ color: '#fa8c16' }}
            />
          </Card>
        </Col>
        <Col xs={12} sm={6}>
          <Card className="stat-card">
            <Statistic
              title="已完成任务"
              value={overview?.task_stats.completed_tasks || 0}
              prefix={<CheckCircleOutlined style={{ color: '#52c41a' }} />}
              valueStyle={{ color: '#52c41a' }}
            />
          </Card>
        </Col>
        <Col xs={12} sm={6}>
          <Card className="stat-card">
            <Statistic
              title="失败任务"
              value={overview?.task_stats.failed_tasks || 0}
              prefix={<CloseCircleOutlined style={{ color: '#f5222d' }} />}
              valueStyle={{ color: '#f5222d' }}
            />
          </Card>
        </Col>
        <Col xs={12} sm={6}>
          <Card className="stat-card">
            <Statistic
              title="在线节点"
              value={overview?.node_stats.online_nodes || 0}
              prefix={<DesktopOutlined style={{ color: '#52c41a' }} />}
              valueStyle={{ color: '#52c41a' }}
            />
          </Card>
        </Col>
        <Col xs={12} sm={6}>
          <Card className="stat-card">
            <Statistic
              title="正在执行"
              value={overview?.active_tasks || 0}
              prefix={<PlayCircleOutlined style={{ color: '#1890ff' }} />}
              valueStyle={{ color: '#1890ff' }}
            />
          </Card>
        </Col>
        <Col xs={12} sm={6}>
          <Card className="stat-card">
            <Statistic
              title="总完成数"
              value={overview?.node_stats.total_completed || 0}
              prefix={<CheckCircleOutlined style={{ color: '#722ed1' }} />}
              valueStyle={{ color: '#722ed1' }}
            />
          </Card>
        </Col>
        <Col xs={12} sm={6}>
          <Card className="stat-card">
            <Statistic
              title="队列长度"
              value={overview?.queue_length || 0}
              prefix={<ClockCircleOutlined style={{ color: '#fa8c16' }} />}
              valueStyle={{ color: '#fa8c16' }}
            />
          </Card>
        </Col>
        <Col xs={12} sm={6}>
          <Card className="stat-card">
            <Statistic
              title="预警中"
              value={activeAlerts.length}
              prefix={<AlertOutlined style={{ color: '#f5222d' }} />}
              valueStyle={{ color: '#f5222d' }}
            />
          </Card>
        </Col>
      </Row>

      <Row gutter={[16, 16]}>
        <Col xs={24} lg={14}>
          <Card title="24小时抓取趋势" className="chart-container">
            <ReactECharts
              option={getTrendChartOption()}
              style={{ height: '300px' }}
              notMerge={true}
              lazyUpdate={true}
            />
          </Card>
        </Col>
        <Col xs={24} md={12} lg={5}>
          <Card title="任务阶段分布" className="chart-container">
            <ReactECharts
              option={getPhaseBarOption()}
              style={{ height: '300px' }}
              notMerge={true}
              lazyUpdate={true}
            />
          </Card>
        </Col>
        <Col xs={24} md={12} lg={5}>
          <Card title="节点状态分布" className="chart-container">
            <ReactECharts
              option={getNodePieOption()}
              style={{ height: '300px' }}
              notMerge={true}
              lazyUpdate={true}
            />
          </Card>
        </Col>
      </Row>

      <Row gutter={[16, 16]} style={{ marginTop: 16 }}>
        <Col xs={24}>
          <Card
            title={
              <span>
                <WarningOutlined style={{ color: '#fa8c16', marginRight: 8 }} />
                活跃预警
                <Badge count={activeAlerts.length} style={{ marginLeft: 8 }} />
              </span>
            }
          >
            <List
              loading={loading}
              dataSource={activeAlerts}
              locale={{ emptyText: '暂无活跃预警' }}
              renderItem={(_: unknown, record: Alert, index: number) => {
                const alert = activeAlerts[index]
                if (!alert) return null
                return (
                  <List.Item
                    key={alert.id}
                    actions={[
                      <Button
                        key="ack"
                        type="link"
                        size="small"
                        onClick={() => handleAckAlert(alert.id)}
                      >
                        确认
                      </Button>
                    ]}
                  >
                    <List.Item.Meta
                      avatar={getAlertLevelTag(alert.level)}
                      title={
                        <span>
                          {alert.title}
                          <Tag style={{ marginLeft: 8 }}>{alert.node_name}</Tag>
                        </span>
                      }
                      description={
                        <span>
                          {alert.message}
                          <span style={{ marginLeft: 16, color: '#999' }}>
                            {dayjs(alert.created_at).format('HH:mm:ss')}
                          </span>
                        </span>
                      }
                    />
                  </List.Item>
                )
              }}
            />
          </Card>
        </Col>
      </Row>
    </div>
  )
}

export default Dashboard
