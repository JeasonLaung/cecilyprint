import { ArrowLeftOutlined, DeleteOutlined, PaperClipOutlined, SaveOutlined, SendOutlined } from '@ant-design/icons'
import { Alert, Button, Card, Checkbox, Input, Select, Space, Spin, Typography, message } from 'antd'
import { useEffect, useRef, useState } from 'react'
import { useLocation, useNavigate, useParams } from 'react-router-dom'
import { createEmailDraft, getEmailDraft, sendEmailDraft, updateEmailDraft, type EmailDraftInput } from '../../api/marketing'
import { listEmailContacts, listRecentContacts, listSiteMailboxes, type EmailContact, type RecentContact, type SiteMailbox } from '../../api/siteMail'
import RichTextEditor from '../../components/RichTextEditor'
import FilePicker from '../../components/FilePicker'
import EmailRecipientTags, { type EmailRecipientTagsRef } from '../../components/EmailRecipientTags'

const parse = (value: string) => value.split(/[\s,;]+/).map(x => x.trim()).filter(Boolean)
const valid = (value: string) => parse(value).every(x => /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(x))
const rowStyle: React.CSSProperties = { display: 'flex', alignItems: 'center', gap: 12, padding: '10px 0', borderBottom: '1px solid var(--divider-subtle)' }
const labelStyle: React.CSSProperties = { width: 64, flexShrink: 0 }
const contactLabel = (contact: { name: string; email: string }) => <span className="email-contact-option-content">
  {contact.name && <span className="email-contact-option-name">{contact.name}</span>}
  <span className="email-contact-option-email">{contact.email}</span>
</span>

