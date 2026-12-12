import { useEffect, useState } from 'react'
import { App, Button, Form, Input, Modal, Tabs } from 'antd'
import { changePassword, updateProfile, type Profile } from '../api/auth'

interface Props {
  open: boolean
  profile: Profile
  onClose: () => void
  onProfileSaved: (profile: Profile) => void
}

interface PasswordValues {
  currentPassword: string
  newPassword: string
  confirmPassword: string
}

export default function AccountSettingsModal({ open, profile, onClose, onProfileSaved }: Props) {
  const { message } = App.useApp()
  const [profileForm] = Form.useForm<{ nickname: string }>()
  const [passwordForm] = Form.useForm<PasswordValues>()
  const [savingProfile, setSavingProfile] = useState(false)
  const [savingPassword, setSavingPassword] = useState(false)

  useEffect(() => {
    if (!open) return
    profileForm.setFieldsValue({ nickname: profile.nickname || '' })
    passwordForm.resetFields()
  }, [open, passwordForm, profile.nickname, profileForm])

  async function saveProfile(values: { nickname: string }) {
    setSavingProfile(true)
    try {
      const result = await updateProfile(values.nickname || '')
      onProfileSaved({ ...profile, nickname: result.nickname })
      message.success('昵称已保存')
      onClose()
    } catch (error) {
      message.error((error as Error).message)
    } finally {
      setSavingProfile(false)
    }
  }

  async function savePassword(values: PasswordValues) {
    setSavingPassword(true)
    try {
      await changePassword(values.currentPassword, values.newPassword)
      passwordForm.resetFields()
      message.success('密码已修改')
    } catch (error) {
      message.error((error as Error).message)
    } finally {
      setSavingPassword(false)
    }
  }

  return <Modal title="账户设置" open={open} footer={null} width={520} onCancel={onClose}>
    <Tabs items={[
      {
        key: 'profile',
        label: '个人资料',
        children: <Form form={profileForm} layout="vertical" onFinish={saveProfile}>
          <Form.Item label="用户名"><Input value={profile.username} disabled /></Form.Item>
          <Form.Item name="nickname" label="昵称" rules={[{ max: 64, message: '昵称最多 64 个字符' }]}>
            <Input placeholder={profile.username} />
          </Form.Item>
          <Button type="primary" htmlType="submit" loading={savingProfile}>保存昵称</Button>
        </Form>,
      },
      {
        key: 'password',
        label: '修改密码',
        children: <Form form={passwordForm} layout="vertical" onFinish={savePassword}>
          <Form.Item name="currentPassword" label="当前密码" rules={[{ required: true, message: '请输入当前密码' }]}>
            <Input.Password autoComplete="current-password" />
          </Form.Item>
          <Form.Item name="newPassword" label="新密码" rules={[{ required: true, message: '请输入新密码' }, { min: 8, message: '密码至少 8 位' }]}>
            <Input.Password autoComplete="new-password" />
          </Form.Item>
          <Form.Item name="confirmPassword" label="确认新密码" dependencies={['newPassword']} rules={[
            { required: true, message: '请再次输入新密码' },
            ({ getFieldValue }) => ({ validator: (_, value) => !value || getFieldValue('newPassword') === value ? Promise.resolve() : Promise.reject(new Error('两次输入的密码不一致')) }),
          ]}>
            <Input.Password autoComplete="new-password" />
          </Form.Item>
          <Button type="primary" htmlType="submit" loading={savingPassword}>修改密码</Button>
        </Form>,
      },
    ]} />
  </Modal>
}
