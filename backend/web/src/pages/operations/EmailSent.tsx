import { DeleteOutlined, ReloadOutlined } from '@ant-design/icons'
import { Badge, Button, Card, Input, Popconfirm, Space, Table, Typography, message } from 'antd'
import { useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { batchDeleteEmailDrafts, listSentEmails, type EmailDraft } from '../../api/marketing'
import { emailListTime, emailSnippet } from './emailListUtils'

const deliveryBadge = (value?: EmailDraft['delivery_status']) => {
  const labels = { sending: '发送中', sent: '发送成功', failed: '发送失败', partial: '部分失败', unknown: '状态待核实' }
  return <Badge status={value === 'sent' ? 'success' : value === 'failed' || value === 'partial' ? 'error' : 'processing'} text={labels[value || 'unknown']} />
}

export default function EmailSentPage() {
  const nav = useNavigate(); const [rows, setRows] = useState<EmailDraft[]>([]); const [total, setTotal] = useState(0); const [selected, setSelected] = useState<number[]>([]); const [loading, setLoading] = useState(true); const [q, setQ] = useState('')
  async function load() { setLoading(true); try { const result = await listSentEmails({ size: 100, q }); setRows(result.list); setTotal(result.total) } catch (error) { message.error((error as Error).message) } finally { setLoading(false) } }
  useEffect(() => { void load() }, [q])
  useEffect(() => { if (!rows.some(row => row.delivery_status === 'sending')) return; const timer = window.setTimeout(() => void load(), 5000); return () => window.clearTimeout(timer) }, [rows])
  async function batchRemove() { try { await batchDeleteEmailDrafts(selected); setSelected([]); await load() } catch (error) { message.error((error as Error).message) } }
  return <Space direction="vertical" size="middle" style={{ width: '100%' }}><div className="content-editor-header"><div><Typography.Title level={4} style={{ margin: 0 }}>发件箱</Typography.Title><Typography.Text type="secondary">查看人工邮件的发送结果。</Typography.Text></div><Button icon={<ReloadOutlined />} loading={loading} onClick={load}>刷新</Button></div><Card className="email-list-card"><div className="email-list-toolbar"><Input.Search allowClear placeholder="搜索主题或收件人" onSearch={setQ} /><Space>{selected.length > 0 && <Popconfirm title={`将 ${selected.length} 封邮件移入垃圾箱？`} onConfirm={() => void batchRemove()}><Button danger icon={<DeleteOutlined />}>删除所选</Button></Popconfirm>}<Typography.Text type="secondary">共 {total} 封</Typography.Text></Space></div><Table className="email-list-table" rowKey="id" rowSelection={{ selectedRowKeys: selected, onChange: (keys) => setSelected(keys as number[]) }} loading={loading} showHeader={false} size="small" dataSource={rows} onRow={(row) => ({ onClick: () => nav(`/email/sent/${row.id}`) })} pagination={false} columns={[{ key: 'recipient', width: 220, render: (_, row) => <Typography.Text className="email-list-sender">{row.recipients.join(', ') || '未填写收件人'}</Typography.Text> }, { key: 'content', render: (_, row) => <div className="email-list-content"><Typography.Text className="email-list-subject">{row.subject || '无主题'}</Typography.Text><Typography.Text className="email-list-preview">{emailSnippet(row.body)}</Typography.Text></div> }, { key: 'status', width: 110, render: (_, row) => deliveryBadge(row.delivery_status) }, { key: 'time', width: 138, align: 'right', render: (_, row) => <Typography.Text type="secondary" className="email-list-time">{emailListTime(row.updated_at)}</Typography.Text> }]} /></Card></Space>
}
