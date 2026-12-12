import { CheckCircleOutlined, EyeOutlined, LinkOutlined, ReloadOutlined } from '@ant-design/icons'
import { Button, Card, Input, Modal, Select, Space, Tag, Typography, message } from 'antd'
import { Table } from '../../components/ResizableTable'
import type { ColumnsType } from 'antd/es/table'
import { useEffect, useState } from 'react'
import { listMarketingClickEvents, listMarketingOpenEvents, listMarketingSendLogs, type MarketingClickEvent, type MarketingOpenEvent, type MarketingSendLog } from '../../api/marketing'

function dateTime(value?: string) {
  return value ? new Date(value).toLocaleString() : '-'
}

const continentNames: Record<string, string> = {
  AF: '非洲', AN: '南极洲', AS: '亚洲', EU: '欧洲', NA: '北美洲', OC: '大洋洲', SA: '南美洲',
}

function eventLocation(row: MarketingOpenEvent | MarketingClickEvent) {
  let country = row.source_country
  try { country = new Intl.DisplayNames(['zh-CN'], { type: 'region' }).of(row.source_country) || row.source_country }
  catch { /* keep the stored country code */ }
  return [continentNames[row.source_continent] || row.source_continent, country, row.source_city].filter(Boolean).join(' - ') || '-'
}

