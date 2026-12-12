import { useCallback, useEffect, useState } from 'react'
import { Alert, Button, Card, Col, Form, Input, Modal, Popconfirm, Row, Select, Space, Statistic, Tabs, Tag, Typography, message } from 'antd'
import { Table } from '../../components/ResizableTable'
import { EditOutlined, MailOutlined, ReloadOutlined, SendOutlined } from '@ant-design/icons'
import axios from 'axios'
import {
  disablePriceSubscriber, getPriceEmailTemplates, listPriceSubscribers, resendPriceSubscriberConfirmation,
  updatePriceEmailTemplates, type PriceEmailTemplates, type PriceSubscriber,
} from '../../api/priceUpdates'
import RichTextEditor from '../../components/RichTextEditor'
import type { ApiEnvelope } from '../../api/client'

const { Text, Title } = Typography
const date = (value?: string) => value ? new Date(value).toLocaleString() : '—'
const statusColor = (value: string) => ({ active: 'green', completed: 'green', partial: 'orange', failed: 'red', pending: 'blue', unsubscribed: 'default', disabled: 'red' }[value] || 'default')
const statusLabel = (value: string) => ({ active: '已订阅', pending: '待确认', unsubscribed: '已退订', disabled: '发送失败停用' }[value] || value)
const acquisitionLabel = (value: string) => ({ self_subscribed: '主动订阅', imported: '导入联系人' }[value] || value)
const errorMessage = (error: unknown) => axios.isAxiosError<ApiEnvelope>(error) ? error.response?.data?.message || error.message : error instanceof Error ? error.message : '操作失败'
const continentNames: Record<string, string> = {
  AF: '非洲', AN: '南极洲', AS: '亚洲', EU: '欧洲', NA: '北美洲', OC: '大洋洲', SA: '南美洲',
}
const countryName = (code: string) => {
  if (!code) return ''
  try { return new Intl.DisplayNames(['zh-CN'], { type: 'region' }).of(code) || code }
  catch { return code }
}
const sourceLocation = (row: PriceSubscriber) => [
  continentNames[row.source_continent] || row.source_continent,
  countryName(row.source_country),
  row.source_city,
].filter(Boolean).join(' - ') || '—'

