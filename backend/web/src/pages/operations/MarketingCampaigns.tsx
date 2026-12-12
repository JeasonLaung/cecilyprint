import { DeleteOutlined, EditOutlined, EyeOutlined, PlusOutlined, ReloadOutlined, SendOutlined } from '@ant-design/icons'
import { Button, Card, Input, Modal, Popconfirm, Progress, Select, Space, Tag, Typography, message } from 'antd'
import { Table } from '../../components/ResizableTable'
import type { ColumnsType } from 'antd/es/table'
import { useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import {
  deleteMarketingCampaign, listMarketingCampaigns, listMarketingDeliveries, sendMarketingCampaign,
  type CampaignStatus, type MarketingCampaign, type MarketingDelivery,
} from '../../api/marketing'

const statusMeta: Record<CampaignStatus, { label: string; color: string }> = {
  draft: { label: '草稿', color: 'default' },
  sending: { label: '发送中', color: 'processing' },
  completed: { label: '已完成', color: 'success' },
  partial: { label: '部分失败', color: 'warning' },
  failed: { label: '失败', color: 'error' },
}

export default function MarketingCampaignsPage() {
  const nav = useNavigate()
  const [rows, setRows] = useState<MarketingCampaign[]>([])
  const [total, setTotal] = useState(0)
  const [page, setPage] = useState(1)
  const [size, setSize] = useState(20)
  const [q, setQ] = useState('')
  const [status, setStatus] = useState<CampaignStatus>()
  const [loading, setLoading] = useState(true)
  const [sendingID, setSendingID] = useState<number>()
  const [detailCampaign, setDetailCampaign] = useState<MarketingCampaign>()
  const [deliveries, setDeliveries] = useState<MarketingDelivery[]>([])
  const [deliveryLoading, setDeliveryLoading] = useState(false)
  const basePath = '/operations/marketing-campaigns'

  async function load(silent = false) {
    if (!silent) setLoading(true)
    try {
      const result = await listMarketingCampaigns({ page, size, q, status })
      setRows(result.list)
      setTotal(result.total)
    } catch (error) {
      if (!silent) message.error((error as Error).message)
    } finally {
      if (!silent) setLoading(false)
    }
  }

  useEffect(() => { void load() }, [page, size, q, status])

  const hasSendingCampaign = rows.some((row) => row.status === 'sending')
  useEffect(() => {
    if (!hasSendingCampaign) return
    const timer = window.setInterval(() => { void load(true) }, 2500)
    return () => window.clearInterval(timer)
  }, [hasSendingCampaign, page, size, q, status])

  async function send(row: MarketingCampaign) {
    setSendingID(row.id)
    try {
      const current = await sendMarketingCampaign(row.id)
      setRows((items) => items.map((item) => item.id === row.id ? current : item))
      message.success('群发任务已开始，可在列表中查看进度')
    } catch (error) {
      message.error((error as Error).message)
    } finally {
      setSendingID(undefined)
    }
  }

  async function remove(row: MarketingCampaign) {
    try {
      await deleteMarketingCampaign(row.id)
      message.success('营销活动已删除')
      await load()
    } catch (error) {
      message.error((error as Error).message)
    }
  }

  async function showDeliveries(row: MarketingCampaign) {
    setDetailCampaign(row)
    setDeliveryLoading(true)
    try {
      const result = await listMarketingDeliveries(row.id, { size: 200 })
      setDeliveries(result.list)
    } catch (error) {
      message.error((error as Error).message)
    } finally {
      setDeliveryLoading(false)
    }
  }

  const columns: ColumnsType<MarketingCampaign> = [
    { title: 'ID', dataIndex: 'id', width: 70 },
    { title: '活动名称', dataIndex: 'name', minWidth: 200 },
    { title: '邮件主题', dataIndex: 'subject', minWidth: 260 },
    { title: '状态', dataIndex: 'status', width: 110, render: (value: CampaignStatus) => <Tag color={statusMeta[value].color}>{statusMeta[value].label}</Tag> },
    {
      title: '投递进度', width: 190,
      render: (_, row) => {
        if (row.status === 'draft') return <Typography.Text type="secondary">尚未发送</Typography.Text>
        const percent = row.recipient_count ? Math.round(((row.success_count + row.failure_count) / row.recipient_count) * 100) : row.status === 'sending' ? 0 : 100
        return <div style={{ minWidth: 150 }}>
          <Progress percent={percent} size="small" status={row.failure_count ? 'exception' : row.status === 'sending' ? 'active' : 'success'} />
          <Typography.Text type="secondary">成功 {row.success_count} · 失败 {row.failure_count}</Typography.Text>
        </div>
      },
    },
    { title: '创建时间', dataIndex: 'created_at', width: 180, render: (value) => new Date(value).toLocaleString() },
    {
      title: '操作', fixed: 'right', width: 270,
      render: (_, row) => {
        const canEdit = row.status === 'draft' || (row.status === 'failed' && row.success_count === 0)
        const canSend = row.status === 'draft' || row.status === 'failed' || row.status === 'partial'
        return <Space size="small">
          {canEdit && <Button size="small" icon={<EditOutlined />} onClick={() => nav(`${basePath}/${row.id}/edit`)}>编辑</Button>}
          {(row.status !== 'draft' || row.recipient_count > 0) && <Button size="small" icon={<EyeOutlined />} onClick={() => showDeliveries(row)}>明细</Button>}
          {canSend && <Popconfirm
            title={row.status === 'partial' ? '重试失败的投递？' : '向全部活跃订阅者群发？'}
            description="发送后活动内容将锁定，请确认主题与正文无误。"
            onConfirm={() => send(row)}
          ><Button size="small" type="primary" icon={<SendOutlined />} loading={sendingID === row.id}>{row.status === 'partial' ? '重试' : '发送'}</Button></Popconfirm>}
          <Popconfirm title={`删除活动“${row.name}”？`} onConfirm={() => remove(row)} disabled={row.status === 'sending'}>
            <Button size="small" danger type="text" icon={<DeleteOutlined />} disabled={row.status === 'sending'} />
          </Popconfirm>
        </Space>
      },
    },
  ]

  const deliveryColumns: ColumnsType<MarketingDelivery> = [
    { title: 'ID', dataIndex: 'id', width: 70 },
    { title: '订阅邮箱', dataIndex: 'email', minWidth: 240 },
    { title: '状态', dataIndex: 'status', width: 100, render: (value) => <Tag color={value === 'sent' ? 'success' : value === 'failed' ? 'error' : 'processing'}>{value === 'sent' ? '成功' : value === 'failed' ? '失败' : '发送中'}</Tag> },
    { title: '发送时间', dataIndex: 'sent_at', width: 180, render: (value) => value ? new Date(value).toLocaleString() : '-' },
    { title: '失败原因', dataIndex: 'error_message', minWidth: 260, render: (value) => value || '-' },
  ]

  return <Space direction="vertical" size="middle" style={{ width: '100%' }}>
    <div className="content-editor-header">
      <div>
        <Typography.Title level={4} style={{ margin: 0 }}>营销活动</Typography.Title>
        <Typography.Text type="secondary">创建邮件活动，向所有已确认且活跃的订阅者群发。</Typography.Text>
      </div>
      <Space>
        <Button icon={<ReloadOutlined />} onClick={() => load()} loading={loading}>刷新</Button>
        <Button type="primary" icon={<PlusOutlined />} onClick={() => nav(`${basePath}/new`)}>新建活动</Button>
      </Space>
    </div>
    <Card>
      <Space wrap style={{ marginBottom: 16 }}>
        <Input.Search allowClear placeholder="搜索活动名称或邮件主题" onSearch={(value) => { setPage(1); setQ(value.trim()) }} style={{ width: 280 }} />
        <Select allowClear placeholder="全部状态" value={status} onChange={(value) => { setPage(1); setStatus(value) }} style={{ width: 140 }} options={
          Object.entries(statusMeta).map(([value, meta]) => ({ value, label: meta.label }))
        } />
      </Space>
      <Table rowKey="id" loading={loading} columns={columns} dataSource={rows} scroll={{ x: 1200 }} pagination={{
        current: page, pageSize: size, total, showSizeChanger: true, showTotal: (count) => `共 ${count} 个活动`,
        onChange: (nextPage, nextSize) => { setPage(nextPage); setSize(nextSize) },
      }} />
    </Card>

    <Modal title={`投递明细${detailCampaign ? ` · ${detailCampaign.name}` : ''}`} open={!!detailCampaign} footer={null} width={900} onCancel={() => setDetailCampaign(undefined)}>
      <Table rowKey="id" loading={deliveryLoading} columns={deliveryColumns} dataSource={deliveries} scroll={{ x: 850 }} pagination={{ pageSize: 20, showSizeChanger: true }} />
    </Modal>
  </Space>
}