export default function MarketingSendLogsPage() {
  const [rows, setRows] = useState<MarketingSendLog[]>([])
  const [total, setTotal] = useState(0)
  const [page, setPage] = useState(1)
  const [size, setSize] = useState(20)
  const [q, setQ] = useState('')
  const [status, setStatus] = useState<string>()
  const [engagement, setEngagement] = useState<string>()
  const [type, setType] = useState<string>()
  const [loading, setLoading] = useState(true)
  const [openLog, setOpenLog] = useState<MarketingSendLog>()
  const [openEvents, setOpenEvents] = useState<MarketingOpenEvent[]>([])
  const [openTotal, setOpenTotal] = useState(0)
  const [openPage, setOpenPage] = useState(1)
  const [openSize, setOpenSize] = useState(10)
  const [openLoading, setOpenLoading] = useState(false)
  const [clickLog, setClickLog] = useState<MarketingSendLog>()
  const [clickEvents, setClickEvents] = useState<MarketingClickEvent[]>([])
  const [clickTotal, setClickTotal] = useState(0)
  const [clickPage, setClickPage] = useState(1)
  const [clickSize, setClickSize] = useState(10)
  const [clickLoading, setClickLoading] = useState(false)

  async function load() {
    setLoading(true)
    try {
      const result = await listMarketingSendLogs({ page, size, q, status, engagement, type })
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
    listMarketingSendLogs({ page, size, q, status, engagement, type })
      .then((result) => {
        if (cancelled) return
        setRows(result.list)
        setTotal(result.total)
      })
      .catch((error) => { if (!cancelled) message.error((error as Error).message) })
      .finally(() => { if (!cancelled) setLoading(false) })
    return () => { cancelled = true }
  }, [page, size, q, status, engagement, type])

  useEffect(() => {
    if (!openLog) return
    let cancelled = false
    setOpenLoading(true)
    listMarketingOpenEvents(openLog.id, { page: openPage, size: openSize })
      .then((result) => {
        if (cancelled) return
        setOpenEvents(result.list)
        setOpenTotal(result.total)
      })
      .catch((error) => { if (!cancelled) message.error((error as Error).message) })
      .finally(() => { if (!cancelled) setOpenLoading(false) })
    return () => { cancelled = true }
  }, [openLog, openPage, openSize])

  useEffect(() => {
    if (!clickLog) return
    let cancelled = false
    setClickLoading(true)
    listMarketingClickEvents(clickLog.id, { page: clickPage, size: clickSize })
      .then((result) => {
        if (cancelled) return
        setClickEvents(result.list)
        setClickTotal(result.total)
      })
      .catch((error) => { if (!cancelled) message.error((error as Error).message) })
      .finally(() => { if (!cancelled) setClickLoading(false) })
    return () => { cancelled = true }
  }, [clickLog, clickPage, clickSize])

  const columns: ColumnsType<MarketingSendLog> = [
    { title: 'ID', dataIndex: 'id', width: 70 },
    { title: '来源', dataIndex: 'type', width: 120, render: (value) => <Tag color={value === 'inventory_prices' ? 'blue' : value === 'template_test' ? 'gold' : value === 'email_draft' ? 'green' : 'purple'}>{value === 'inventory_prices' ? '价格广播' : value === 'template_test' ? '模板测试' : value === 'email_draft' ? '草稿箱' : value === 'system_email' ? '系统邮件' : value === 'marketing' ? '营销活动' : '历史来源'}</Tag> },
    { title: '发送内容', dataIndex: 'source_name', minWidth: 180, render: (value, row) => <div><Typography.Text strong>{value}</Typography.Text><br /><Typography.Text type="secondary" ellipsis style={{ maxWidth: 260 }}>{row.subject}</Typography.Text></div> },
    { title: '收件邮箱', dataIndex: 'email', minWidth: 220 },
    { title: '发送状态', dataIndex: 'status', width: 110, render: (value) => <Tag color={value === 'sent' ? 'success' : value === 'failed' ? 'error' : 'processing'}>{value === 'sent' ? '发送成功' : value === 'failed' ? '发送失败' : '发送中'}</Tag> },
    { title: '发送时间', dataIndex: 'sent_at', width: 180, render: dateTime },
    { title: '打开', width: 170, render: (_, row) => row.open_count > 0 ? <Space size={4}><Button type="link" size="small" icon={<EyeOutlined />} onClick={() => { setOpenEvents([]); setOpenTotal(0); setOpenPage(1); setOpenLog(row) }}>{row.open_count} 次</Button><Typography.Text type="secondary">{dateTime(row.first_opened_at)}</Typography.Text></Space> : <Typography.Text type="secondary">未打开</Typography.Text> },
    { title: '点击', width: 170, render: (_, row) => row.click_count > 0 ? <Space size={4}><Button type="link" size="small" icon={<LinkOutlined />} onClick={() => { setClickEvents([]); setClickTotal(0); setClickPage(1); setClickLog(row) }}>{row.click_count} 次</Button><Typography.Text type="secondary">{dateTime(row.first_clicked_at)}</Typography.Text></Space> : <Typography.Text type="secondary">未点击</Typography.Text> },
    { title: '结果', minWidth: 220, render: (_, row) => row.status === 'sent' && row.open_count > 0 ? <CheckCircleOutlined style={{ color: '#52c41a' }} /> : <Typography.Text ellipsis={{ tooltip: row.error_message }} style={{ maxWidth: 280 }}>{row.error_message || '-'}</Typography.Text> },
  ]

  return <Space direction="vertical" size="middle" style={{ width: '100%' }}>
    <div className="content-editor-header">
      <div>
        <Typography.Title level={4} style={{ margin: 0 }}>发送日志</Typography.Title>
        <Typography.Text type="secondary">查看手工邮件、系统邮件、营销活动和价格广播的发送与互动记录。</Typography.Text>
      </div>
      <Button icon={<ReloadOutlined />} loading={loading} onClick={() => load()}>刷新</Button>
    </div>
    <Card>
      <Space wrap style={{ marginBottom: 16 }}>
        <Input.Search allowClear placeholder="搜索活动、主题或邮箱" style={{ width: 300 }} onSearch={(value) => { setLoading(true); setPage(1); setQ(value.trim()) }} />
        <Select allowClear placeholder="发送来源" value={type} style={{ width: 140 }} onChange={(value) => { setLoading(true); setPage(1); setType(value) }} options={[{ value: 'email_draft', label: '草稿箱' }, { value: 'marketing', label: '营销活动' }, { value: 'inventory_prices', label: '价格广播' }, { value: 'template_test', label: '模板测试' }, { value: 'system_email', label: '系统邮件' }]} />
        <Select allowClear placeholder="发送状态" value={status} style={{ width: 140 }} onChange={(value) => { setLoading(true); setPage(1); setStatus(value) }} options={[{ value: 'sent', label: '发送成功' }, { value: 'failed', label: '发送失败' }, { value: 'sending', label: '发送中' }]} />
        <Select allowClear placeholder="互动状态" value={engagement} style={{ width: 140 }} onChange={(value) => { setLoading(true); setPage(1); setEngagement(value) }} options={[{ value: 'opened', label: '已打开' }, { value: 'clicked', label: '已点击' }, { value: 'unopened', label: '未打开' }]} />
      </Space>
      <Table rowKey="id" loading={loading} columns={columns} dataSource={rows} scroll={{ x: 1250 }} pagination={{ current: page, pageSize: size, total, showSizeChanger: true, showTotal: (count) => `共 ${count} 条`, onChange: (nextPage, nextSize) => { setLoading(true); setPage(nextPage); setSize(nextSize) } }} />
    </Card>
    <Modal title={`打开记录 · ${openLog?.email || ''}`} open={Boolean(openLog)} width={1080} footer={null} onCancel={() => setOpenLog(undefined)}>
      <Table
        rowKey="id"
        loading={openLoading}
        dataSource={openEvents}
        scroll={{ x: 980 }}
        columns={[
          { title: '打开时间', dataIndex: 'opened_at', width: 200, render: dateTime },
          { title: 'IP', dataIndex: 'client_ip', width: 170, render: (value: string) => value || '-' },
          { title: 'UA', dataIndex: 'user_agent', width: 300, ellipsis: true, render: (value: string) => value || '-' },
          { title: '洲 - 国家 - 城市', render: (_: unknown, row: MarketingOpenEvent) => eventLocation(row) },
        ]}
        pagination={{ current: openPage, pageSize: openSize, total: openTotal, showSizeChanger: true, showTotal: count => `共 ${count} 条`, onChange: (nextPage, nextSize) => { setOpenPage(nextPage); setOpenSize(nextSize) } }}
      />
    </Modal>
    <Modal title={`点击记录 · ${clickLog?.email || ''}`} open={Boolean(clickLog)} width={980} footer={null} onCancel={() => setClickLog(undefined)}>
      <Table
        rowKey="id"
        loading={clickLoading}
        dataSource={clickEvents}
        scroll={{ x: 900 }}
        columns={[
          { title: '点击时间', dataIndex: 'clicked_at', width: 200, render: dateTime },
          { title: 'IP', dataIndex: 'client_ip', width: 170, render: (value: string) => value || '-' },
          { title: '洲 - 国家 - 城市', width: 240, render: (_: unknown, row: MarketingClickEvent) => eventLocation(row) },
          { title: '目标链接', dataIndex: 'url', width: 350, ellipsis: true, render: (value: string) => value ? <Typography.Link href={value} target="_blank" rel="noreferrer">{value}</Typography.Link> : '-' },
        ]}
        pagination={{ current: clickPage, pageSize: clickSize, total: clickTotal, showSizeChanger: true, showTotal: count => `共 ${count} 条`, onChange: (nextPage, nextSize) => { setClickPage(nextPage); setClickSize(nextSize) } }}
      />
    </Modal>
  </Space>
}
