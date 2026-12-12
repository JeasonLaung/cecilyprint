import { useEffect, useState } from 'react'
import { Button, Card, Modal, Space, Tag, Typography, message } from 'antd'
import { Table } from '../../components/ResizableTable'
import { EyeOutlined, MailOutlined, ReloadOutlined } from '@ant-design/icons'
import axios from 'axios'
import { listInventoryPriceBroadcasts } from '../../api/priceUpdates'
import { listMarketingDeliveries, type MarketingCampaign, type MarketingDelivery } from '../../api/marketing'
import type { ApiEnvelope } from '../../api/client'

const { Text, Title } = Typography
const date = (value?: string) => value ? new Date(value).toLocaleString() : '—'
const errorMessage = (error: unknown) => axios.isAxiosError<ApiEnvelope>(error) ? error.response?.data?.message || error.message : error instanceof Error ? error.message : '操作失败'

export default function InventoryPriceBroadcastPage() {
  const [broadcasts, setBroadcasts] = useState<MarketingCampaign[]>([])
  const [loading, setLoading] = useState(false)
  const [detailBroadcast, setDetailBroadcast] = useState<MarketingCampaign>()
  const [deliveries, setDeliveries] = useState<MarketingDelivery[]>([])
  const [deliveryLoading, setDeliveryLoading] = useState(false)

  async function load() {
    setLoading(true)
    try { setBroadcasts((await listInventoryPriceBroadcasts({ size: 50 })).list) }
    catch (e) { message.error(errorMessage(e)) } finally { setLoading(false) }
  }
  useEffect(() => {
    void load()
  }, [])
  useEffect(() => {
    if (!broadcasts.some(item => item.status === 'sending')) return
    const timer = window.setInterval(() => { void load() }, 2500)
    return () => window.clearInterval(timer)
  }, [broadcasts])
  async function showDeliveries(row: MarketingCampaign) {
    setDetailBroadcast(row); setDeliveryLoading(true)
    try { setDeliveries((await listMarketingDeliveries(row.id, { size: 200 })).list) }
    catch (e) { message.error(errorMessage(e)) } finally { setDeliveryLoading(false) }
  }
  const broadcastStatus = (value: string) => ({ draft: 'default', sending: 'processing', completed: 'success', partial: 'warning', failed: 'error' }[value] || 'default')

  return <div><Space direction="vertical" size={20} style={{ width: '100%' }}>
    <div style={{ display: 'flex', justifyContent: 'space-between', gap: 16, flexWrap: 'wrap' }}>
      <div><Title level={2} style={{ marginBottom: 4 }}><MailOutlined /> 广播管理</Title><Text type="secondary">查看库存价格邮件的发送结果。</Text></div>
      <Button icon={<ReloadOutlined />} loading={loading} onClick={load}>刷新</Button>
    </div>
    <Card title="广播日志"><Table rowKey="id" loading={loading} dataSource={broadcasts} scroll={{ x: 980 }} pagination={{ pageSize: 10 }} columns={[
      { title: '时间', dataIndex: 'created_at', width: 180, render: date }, { title: '邮件主题', dataIndex: 'subject', minWidth: 240 },
      { title: '状态', dataIndex: 'status', width: 110, render: value => <Tag color={broadcastStatus(value)}>{value}</Tag> }, { title: '收件人', dataIndex: 'recipient_count', width: 90 },
      { title: '成功', dataIndex: 'success_count', width: 80 }, { title: '失败', dataIndex: 'failure_count', width: 80 },
      { title: '错误', dataIndex: 'error_message', minWidth: 220, render: value => value || '—' },
      { title: '明细', fixed: 'right' as const, width: 90, render: (_, row) => <Button size="small" icon={<EyeOutlined />} onClick={() => showDeliveries(row)}>查看</Button> },
    ]} /></Card>
  </Space>
    <Modal title={`投递明细${detailBroadcast ? ` · ${detailBroadcast.subject}` : ''}`} open={!!detailBroadcast} footer={null} width={900} onCancel={() => setDetailBroadcast(undefined)}>
      <Table rowKey="id" loading={deliveryLoading} dataSource={deliveries} scroll={{ x: 800 }} pagination={{ pageSize: 20 }} columns={[
        { title: '邮箱', dataIndex: 'email', minWidth: 240 }, { title: '状态', dataIndex: 'status', width: 100, render: value => <Tag color={value === 'sent' ? 'success' : value === 'failed' ? 'error' : 'processing'}>{value}</Tag> },
        { title: '发送时间', dataIndex: 'sent_at', width: 180, render: date }, { title: '失败原因', dataIndex: 'error_message', minWidth: 240, render: value => value || '—' },
      ]} />
    </Modal>
  </div>
}
