import { CloseOutlined } from '@ant-design/icons'
import { Button, Input, Tag, message } from 'antd'
import type { InputRef } from 'antd'
import { forwardRef, useEffect, useImperativeHandle, useRef, useState } from 'react'

export interface EmailRecipientTagsRef {
  commit: () => string[] | null
}

interface Props {
  value: string
  onChange: (value: string) => void
  label: string
  placeholder: string
  disabled?: boolean
}

const split = (value: string) => value.split(/[\s,;]+/).map(item => item.trim()).filter(Boolean)
const isEmail = (value: string) => /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(value)
const unique = (values: string[]) => values.filter((value, index) => values.findIndex(item => item.toLowerCase() === value.toLowerCase()) === index)

const EmailRecipientTags = forwardRef<EmailRecipientTagsRef, Props>(function EmailRecipientTags({ value, onChange, label, placeholder, disabled }, ref) {
  const recipients = split(value)
  const [draft, setDraft] = useState('')
  const [editing, setEditing] = useState<number | null>(null)
  const [editValue, setEditValue] = useState('')
  const addRef = useRef<InputRef>(null)
  const editRef = useRef<InputRef>(null)

  useEffect(() => { if (editing !== null) editRef.current?.focus({ cursor: 'all' }) }, [editing])

  function update(next: string[]) {
    const result = unique(next)
    onChange(result.join(', '))
    return result
  }

  function commit(): string[] | null {
    let next = recipients
    if (editing !== null) {
      const replacement = editValue.trim()
      if (replacement && !isEmail(replacement)) { message.warning('请输入有效的邮箱地址'); editRef.current?.focus(); return null }
      next = [...next]
      next.splice(editing, 1, ...(replacement ? [replacement] : []))
      setEditing(null)
      setEditValue('')
    }
    const additions = split(draft)
    if (additions.some(item => !isEmail(item))) { message.warning('请输入有效的邮箱地址'); addRef.current?.focus(); return null }
    setDraft('')
    return update([...next, ...additions])
  }

  useImperativeHandle(ref, () => ({ commit }))

  function commitEdit() {
    if (editing === null) return
    const replacement = editValue.trim()
    if (replacement && !isEmail(replacement)) { message.warning('请输入有效的邮箱地址'); editRef.current?.focus(); return }
    const next = [...recipients]
    next.splice(editing, 1, ...(replacement ? [replacement] : []))
    update(next)
    setEditing(null)
    setEditValue('')
  }

  function commitDraft(value = draft) {
    const additions = split(value)
    if (!additions.length) { setDraft(''); return }
    if (additions.some(item => !isEmail(item))) { message.warning('请输入有效的邮箱地址'); addRef.current?.focus(); return }
    update([...recipients, ...additions])
    setDraft('')
  }

  return <div className="email-recipient-tags" aria-label={label} onClick={() => !disabled && addRef.current?.focus()}>
    {recipients.map((address, index) => editing === index && !disabled
      ? <Input key={`${address}-${index}`} ref={editRef} className="email-recipient-edit" value={editValue} aria-label={`编辑${label} ${address}`}
          onChange={event => setEditValue(event.target.value)} onBlur={commitEdit} onClick={event => event.stopPropagation()}
          onKeyDown={event => { if (event.key === 'Enter') { event.preventDefault(); commitEdit() } if (event.key === 'Escape') { setEditing(null); setEditValue('') } }} />
      : <Tag key={`${address}-${index}`} className="email-recipient-tag">
          <button type="button" className="email-recipient-tag-label" disabled={disabled} title={`编辑 ${address}`} onClick={event => { event.stopPropagation(); setEditing(index); setEditValue(address) }}>{address}</button>
          {!disabled && <Button type="text" size="small" className="email-recipient-tag-remove" icon={<CloseOutlined />} aria-label={`删除 ${address}`} onClick={event => { event.stopPropagation(); update(recipients.filter((_, itemIndex) => itemIndex !== index)) }} />}
        </Tag>)}
    {!disabled && <Input ref={addRef} variant="borderless" className="email-recipient-add" value={draft} aria-label={label} placeholder={recipients.length ? '' : placeholder}
      onChange={event => { const next = event.target.value; if (/[\s,;]$/.test(next)) commitDraft(next); else setDraft(next) }}
      onBlur={() => { if (draft.trim()) commitDraft() }}
      onKeyDown={event => { if (event.key === 'Enter' || event.key === ',' || event.key === ';') { event.preventDefault(); commitDraft() } if (event.key === 'Backspace' && !draft && recipients.length) update(recipients.slice(0, -1)) }} />}
  </div>
})

export default EmailRecipientTags
