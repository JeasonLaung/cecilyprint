import { useEffect, useRef, useState } from 'react'
import { InputNumber, Space, Switch, message } from 'antd'

export function ListStatusSwitch({ status, onSave, activeLabel = '上架', inactiveLabel = '下架' }: {
  status: string
  onSave: (status: string) => Promise<void>
  activeLabel?: string
  inactiveLabel?: string
}) {
  const [saving, setSaving] = useState(false)
  const label = status === 'active' ? activeLabel : status === 'draft' ? '草稿' : inactiveLabel
  return <Space size={6}>
    <Switch size="small" checked={status === 'active'} loading={saving} onChange={async checked => {
      setSaving(true)
      try { await onSave(checked ? 'active' : 'disabled') }
      catch (error) { message.error((error as Error).message) }
      finally { setSaving(false) }
    }} />
    <span>{label}</span>
  </Space>
}

export function ListSortInput({ value, onSave }: { value: number; onSave: (value: number) => Promise<void> }) {
  const [draft, setDraft] = useState<number | null>(value)
  const draftRef = useRef<number | null>(value)
  const [saving, setSaving] = useState(false)
  useEffect(() => { setDraft(value); draftRef.current = value }, [value])
  const commit = async () => {
    const next = draftRef.current
    if (saving || next == null || next === value) return
    setSaving(true)
    try { await onSave(next) }
    catch (error) { setDraft(value); draftRef.current = value; message.error((error as Error).message) }
    finally { setSaving(false) }
  }
  return <InputNumber size="small" value={draft} disabled={saving} style={{ width: 88 }}
    onChange={next => { setDraft(next); draftRef.current = next }}
    onBlur={() => void commit()} onPressEnter={event => event.currentTarget.blur()} />
}
