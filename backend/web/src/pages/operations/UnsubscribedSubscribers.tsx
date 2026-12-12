import { ReloadOutlined, SearchOutlined, StopOutlined } from '@ant-design/icons'
import { Button, Card, Input, Space, Tag, Typography, message } from 'antd'
import { Table } from '../../components/ResizableTable'
import type { ColumnsType } from 'antd/es/table'
import { useEffect, useState } from 'react'
import { listPriceSubscribers, type PriceSubscriber } from '../../api/priceUpdates'

const dateTime = (value?: string) => value ? new Date(value).toLocaleString() : '—'

export default function UnsubscribedSubscribersPage() {
  const [rows, setRows] = useState<PriceSubscriber[]>([])
  const [total, setTotal] = useState(0)
  const [page, setPage] = useState(1)
  const [size, setSize] = useState(20)
  const [q, setQ] = useState('')
  const [loading, setLoading] = useState(true)

  async function load() {
    setLoading(true)
    try {
      const result = await listPriceSubscribers({ page, size, status: 'unsubscribed', q })
      setRows(result.list)
      setTotal(result.total)
    } catch (error) {
      message.error((error as Error).message)
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    let cancelled = false
    listPriceSubscribers({ page, size, status: 'unsubscribed', q })
      .then((result) => {
        if (cancelled) return
        setRows(result.list)
        setTotal(result.total)
      })
      .catch((error) => { if (!cancelled) message.error((error as Error).message) })
      .finally(() => { if (!cancelled) setLoading(false) })
    return () => { cancelled = true }
  }, [page, size, q])

  const columns: ColumnsType<PriceSubscriber> = [
    { title: 'ID', dataIndex: 'id', width: 70 },
    { title: '邮箱', dataIndex: 'email', minWidth: 260 },
    { title: '语言', dataIndex: 'locale', width: 100, render: (value) => value?.toUpperCase() || '—' },
    { title: '状态', dataIndex: 'status', width: 120, render: () => <Tag icon={<StopOutlined />}>已退订</Tag> },
    { title: '订阅时间', dataIndex: 'created_at', width: 180, render: dateTime },
    { title: '确认时间', dataIndex: 'confirmed_at', width: 180, render: dateTime },
    { title: '退订时间', dataIndex: 'unsubscribed_at', width: 180, render: dateTime },
    { title: '最后发送', dataIndex: 'last_sent_at', width: 180, render: dateTime },
  ]

  return <Space direction="vertical" size="middle" style={{ width: '100%' }}>
    <div className="content-editor-header">
      <div>
        <Typography.Title level={4} style={{ margin: 0 }}>退订列表</Typography.Title>
        <Typography.Text type="secondary">查看已主动退订或由后台停用的邮件订阅者。</Typography.Text>
      </div>
      <Button icon={<ReloadOutlined />} loading={loading} onClick={() => load()}>刷新</Button>
    </div>
    <Card>
      <Input.Search
        allowClear
        enterButton={<SearchOutlined />}
        placeholder="搜索邮箱"
        style={{ width: 320, maxWidth: '100%', marginBottom: 16 }}
        onSearch={(value) => { setLoading(true); setPage(1); setQ(value.trim()) }}
      />
      <Table
        rowKey="id"
        loading={loading}
        columns={columns}
        dataSource={rows}
        scroll={{ x: 1200 }}
        pagination={{
          current: page,
          pageSize: size,
          total,
          showSizeChanger: true,
          showTotal: (count) => `共 ${count} 条退订记录`,
          onChange: (nextPage, nextSize) => { setLoading(true); setPage(nextPage); setSize(nextSize) },
        }}
      />
    </Card>
  </Space>
}
