import { Button, Form, Input, Popover, Space, Spin, Typography, message } from 'antd'
import { useState } from 'react'
import { listEmailContacts, saveEmailContact, type EmailContact } from '../../api/siteMail'

interface Props { email: string; suggestedName?: string }

export default function EmailAddressPopover({ email, suggestedName = '' }: Props) {
  const [open, setOpen] = useState(false)
  const [loading, setLoading] = useState(false)
  const [saving, setSaving] = useState(false)
  const [contact, setContact] = useState<EmailContact>()
  const [form] = Form.useForm<{ name: string; notes: string }>()

  async function show() {
    setOpen(true)
    setLoading(true)
    try {
      const result = await listEmailContacts(email)
      const existing = result.list.find((item) => item.email.toLowerCase() === email.toLowerCase())
      setContact(existing)
      form.setFieldsValue({ name: existing?.name || suggestedName, notes: existing?.notes || '' })
    } catch (error) {
      message.error((error as Error).message)
    } finally {
      setLoading(false)
    }
  }

  async function save() {
    const values = await form.validateFields()
    setSaving(true)
    try {
      const saved = await saveEmailContact({ id: contact?.id, email, ...values })
      setContact(saved)
      message.success(contact ? '联系人已更新' : '已添加到通讯录')
      setOpen(false)
    } catch (error) {
      message.error((error as Error).message)
    } finally {
      setSaving(false)
    }
  }

  return <Popover
    trigger="click"
    open={open}
    onOpenChange={(next) => { if (next) void show(); else setOpen(false) }}
    content={loading ? <Spin size="small" /> : <div className="email-address-popover">
      <Typography.Text strong>{contact ? '编辑联系人' : '添加到通讯录'}</Typography.Text>
      <Typography.Text type="secondary" className="email-address-popover-address">{email}</Typography.Text>
      <Form form={form} layout="vertical" onFinish={save}>
        <Form.Item name="name" label="姓名"><Input maxLength={255} placeholder="联系人姓名" /></Form.Item>
        <Form.Item name="notes" label="备注"><Input.TextArea rows={3} placeholder="公司、需求或沟通记录" /></Form.Item>
        <Space><Button type="primary" htmlType="submit" loading={saving}>{contact ? '保存修改' : '添加联系人'}</Button><Button onClick={() => setOpen(false)}>取消</Button></Space>
      </Form>
    </div>}
  >
    <Button type="link" className="email-address-trigger">{email}</Button>
  </Popover>
}
