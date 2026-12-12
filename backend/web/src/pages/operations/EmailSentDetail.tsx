import { ArrowLeftOutlined, DeleteOutlined, EditOutlined, ForwardOutlined, MailOutlined, PaperClipOutlined, RollbackOutlined } from '@ant-design/icons'
import { Avatar, Badge, Button, Card, Popconfirm, Space, Spin, Typography, message } from 'antd'
import { useEffect, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { deleteEmailDraft, getEmailDraft, type EmailDraft } from '../../api/marketing'
import { emailListTime } from './emailListUtils'
import { prefixedSubject, quotedEmailBody } from './emailReplyQuote'
import EmailAddressPopover from './EmailAddressPopover'
import { adminFilePreviewURL } from '../../lib/fileUrl'

export default function EmailSentDetailPage() {
  const { id } = useParams(); const nav = useNavigate(); const [email, setEmail] = useState<EmailDraft>(); const [loading, setLoading] = useState(true)
  useEffect(() => { let active = true; void getEmailDraft(Number(id)).then((result) => { if (active) setEmail(result) }).catch((error) => { message.error((error as Error).message); nav('/email/sent', { replace: true }) }).finally(() => { if (active) setLoading(false) }); return () => { active = false } }, [id, nav])
  function compose(action: 'reply' | 'forward' | 'edit') {
    if (!email) return
    const quotedBody = quotedEmailBody({ fromName: email.from_name || 'Starpleats', fromEmail: email.from_email, to: email.recipients.join(', '), date: email.sent_at || email.updated_at, subject: email.subject, html: email.body })
    nav('/email/compose', { state: {
      recipients: action === 'forward' ? '' : email.recipients.join(', '),
      subject: action === 'edit' ? email.subject : prefixedSubject(email.subject, action === 'reply' ? 'Re' : 'Fwd'),
      body: action === 'edit' ? email.body : quotedBody,
      attachments: action === 'reply' ? [] : email.attachments,
    } })
  }
  async function remove() { if (!email) return; try { await deleteEmailDraft(email.id); nav('/email/sent') } catch (error) { message.error((error as Error).message) } }
  if (loading) return <Spin size="large" style={{ display: 'block', margin: '80px auto' }} />
  if (!email) return null
  return <Card className="email-detail-card"><div className="email-detail-toolbar"><Space wrap><Button icon={<ArrowLeftOutlined />} onClick={() => nav('/email/sent')}>返回</Button><Button icon={<RollbackOutlined />} type="primary" onClick={() => compose('reply')}>回复</Button><Button icon={<ForwardOutlined />} onClick={() => compose('forward')}>转发</Button><Button icon={<EditOutlined />} onClick={() => compose('edit')}>再次编辑</Button><Popconfirm title="将这封邮件移入垃圾箱？" onConfirm={() => void remove()}><Button danger icon={<DeleteOutlined />}>删除</Button></Popconfirm></Space><Typography.Text type="secondary">提交时间：{emailListTime(email.sent_at || email.updated_at)}</Typography.Text></div><div className="email-detail-heading"><Space size="middle"><Typography.Title level={3}>{email.subject || '无主题'}</Typography.Title><Badge status={email.delivery_status === 'sent' ? 'success' : email.delivery_status === 'failed' || email.delivery_status === 'partial' ? 'error' : 'processing'} text={{sent:'发送成功',failed:'发送失败',partial:'部分失败',sending:'发送中',unknown:'状态待核实'}[email.delivery_status || 'unknown']} /></Space><div className="email-detail-people"><Avatar icon={<MailOutlined />} /><div><Typography.Text strong>邮件发送</Typography.Text>{email.from_email && <div className="email-detail-recipient">发件人：<EmailAddressPopover email={email.from_email} suggestedName={email.from_name} /></div>}<div className="email-detail-recipient">收件人：{email.recipients.length ? email.recipients.map((address) => <EmailAddressPopover key={`to-${address}`} email={address} />) : '未填写收件人'}</div>{!!email.cc?.length && <div className="email-detail-recipient">抄送：{email.cc.map((address) => <EmailAddressPopover key={`cc-${address}`} email={address} />)}</div>}{!!email.bcc?.length && <div className="email-detail-recipient">密送：{email.bcc.map((address) => <EmailAddressPopover key={`bcc-${address}`} email={address} />)}</div>}</div></div></div><div className="email-detail-body" dangerouslySetInnerHTML={{ __html: email.body || '此邮件没有正文内容。' }} />{!!email.attachments?.length && <div className="email-compose-attachments"><Typography.Text strong><PaperClipOutlined /> 附件</Typography.Text><div className="email-compose-attachment-list">{email.attachments.map(uri => <a key={uri} href={adminFilePreviewURL(uri)} target="_blank" rel="noreferrer"><PaperClipOutlined /> {uri.split('/').pop()}</a>)}</div></div>}</Card>
}
