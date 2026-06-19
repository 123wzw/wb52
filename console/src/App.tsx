import React, { useState } from 'react'
import { Layout, Menu, theme } from 'antd'
import {
  DashboardOutlined,
  OrderedListOutlined,
  NodeIndexOutlined,
  DatabaseOutlined
} from '@ant-design/icons'
import { Routes, Route, Link, useLocation } from 'react-router-dom'
import Dashboard from './pages/Dashboard'
import Tasks from './pages/Tasks'
import Nodes from './pages/Nodes'
import Results from './pages/Results'

const { Header, Content, Sider } = Layout

const App: React.FC = () => {
  const [collapsed, setCollapsed] = useState(false)
  const location = useLocation()
  const {
    token: { colorBgContainer }
  } = theme.useToken()

  const menuItems = [
    {
      key: '/',
      icon: <DashboardOutlined />,
      label: <Link to="/">数据大盘</Link>
    },
    {
      key: '/tasks',
      icon: <OrderedListOutlined />,
      label: <Link to="/tasks">任务管理</Link>
    },
    {
      key: '/nodes',
      icon: <NodeIndexOutlined />,
      label: <Link to="/nodes">节点管理</Link>
    },
    {
      key: '/results',
      icon: <DatabaseOutlined />,
      label: <Link to="/results">抓取结果</Link>
    }
  ]

  return (
    <Layout style={{ minHeight: '100vh' }}>
      <Sider collapsible collapsed={collapsed} onCollapse={setCollapsed}>
        <div style={{ height: 64, display: 'flex', alignItems: 'center', justifyContent: 'center', color: 'white', fontSize: collapsed ? 12 : 18, fontWeight: 'bold' }}>
          {collapsed ? '爬虫' : '分布式爬虫调度'}
        </div>
        <Menu
          theme="dark"
          mode="inline"
          selectedKeys={[location.pathname]}
          items={menuItems}
        />
      </Sider>
      <Layout>
        <Header style={{ padding: '0 24px', background: colorBgContainer }}>
          <h2 style={{ margin: 0, lineHeight: '64px' }}>
            {menuItems.find(item => item.key === location.pathname)?.label?.toString().replace(/<[^>]*>/g, '') || '分布式爬虫调度系统'}
          </h2>
        </Header>
        <Content style={{ margin: '16px', padding: '24px', background: colorBgContainer, borderRadius: 8 }}>
          <Routes>
            <Route path="/" element={<Dashboard />} />
            <Route path="/tasks" element={<Tasks />} />
            <Route path="/nodes" element={<Nodes />} />
            <Route path="/results" element={<Results />} />
          </Routes>
        </Content>
      </Layout>
    </Layout>
  )
}

export default App
