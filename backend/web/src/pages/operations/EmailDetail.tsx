import { ArrowLeftOutlined, DeleteOutlined, DownloadOutlined, EditOutlined, ForwardOutlined, MailOutlined, PaperClipOutlined, RollbackOutlined } from '@ant-design/icons'
import { Avatar, Button, Card, Popconfirm, Space, Spin, Typography, message } from 'antd'
import { useEffect, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { deleteEmailInboxMessage, downloadEmailInboxAttachment, getEmailInboxMessage, type EmailInboxMessage } from '../../api/emailInbox'
import { emailListTime } from './emailListUtils'
import { prefixedSubject, quotedEmailBody } from './emailReplyQuote'
import EmailAddressPopover from './EmailAddressPopover'

export default function EmailDetailPage() {
  const { id } = useParams(); const nav = useNavigate(); const [email, setEmail] = useState<EmailInboxMessage>(); const [loading, setLoading] = useState(true)
  useEffect(() => { let active = true; void getEmailInboxMessage(Number(id)).then((result) => { if (active) setEmail(result) }).catch((error) => { message.error((error as Error).message); nav('/email/inbox', { replace: true }) }).finally(() => { if (active) setLoading(false) }); return () => { active = false } }, [id, nav])
  function compose(action: 'reply' | 'forward' | 'edit') {
    if (!email) return
    const quotedBody = quotedEmailBody({ fromName: email.from_name, fromEmail: email.from_email, to: email.to_email, date: email.received_at, subject: email.subject, html: email.html_body, text: email.text_body })
    nav('/email/compose', { state: {
      recipients: action === 'reply' ? email.from_email : '',
      subject: action === 'edit' ? email.subject : prefixedSubject(email.subject, action === 'reply' ? 'Re' : 'Fwd'),
      body: action === 'edit' ? email.html_body || email.text_body : quotedBody,
    } })
  }
  async function remove() { if (!email) return; try { await deleteEmailInboxMessage(email.id); nav('/email/inbox') } catch (error) { message.error((error as Error).message) } }
  if (loading) return <Spin size="large" style={{ display: 'block', margin: '80px auto' }} />
  if (!email) return null
  return <Card className="email-detail-card"><div className="email-detail-toolbar"><Space wrap><Button icon={<ArrowLeftOutlined />} onClick={() => nav('/email/inbox')}>返回</Button><Button icon={<RollbackOutlined />} type="primary" onClick={() => compose('reply')}>回复</Button><Button icon={<ForwardOutlined />} onClick={() => compose('forward')}>转发</Button><Button icon={<EditOutlined />} onClick={() => compose('edit')}>再次编辑</Button><Popconfirm title="将这封邮件移入垃圾箱？" onConfirm={() => void remove()}><Button danger icon={<DeleteOutlined />}>删除</Button></Popconfirm></Space><Typography.Text type="secondary">收件时间：{emailListTime(email.received_at)}</Typography.Text></div><div className="email-detail-heading"><Typography.Title level={3}>{email.subject || '无主题'}</Typography.Title><div className="email-detail-people"><Avatar icon={<MailOutlined />} /><div><Typography.Text strong>{email.from_name || email.from_email}</Typography.Text><div><EmailAddressPopover email={email.from_email} suggestedName={email.from_name} /></div><div className="email-detail-recipient">收件人：<EmailAddressPopover email={email.to_email} /></div></div></div></div><div className="email-detail-body">{email.html_body ? <div dangerouslySetInnerHTML={{ __html: email.html_body }} /> : <Typography.Paragraph style={{ whiteSpace: 'pre-wrap' }}>{email.text_body || '此邮件没有正文内容。'}</Typography.Paragraph>}</div>{!!email.attachments?.length && <div className="email-compose-attachments"><Typography.Text strong><PaperClipOutlined /> 附件（{email.attachments.length}）</Typography.Text><div className="email-compose-attachment-list">{email.attachments.map(attachment => <Button key={attachment.index} icon={<DownloadOutlined />} onClick={() => void downloadEmailInboxAttachment(email.id, attachment).catch(error => message.error((error as Error).message))}>{attachment.name} · {(attachment.size / 1024).toFixed(1)} KB</Button>)}</div></div>}</Card>
}
