import { ArrowLeftOutlined, CheckOutlined, ReloadOutlined, UndoOutlined } from '@ant-design/icons'
import { Alert, Button, Card, Descriptions, Input, Image, Modal, Space, Spin, Tag, Typography, message } from 'antd'
import { useEffect, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { getInquiry, updateInquiryStatus, type Inquiry } from '../../api/inquiries'

const date = (value?: string) => value ? new Date(value).toLocaleString('en-GB') : '—'
const inquiryTypeMeta: Record<string, { label: string; color: string }> = {
  wholesale: { label: '批发采购', color: 'blue' },
  cooperation: { label: '长期合作', color: 'purple' },
  other: { label: '其他', color: 'default' },
}
export default function InquiryDetailPage() {
  const id = Number(useParams<{ id: string }>().id)
  const validId = Number.isInteger(id) && id > 0
  const [row, setRow] = useState<Inquiry>()
  const [loading, setLoading] = useState(validId)
  const [nextStatus, setNextStatus] = useState<Inquiry['status']>()
  const [note, setNote] = useState('')

  async function load() {
    if (!validId) {
      setLoading(false)
      return
    }
    setLoading(true)
    try {
      setRow(await getInquiry(id))
    } catch (error) {
      message.error((error as Error).message)
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    if (!validId) return
    let active = true
    getInquiry(id)
      .then((result) => { if (active) setRow(result) })
      .catch((error) => { if (active) message.error((error as Error).message) })
      .finally(() => { if (active) setLoading(false) })
    return () => { active = false }
  }, [id, validId])

  async function saveStatus() {
    if (!nextStatus) return
    try {
      await updateInquiryStatus(id, nextStatus, note)
      setNextStatus(undefined)
      setNote('')
      await load()
    } catch (error) {
      message.error((error as Error).message)
    }
  }

  if (loading && !row) return <div style={{ minHeight: 240, display: 'grid', placeItems: 'center' }}><Spin /></div>
  if (!row) return <Alert type="error" showIcon message="询盘不存在或已被删除" action={<Link to="/operations/inquiries">返回询盘列表</Link>} />

  const typeMeta = inquiryTypeMeta[row.inquiry_type] || inquiryTypeMeta.other
  const typeTag = <Tag color={typeMeta.color}>{typeMeta.label}</Tag>
  const statusTag = row.status === 'processed' ? <Tag color="success">已处理</Tag> : <Tag color="processing">待处理</Tag>
  const sourceLocation = row.source_location || '—'

  return <Space direction="vertical" size="middle" style={{ width: '100%' }}>
    <div className="content-editor-header">
      <div>
        <Space><Link to="/operations/inquiries"><Button type="text" icon={<ArrowLeftOutlined />} aria-label="返回询盘列表" /></Link><Typography.Title level={4} style={{ margin: 0 }}>询盘 #{row.id}</Typography.Title>{typeTag}{statusTag}</Space>
        <Typography.Text type="secondary">查看联系人提交的信息与内部处理记录。</Typography.Text>
      </div>
      <Space wrap>
        <Button icon={<ReloadOutlined />} loading={loading} onClick={load}>刷新</Button>
        {row.status === 'processed'
          ? <Button icon={<UndoOutlined />} onClick={() => setNextStatus('pending')}>设为待处理</Button>
          : <Button type="primary" icon={<CheckOutlined />} onClick={() => setNextStatus('processed')}>标记处理</Button>}
      </Space>
    </div>

    <Card>
      <Descriptions bordered column={{ xs: 1, sm: 2 }} items={[
        { key: 'created_at', label: '提交时间', children: date(row.created_at) },
        { key: 'inquiry_type', label: '询盘类型', children: typeTag },
        { key: 'name', label: '联系人', children: row.name || '—' },
        { key: 'locale', label: '提交语言', children: row.locale ? row.locale.toUpperCase() : '—' },
        { key: 'whatsapp', label: 'WhatsApp', children: row.whatsapp || '—' },
        { key: 'phone', label: '手机', children: row.phone || '—' },
        { key: 'email', label: '邮箱', span: 2, children: row.email ? <a href={`mailto:${row.email}`}>{row.email}</a> : '—' },
        { key: 'source_ip', label: '来源 IP', children: row.source_ip || '—' },
        { key: 'source_location', label: 'IP 来源', children: sourceLocation },
        { key: 'status', label: '处理状态', children: statusTag },
        { key: 'operator', label: '最近操作人', children: row.operator || '—' },
        { key: 'processed_at', label: '最近操作时间', children: date(row.processed_at) },
        { key: 'note', label: '处理备注', span: 2, children: <Typography.Paragraph style={{ whiteSpace: 'pre-wrap', marginBottom: 0 }}>{row.note || '—'}</Typography.Paragraph> },
      ]} />
    </Card>

    <Card title="询盘内容">
      <Typography.Paragraph style={{ whiteSpace: 'pre-wrap', marginBottom: 0 }}>{row.message}</Typography.Paragraph>
    </Card>

    {!!row.attachments?.length&&<Card title="参考图片"><Image.PreviewGroup><Space wrap>{row.attachments.map(file=><Image key={file.id} width={120} height={120} style={{objectFit:'contain'}} src={file.url.startsWith('local://')?`/static/files/${file.url.slice(8)}`:file.url} alt={file.name}/>)}</Space></Image.PreviewGroup></Card>}
    <Modal title={nextStatus === 'processed' ? '标记为已处理' : '重新设为待处理'} open={!!nextStatus} okText="确认保存" cancelText="取消" onOk={saveStatus} onCancel={() => setNextStatus(undefined)}>
      <Typography.Paragraph type="secondary">可填写本次操作的跟进备注，操作人和时间会自动记录。</Typography.Paragraph>
      <Input.TextArea value={note} onChange={(event) => setNote(event.target.value)} maxLength={2000} showCount rows={5} placeholder="例如：已发送库存表，等待客户确认数量。" />
    </Modal>
  </Space>
}