export default function EmailComposerPage() {
  const { id } = useParams(); const draftID = Number(id); const nav = useNavigate(); const location = useLocation()
  const [to,setTo]=useState(''); const [cc,setCc]=useState(''); const [bcc,setBcc]=useState(''); const [subject,setSubject]=useState(''); const [body,setBody]=useState('')
  const [attachments,setAttachments]=useState<string[]>([])
  const [mailboxID,setMailboxID]=useState<number>(); const [separate,setSeparate]=useState(false); const [showCc,setShowCc]=useState(false); const [showBcc,setShowBcc]=useState(false)
  const [mailboxes,setMailboxes]=useState<SiteMailbox[]>([]); const [contacts,setContacts]=useState<EmailContact[]>([]); const [recent,setRecent]=useState<RecentContact[]>([]); const [search,setSearch]=useState('')
  const [ready,setReady]=useState(false); const [locked,setLocked]=useState(false); const [saving,setSaving]=useState(false); const [sending,setSending]=useState(false); const [lastSavedAt,setLastSavedAt]=useState('')
  const saved = useRef(''); const saveBusy=useRef(false)
  const toRef = useRef<EmailRecipientTagsRef>(null); const ccRef = useRef<EmailRecipientTagsRef>(null); const bccRef = useRef<EmailRecipientTagsRef>(null)
  const values: EmailDraftInput = { recipients:parse(to), cc:parse(cc), bcc:parse(bcc), from_mailbox_id:mailboxID, send_separately:separate, subject, body, attachments }
  const signature=JSON.stringify(values)
  useEffect(() => { let active=true; Promise.all([listSiteMailboxes(),listEmailContacts(),listRecentContacts()]).then(([m,c,r])=>{if(!active)return;setMailboxes(m.list);setContacts(c.list);setRecent(r.list);if(!draftID&&m.list.length===1)setMailboxID(m.list[0].id)}).catch(e=>message.error((e as Error).message));return()=>{active=false} },[draftID])
  useEffect(() => { let active=true; if(!draftID){const query=new URLSearchParams(location.search);const preset=location.state as {recipients?:string;subject?:string;body?:string;attachments?:string[]}|null;setTo(query.get('to')||preset?.recipients||'');setSubject(query.get('subject')||preset?.subject||'');setBody(preset?.body||'');setAttachments(preset?.attachments||[]);setReady(true);return()=>{active=false}};getEmailDraft(draftID).then(d=>{if(!active)return;setTo(d.recipients.join(', '));setCc((d.cc||[]).join(', '));setBcc((d.bcc||[]).join(', '));setShowCc(!!d.cc?.length);setShowBcc(!!d.bcc?.length);setMailboxID(d.from_mailbox_id);setSeparate(!!d.send_separately);setSubject(d.subject);setBody(d.body);setAttachments(d.attachments||[]);setLocked(d.status!=='draft');setLastSavedAt(d.updated_at);saved.current=JSON.stringify({recipients:d.recipients,cc:d.cc||[],bcc:d.bcc||[],from_mailbox_id:d.from_mailbox_id,send_separately:!!d.send_separately,subject:d.subject,body:d.body,attachments:d.attachments||[]});setReady(true)}).catch(e=>{message.error((e as Error).message);nav('/email/drafts',{replace:true})});return()=>{active=false}},[draftID,location.search,location.state,nav])
  useEffect(()=>{if(!ready||locked||saveBusy.current||signature===saved.current||!valid(to)||!valid(cc)||!valid(bcc)||(!draftID&&!to&&!subject&&!body&&!attachments.length))return;const timer=window.setTimeout(()=>{saveBusy.current=true;setSaving(true);const request=draftID?updateEmailDraft(draftID,values,true):createEmailDraft(values,true);request.then(d=>{saved.current=signature;setLastSavedAt(d.updated_at);if(!draftID)nav(`/email/compose/${d.id}`,{replace:true})}).catch(e=>message.error((e as Error).message)).finally(()=>{saveBusy.current=false;setSaving(false)})},900);return()=>window.clearTimeout(timer)},[signature,ready,locked,draftID,nav])
  function committedValues(): EmailDraftInput | null {
    const recipients = toRef.current?.commit() ?? null
    const ccList = ccRef.current ? ccRef.current.commit() : parse(cc)
    const bccList = bccRef.current ? bccRef.current.commit() : parse(bcc)
    if (!recipients || !ccList || !bccList) return null
    return { ...values, recipients, cc: ccList, bcc: bccList }
  }
  async function saveDraft(){const payload=committedValues();if(!payload)return;setSaving(true);try{const d=draftID?await updateEmailDraft(draftID,payload):await createEmailDraft(payload);saved.current=JSON.stringify(payload);setLastSavedAt(d.updated_at);if(!draftID)nav(`/email/compose/${d.id}`,{replace:true});message.success('草稿已保存')}catch(e){message.error((e as Error).message)}finally{setSaving(false)}}
  async function send(){const payload=committedValues();if(!payload)return;if(!payload.recipients.length){message.error('请填写有效收件人');return}if(!mailboxID){message.error('请选择发件邮箱');return}setSending(true);try{const d=draftID?await updateEmailDraft(draftID,payload):await createEmailDraft(payload);await sendEmailDraft(d.id);message.success('邮件已开始发送');nav('/email/sent')}catch(e){message.error((e as Error).message)}finally{setSending(false)}}
  function addContact(email:string){setTo(prev=>[...parse(prev),email].filter((v,i,a)=>a.indexOf(v)===i).join(', '))}
  if(!ready)return <Spin size="large" style={{display:'block',margin:'80px auto'}}/>
  const filtered=<T extends {email:string;name:string}>(rows: T[])=>rows.filter(x=>`${x.name} ${x.email}`.toLowerCase().includes(search.toLowerCase()))
  return <Space direction="vertical" size="middle" style={{width:'100%'}}>
    <div className="content-editor-header"><Space><Button icon={<ArrowLeftOutlined/>} onClick={()=>nav('/email/drafts')}>返回草稿箱</Button><div><Typography.Title level={4} style={{margin:0}}>发邮件</Typography.Title><Typography.Text type="secondary">编辑内容会自动保存为草稿。</Typography.Text></div></Space><Space wrap>{lastSavedAt&&<Typography.Text type="secondary">更新时间：{new Date(lastSavedAt).toLocaleString('zh-CN')}</Typography.Text>}<Button icon={<SaveOutlined/>} loading={saving} disabled={locked} onClick={saveDraft}>保存草稿</Button><Button type="primary" icon={<SendOutlined/>} loading={sending} disabled={locked} onClick={send}>发送邮件</Button></Space></div>
    {locked&&<Alert type="info" showIcon message="该邮件已发送，内容已锁定"/>}
    <div className="email-compose-layout"><Card className="email-compose-main">
      <div style={rowStyle}><Typography.Text strong style={labelStyle}>收件人</Typography.Text><EmailRecipientTags ref={toRef} value={to} onChange={setTo} label="收件人" placeholder="输入邮箱后按回车" disabled={locked}/><Space size={4}><Button type="link" size="small" onClick={()=>setShowCc(true)}>抄送</Button><Button type="link" size="small" onClick={()=>setShowBcc(true)}>密送</Button></Space></div>
      <div style={rowStyle}><Typography.Text strong style={labelStyle}>发件人</Typography.Text><Select disabled={locked} value={mailboxID} onChange={setMailboxID} placeholder="选择本站邮箱" style={{flex:1}} options={mailboxes.filter(x=>x.enabled).map(x=>({value:x.id,label:`${x.from_name||x.name} <${x.email}>`}))}/></div>
      {showCc&&<div style={rowStyle}><Typography.Text strong style={labelStyle}>抄送</Typography.Text><EmailRecipientTags ref={ccRef} value={cc} onChange={setCc} label="抄送" placeholder="输入抄送邮箱" disabled={locked}/></div>}
      {showBcc&&<div style={rowStyle}><Typography.Text strong style={labelStyle}>密送</Typography.Text><EmailRecipientTags ref={bccRef} value={bcc} onChange={setBcc} label="密送" placeholder="输入密送邮箱" disabled={locked}/></div>}
      <div style={rowStyle}><Typography.Text strong style={labelStyle}>主题</Typography.Text><Input variant="borderless" disabled={locked} aria-label="主题" value={subject} onChange={e=>setSubject(e.target.value)} placeholder="邮件主题"/></div>
      <div style={{padding:'12px 0'}}><Checkbox disabled={locked} checked={separate} onChange={e=>setSeparate(e.target.checked)}>分别发送给每位收件人</Checkbox></div>
      <RichTextEditor disabled={locked} value={body} onChange={setBody} minHeight={460}/>
      <div className="email-compose-attachments">
        <Space wrap><Typography.Text strong><PaperClipOutlined /> 附件</Typography.Text>{!locked&&<FilePicker multiple buttonOnly buttonText="上传或选择附件" maxCount={10} maxSize={10} value={attachments} onChange={setAttachments}/>}</Space>
        {!locked&&<Typography.Text type="secondary" style={{display:'block',marginTop:4}}>最多 10 个文件，每个不超过 10 MB，合计不超过 20 MB。</Typography.Text>}
        {attachments.length > 0 && <div className="email-compose-attachment-list">{attachments.map(uri => <Space key={uri} size={4}><PaperClipOutlined /><Typography.Text>{uri.split('/').pop()||uri}</Typography.Text>{!locked&&<Button type="text" size="small" danger icon={<DeleteOutlined/>} aria-label="移除附件" onClick={()=>setAttachments(previous=>previous.filter(item=>item!==uri))}/>}</Space>)}</div>}
      </div>
    </Card><Card className="email-compose-contacts" title="通讯录" extra={<Button type="link" onClick={()=>nav('/email/contacts')}>管理</Button>}><Input.Search value={search} onChange={e=>setSearch(e.target.value)} placeholder="搜索联系人"/><Typography.Title level={5}>最近通讯</Typography.Title>{filtered(recent.map(x=>({...x,name:x.name||contacts.find(c=>c.email===x.email)?.name||''}))).map(x=><Button key={x.email} type="text" block className="email-contact-option" onClick={()=>addContact(x.email)} title={x.email}>{contactLabel(x)}</Button>)}<Typography.Title level={5}>通讯录</Typography.Title>{filtered(contacts).map(x=><Button key={x.email} type="text" block className="email-contact-option" onClick={()=>addContact(x.email)} title={x.email}>{contactLabel(x)}</Button>)}</Card></div>
  </Space>
}