export default function PriceUpdatesPage() {
  const [templateForm] = Form.useForm<PriceEmailTemplates>()
  const [subscribers, setSubscribers] = useState<PriceSubscriber[]>([])
  const [total, setTotal] = useState(0)
  const [overallTotal, setOverallTotal] = useState(0)
  const [activeTotal, setActiveTotal] = useState(0)
  const [loading, setLoading] = useState(false)
  const [query, setQuery] = useState('')
  const [searchQuery, setSearchQuery] = useState('')
  const [status, setStatus] = useState<string>()
  const [acquisitionType, setAcquisitionType] = useState<string>()
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(20)
  const [resendingId, setResendingId] = useState<number>()
  const [templateOpen, setTemplateOpen] = useState(false)
  const [templateLoading, setTemplateLoading] = useState(false)
  const [templateSaving, setTemplateSaving] = useState(false)
  const load = useCallback(async () => {
    setLoading(true)
    try {
      const [result, all, active] = await Promise.all([
        listPriceSubscribers({ page, size: pageSize, q: searchQuery || undefined, status, acquisition_type: acquisitionType }),
        listPriceSubscribers({ page: 1, size: 1 }),
        listPriceSubscribers({ page: 1, size: 1, status: 'active' }),
      ])
      setSubscribers(result.list); setTotal(result.total); setOverallTotal(all.total); setActiveTotal(active.total)
    }
    catch (e) { message.error(errorMessage(e)) } finally { setLoading(false) }
  }, [acquisitionType, page, pageSize, searchQuery, status])
  useEffect(() => { void load() }, [load])
  async function disable(id: number) { try { await disablePriceSubscriber(id); message.success('已停止该订阅'); await load() } catch (e) { message.error(errorMessage(e)) } }
  async function resendConfirmation(id: number) {
    setResendingId(id)
    try { await resendPriceSubscriberConfirmation(id); message.success('订阅确认邮件已重发'); await load() }
    catch (e) { message.error(errorMessage(e)) } finally { setResendingId(undefined) }
  }
  async function openTemplates() {
    setTemplateOpen(true)
    setTemplateLoading(true)
    try { templateForm.setFieldsValue(await getPriceEmailTemplates()) }
    catch (e) { message.error(errorMessage(e)); setTemplateOpen(false) }
    finally { setTemplateLoading(false) }
  }
  async function saveTemplates() {
    const values = await templateForm.validateFields()
    setTemplateSaving(true)
    try { templateForm.setFieldsValue(await updatePriceEmailTemplates(values)); message.success('邮件模板已保存并立即生效'); setTemplateOpen(false) }
    catch (e) { message.error(errorMessage(e)) } finally { setTemplateSaving(false) }
  }

  return <div><Space direction="vertical" size={20} style={{ width: '100%' }}>
    <div style={{ display: 'flex', justifyContent: 'space-between', gap: 16, flexWrap: 'wrap' }}><div><Title level={2} style={{ marginBottom: 4 }}><MailOutlined /> 订阅者</Title><Text type="secondary">管理邮件订阅状态、邮件类型权限和订阅确认。</Text></div><Space wrap><Button icon={<EditOutlined />} onClick={openTemplates}>订阅邮件模板</Button><Button icon={<ReloadOutlined />} loading={loading} onClick={load}>刷新</Button></Space></div>
    <Row gutter={[16, 16]}><Col xs={24} sm={12}><Card><Statistic title="订阅总数" value={overallTotal} /></Card></Col><Col xs={24} sm={12}><Card><Statistic title="当前活跃" value={activeTotal} /></Card></Col></Row>
    <Card title="订阅者">
      <Space wrap style={{ marginBottom: 16 }}>
        <Input.Search
          allowClear
          value={query}
          placeholder="搜索邮箱"
          enterButton="搜索"
          style={{ width: 320, maxWidth: '100%' }}
          onChange={event => setQuery(event.target.value)}
          onSearch={value => { setPage(1); setSearchQuery(value.trim()) }}
        />
        <Select
          allowClear
          value={status}
          placeholder="全部订阅状态"
          style={{ width: 180 }}
          options={[
            { value: 'active', label: '已订阅' },
            { value: 'pending', label: '待确认' },
            { value: 'unsubscribed', label: '已退订' },
            { value: 'disabled', label: '发送失败停用' },
          ]}
          onChange={value => { setPage(1); setStatus(value) }}
        />
        <Select
          allowClear
          value={acquisitionType}
          placeholder="全部获取方式"
          style={{ width: 160 }}
          options={[
            { value: 'self_subscribed', label: '主动订阅' },
            { value: 'imported', label: '导入联系人' },
          ]}
          onChange={value => { setPage(1); setAcquisitionType(value) }}
        />
        {(searchQuery || status || acquisitionType) && <Button onClick={() => { setQuery(''); setSearchQuery(''); setStatus(undefined); setAcquisitionType(undefined); setPage(1) }}>重置筛选</Button>}
        <Text type="secondary">当前条件共 {total} 条</Text>
      </Space>
      <Table rowKey="id" loading={loading} scroll={{ x: 1750 }} pagination={{ current: page, pageSize, total, showSizeChanger: true, showTotal: value => `共 ${value} 条` }} onChange={pagination => { setPage(pagination.current || 1); setPageSize(pagination.pageSize || 20) }} dataSource={subscribers} columns={[
      { title: 'ID', dataIndex: 'id', fixed: 'left' as const, width: 70 },
      { title: '邮箱', dataIndex: 'email', fixed: 'left' as const, width: 280, ellipsis: true, render: value => <Text copyable={Boolean(value)}>{value || '—'}</Text> },
      { title: '获取方式', dataIndex: 'acquisition_type', width: 120, render: value => <Tag color={value === 'self_subscribed' ? 'green' : 'blue'}>{acquisitionLabel(value)}</Tag> },
      { title: '语言', dataIndex: 'locale', width: 80 }, { title: '状态', dataIndex: 'status', width: 110, render: value => <Tag color={statusColor(value)}>{statusLabel(value)}</Tag> },
      { title: '库存更新', dataIndex: 'inventory_updates', width: 100, render: value => value ? <Tag color="green">接收</Tag> : <Tag>关闭</Tag> },
      { title: '每日价格', dataIndex: 'daily_price_updates', width: 100, render: value => value ? <Tag color="green">接收</Tag> : <Tag>关闭</Tag> },
      { title: '营销邮件', dataIndex: 'marketing_emails', width: 100, render: value => value ? <Tag color="green">接收</Tag> : <Tag>关闭</Tag> },
      { title: '订阅 IP', dataIndex: 'source_ip', width: 150, render: value => value || '—' },
      { title: 'IP 来源', width: 260, render: (_, row) => sourceLocation(row) },
      { title: '订阅时间', dataIndex: 'confirmed_at', width: 180, render: date }, { title: '最近发送', dataIndex: 'last_sent_at', width: 180, render: date }, { title: '连续失败', dataIndex: 'consecutive_failures', width: 100 },
      { title: '停用原因', dataIndex: 'disabled_reason', width: 280, ellipsis: true, render: value => value || '—' },
      { title: '操作', fixed: 'right' as const, width: 160, render: (_, row) => row.status === 'active'
        ? <Popconfirm title="确定停止该订阅？" onConfirm={() => disable(row.id)}><Button danger type="link">停用</Button></Popconfirm>
        : row.status === 'pending'
          ? <Popconfirm title="确定启用该历史订阅并发送成功邮件？" onConfirm={() => resendConfirmation(row.id)}><Button type="link" icon={<SendOutlined />} loading={resendingId === row.id}>启用并发送</Button></Popconfirm>
          : null },
    ]} />
    </Card>
  </Space>
    <Modal
      title="编辑订阅邮件模板"
      open={templateOpen}
      width={920}
      okText="保存模板"
      cancelText="取消"
      confirmLoading={templateSaving}
      okButtonProps={{ disabled: templateLoading }}
      onOk={saveTemplates}
      onCancel={() => setTemplateOpen(false)}
      styles={{ body: { maxHeight: '72vh', overflowY: 'auto' } }}
    >
      <Form form={templateForm} layout="vertical" disabled={templateLoading}>
        <Alert
          showIcon
          type="info"
          message="统一邮件发送"
          description="模板会使用系统邮箱配置中选定的 Resend 或 SMTP 通道发送。邮件底部的退订与设置入口会进入订阅者的邮件权限页面，同时保留标准一键退订邮件头。"
          style={{ marginBottom: 16 }}
        />
        <Form.Item name="from_name" label="发件人名称" extra="留空时使用“系统管理 → 邮箱配置”中的全局发件人名称。" rules={[{ max: 120 }]}>
          <Input placeholder="例如：Starpleats Price Desk" />
        </Form.Item>
        <Tabs items={[
          {
            key: 'confirmation', label: '订阅成功邮件', forceRender: true, children: <>
              <Form.Item name="confirmation_subject" label="Subject" rules={[{ required: true, message: '请输入邮件主题' }, { max: 255 }]}>
                <Input placeholder="You’re subscribed to Starpleats updates" />
              </Form.Item>
              <Form.Item name="confirmation_body" label="邮件模板" extra="可用 {{site_url}} 主站链接、{{unsubscribe_url}} 退订入口、{{settings_url}} 邮件设置入口；两个管理入口都会进入当前订阅者的邮件权限页面。" rules={[{ required: true, message: '请输入邮件模板' }]}>
                <RichTextEditor minHeight={280} />
              </Form.Item>
            </>,
          },
          {
            key: 'digest', label: '价格广播邮件', forceRender: true, children: <>
              <Form.Item name="digest_subject" label="Subject" rules={[{ required: true, message: '请输入邮件主题' }, { max: 255 }]}>
                <Input placeholder="Wholesale price update" />
              </Form.Item>
              <Form.Item name="digest_body" label="邮件模板" extra="可用 {{quote_title}} 报价标题、{{quote_url}} 对应报价链接、{{price_table}} 价格表、{{site_url}} 主站链接、{{unsubscribe_url}} 退订入口、{{settings_url}} 邮件设置入口；若省略报价标题、价格表或管理入口，系统会自动追加。" rules={[{ required: true, message: '请输入邮件模板' }]}>
                <RichTextEditor minHeight={280} />
              </Form.Item>
            </>,
          },
        ]} />
      </Form>
    </Modal>
  </div>
}
