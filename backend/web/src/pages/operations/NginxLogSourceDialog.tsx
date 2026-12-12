import { useEffect, useState } from 'react'
import { ArrowLeftOutlined, PlusOutlined } from '@ant-design/icons'
import { Alert, Button, Form, Input, InputNumber, Modal, Popconfirm, Select, Space, Switch, Tag, Tooltip, Typography, message } from 'antd'
import { Table } from '../../components/ResizableTable'
import type { ColumnsType } from 'antd/es/table'
import { deleteCrawlerSource, listCrawlerSources, upsertCrawlerSource, type SEOCrawlerSource } from '../../api/seo'

interface Props {
  open: boolean
  onClose: () => void
  onSaved?: () => void
}

type SourceForm = Pick<SEOCrawlerSource, 'source_name' | 'source_type' | 'site_host' | 'file_path' | 'interval_minutes' | 'enabled' | 'collect_ai_crawlers' | 'collect_traffic'>

export default function NginxLogSourceDialog({ open, onClose, onSaved }: Props) {
  const [sources, setSources] = useState<SEOCrawlerSource[]>([])
  const [loading, setLoading] = useState(false)
  const [saving, setSaving] = useState(false)
  const [editing, setEditing] = useState<SEOCrawlerSource | null>(null)
  const [showForm, setShowForm] = useState(false)
  const [form] = Form.useForm<SourceForm>()
  const sourceType = Form.useWatch('source_type', form)
  const sourceName = Form.useWatch('source_name', form)
  const isEdge = sourceType === 'cloudflare_queue'

  async function load() {
    setLoading(true)
    try {
      setSources(await listCrawlerSources())
    } catch (error) {
      message.error((error as Error).message)
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    if (!open) return
    setShowForm(false)
    setEditing(null)
    void load()
  }, [open])

  function edit(source?: SEOCrawlerSource) {
    setEditing(source || null)
    form.resetFields()
    form.setFieldsValue(source || {
      source_name: '', source_type: 'nginx_file', site_host: '', file_path: '/var/log/nginx/access.log', interval_minutes: 10,
      enabled: true, collect_ai_crawlers: true, collect_traffic: true,
    })
    setShowForm(true)
  }

  async function save() {
    const values = await form.validateFields()
    if (!values.collect_ai_crawlers && !values.collect_traffic) {
      message.error('至少启用一种识别类型')
      return
    }
    setSaving(true)
    try {
      await upsertCrawlerSource(editing?.id || null, { ...values, file_path: isEdge ? '' : values.file_path, site_host: isEdge ? values.site_host : '' })
      message.success('日志源已保存')
      setShowForm(false)
      await load()
      onSaved?.()
    } catch (error) {
      message.error((error as Error).message)
    } finally {
      setSaving(false)
    }
  }

  async function remove(source: SEOCrawlerSource) {
    try {
      await deleteCrawlerSource(source.id)
      message.success('日志源已删除')
      await load()
      onSaved?.()
    } catch (error) {
      message.error((error as Error).message)
    }
  }

  const columns: ColumnsType<SEOCrawlerSource> = [
    { title: 'ID', dataIndex: 'id', width: 65 },
    { title: '类型', dataIndex: 'source_type', width: 140, render: (value: string) => value === 'cloudflare_queue' ? 'Cloudflare Pages' : 'Nginx' },
    { title: '名称', dataIndex: 'source_name', width: 150 },
    { title: '日志路径 / 站点', width: 260, ellipsis: true, render: (_, row) => row.source_type === 'cloudflare_queue' ? row.site_host : row.file_path },
    { title: '间隔', dataIndex: 'interval_minutes', width: 76, align: 'right', render: (value: number, row) => row.source_type === 'cloudflare_queue' ? '边缘推送' : `${value} 分` },
    { title: '识别范围', width: 170, render: (_, row) => <Space size={[4, 4]} wrap>{row.collect_ai_crawlers && <Tag color="blue">搜索 / AI 爬虫</Tag>}{row.collect_traffic && <Tag color="purple">渠道归因</Tag>}</Space> },
    { title: '已读行', dataIndex: 'read_lines', width: 90, align: 'right', render: (value: number, row) => row.source_type === 'cloudflare_queue' ? '—' : value },
    { title: '爬虫命中', dataIndex: 'matched_lines', width: 90, align: 'right' },
    { title: '渠道命中', dataIndex: 'traffic_matched_lines', width: 90, align: 'right' },
    { title: '最近扫描 / 接收', dataIndex: 'last_scanned_at', width: 170, render: (value: number) => value ? new Date(value * 1000).toLocaleString() : '等待数据' },
    { title: '事件延迟', width: 110, render: (_, row) => row.source_type !== 'cloudflare_queue' || !row.last_event_at ? '—' : `${Math.max(0, Math.round((row.last_scanned_at - row.last_event_at) / 60))} 分` },
    {
      title: '状态', width: 100, render: (_, row) => !row.enabled
        ? <Tag>已停用</Tag>
        : row.last_error
          ? <Tooltip title={row.last_error}><Tag color="red">接入失败</Tag></Tooltip>
          : !row.last_scanned_at ? <Tag>等待数据</Tag>
          : row.source_type === 'cloudflare_queue' && Date.now() / 1000 - row.last_scanned_at > 1800
            ? <Tooltip title="超过 30 分钟未收到批次，请结合站点流量检查 Pages Worker 投递日志。"><Tag color="orange">暂无新数据</Tag></Tooltip>
            : <Tag color="green">正常</Tag>,
    },
    {
      title: '操作', fixed: 'right', width: 136, render: (_, row) => <Space size="small">
        <Button size="small" onClick={() => edit(row)}>编辑</Button>
        <Popconfirm title={`删除 ${row.source_name}？`} description="统计记录不会随数据源一起删除。" onConfirm={() => void remove(row)}>
          <Button size="small" danger>删除</Button>
        </Popconfirm>
      </Space>,
    },
  ]

  return <Modal
    open={open}
    width={1100}
    centered
    destroyOnClose
    onCancel={onClose}
    footer={null}
    title={<div><Typography.Title level={4} style={{ margin: 0 }}>访问日志源</Typography.Title><Typography.Text type="secondary">统一接入 Nginx 文件与 Cloudflare Pages，产出爬虫访问和渠道归因数据。</Typography.Text></div>}
  >
    {showForm ? <>
      <Button type="link" icon={<ArrowLeftOutlined />} style={{ paddingInline: 0, marginBottom: 12 }} onClick={() => setShowForm(false)}>返回数据源列表</Button>
      <Form form={form} layout="vertical">
        <Form.Item name="source_name" label={isEdge ? '接入标识（名称）' : '名称'} rules={[{ required: true, message: '请输入数据源名称' }]}><Input placeholder={isEdge ? 'cloudflare-cmclothes' : 'cmclothes.pages.dev'} /></Form.Item>
        <Form.Item name="source_type" label="日志类型" rules={[{ required: true }]}><Select disabled={!!editing} onChange={value => { if (value === 'cloudflare_queue' && !form.getFieldValue('source_name')) form.setFieldValue('source_name', 'cloudflare-cmclothes') }} options={[{ value: 'nginx_file', label: 'Nginx 文件' }, { value: 'cloudflare_queue', label: 'Cloudflare Pages' }]} /></Form.Item>
        {isEdge ? <>
          <Form.Item name="site_host" label="前台站点域名" rules={[{ required: true, message: '请输入前台域名' }]}><Input placeholder="cmclothes.pages.dev" /></Form.Item>
          <Alert style={{ marginBottom: 16 }} type="info" showIcon message="按固定标识接入" description={`默认 Worker 使用 cloudflare-cmclothes，接入标识填写相同值即可，无需填写数字 ID 或重新构建前台。保存后由后端匹配该日志源；请保持标识稳定。${sourceName && sourceName !== 'cloudflare-cmclothes' ? '当前标识与默认 Worker 不同，需在投递 Worker 中配置对应的 EDGE_LOG_SOURCE_NAME。' : ''} 后端与投递 Worker 需配置相同的 EDGE_LOG_TOKEN。最近接收时间用于检查采集状态。`} />
        </> : <>
        <Form.Item name="file_path" label="服务器日志文件路径" rules={[{ required: true, message: '请输入日志文件路径' }]}><Input placeholder="/var/log/nginx/access.log" /></Form.Item>
        <Form.Item name="interval_minutes" label="扫描间隔（分钟）" rules={[{ required: true }]}><InputNumber min={1} max={1440} style={{ width: '100%' }} /></Form.Item>
        </>}
        <Space size="large" wrap>
          <Form.Item name="collect_ai_crawlers" label="搜索 / AI 爬虫识别" valuePropName="checked"><Switch /></Form.Item>
          <Form.Item name="collect_traffic" label="渠道归因识别" valuePropName="checked"><Switch /></Form.Item>
          <Form.Item name="enabled" label="启用日志源" valuePropName="checked"><Switch /></Form.Item>
        </Space>
        <div><Button onClick={() => setShowForm(false)}>取消</Button> <Button type="primary" loading={saving} onClick={() => void save()}>保存</Button></div>
      </Form>
    </> : <>
      <div style={{ display: 'flex', justifyContent: 'flex-end', marginBottom: 16 }}><Space><Button loading={loading} onClick={() => void load()}>刷新状态</Button><Button type="primary" icon={<PlusOutlined />} onClick={() => edit()}>新增日志源</Button></Space></div>
      <Table rowKey="id" loading={loading} columns={columns} dataSource={sources} pagination={false} size="small" scroll={{ x: 1650 }} />
    </>}
  </Modal>
}
