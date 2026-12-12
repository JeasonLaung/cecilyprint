import { SafetyOutlined, SaveOutlined } from '@ant-design/icons'
import { Alert, Button, Card, Form, Grid, Input, InputNumber, Radio, Space, Tabs, Typography, message } from 'antd'
import { useEffect, useState } from 'react'
import { getSecuritySettings, updateSecuritySettings, type SecuritySettings } from '../../api/system'

export default function SecuritySettingsPage() {
  const [form] = Form.useForm<SecuritySettings>()
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [configured, setConfigured] = useState({ v2: false, v3: false })
  const screens = Grid.useBreakpoint()
  const mode = Form.useWatch('mode', form)

  useEffect(() => {
    getSecuritySettings()
      .then((settings) => { form.setFieldsValue(settings); setConfigured({ v2: settings.v2_secret_configured, v3: settings.v3_secret_configured }) })
      .catch((error) => message.error((error as Error).message))
      .finally(() => setLoading(false))
  }, [form])

  async function save() {
    const values = await form.validateFields()
    setSaving(true)
    try {
      const saved = await updateSecuritySettings(values)
      form.setFieldsValue({ ...saved, v2_secret_key: '', v3_secret_key: '' })
      setConfigured({ v2: saved.v2_secret_configured, v3: saved.v3_secret_configured })
      message.success('表单验证设置已保存并立即生效')
    } catch (error) {
      message.error((error as Error).message)
    } finally {
      setSaving(false)
    }
  }

  return <Space direction="vertical" size="middle" style={{ width: '100%' }}>
    <div className="content-editor-header">
      <div>
        <Space><SafetyOutlined style={{ color: '#1677ff', fontSize: 22 }} /><Typography.Title level={4} style={{ margin: 0 }}>安全设置</Typography.Title></Space>
        <Typography.Text type="secondary">管理无需登录即可提交的表单验证。</Typography.Text>
      </div>
      <Button type="primary" icon={<SaveOutlined />} loading={saving} onClick={save}>保存设置</Button>
    </div>
    <Card loading={loading}>
      <Tabs tabPosition={screens.md ? 'left' : 'top'} items={[{
        key: 'form-captcha',
        label: '表单防机器人',
        children: <Space direction="vertical" size="middle" style={{ width: '100%' }}>
          <Form form={form} initialValues={{ mode: 'off', v3_threshold: 0.5 }} layout="vertical" style={{ maxWidth: 720 }}>
            <Typography.Title level={5}>验证方式</Typography.Title>
            <Form.Item name="mode"><Radio.Group optionType="button" buttonStyle="solid" options={[
              { label: '关闭', value: 'off' }, { label: '图片验证码', value: 'image' }, { label: 'reCAPTCHA v2', value: 'recaptcha_v2' }, { label: 'reCAPTCHA v3', value: 'recaptcha_v3' },
            ]} /></Form.Item>
            {mode === 'image' && <Alert showIcon type="info" message="访客输入 6 位数字；验证码 2 分钟有效，成功后立即失效，可刷新或播放语音。" style={{ marginBottom: 16 }} />}
            {(mode === 'recaptcha_v2' || mode === 'recaptcha_v3') && <Alert showIcon type="info" message="请在 Google reCAPTCHA 控制台为站点域名创建对应版本的密钥。Secret Key 仅在服务器端使用。" style={{ marginBottom: 16 }} />}
            <Typography.Title level={5}>reCAPTCHA v2 配置</Typography.Title>
            <Form.Item name="v2_site_key" label="Site Key" rules={[{ required: mode === 'recaptcha_v2', message: '请输入 v2 Site Key' }]}><Input autoComplete="off" /></Form.Item>
            <Form.Item name="v2_secret_key" label="Secret Key" extra={configured.v2 ? '已配置；留空保留原密钥。' : '未配置；启用 v2 前必须填写。'}><Input.Password autoComplete="new-password" /></Form.Item>
            <Typography.Title level={5}>reCAPTCHA v3 配置</Typography.Title>
            <Form.Item name="v3_site_key" label="Site Key" rules={[{ required: mode === 'recaptcha_v3', message: '请输入 v3 Site Key' }]}><Input autoComplete="off" /></Form.Item>
            <Form.Item name="v3_secret_key" label="Secret Key" extra={configured.v3 ? '已配置；留空保留原密钥。' : '未配置；启用 v3 前必须填写。'}><Input.Password autoComplete="new-password" /></Form.Item>
            <Form.Item name="v3_threshold" label="最低评分" extra="0 到 1，默认 0.5；服务器还会检查 action 和站点域名。"><InputNumber min={0} max={1} step={0.1} precision={2} /></Form.Item>
          </Form>
          <Alert showIcon type="info" message="应用于公开询盘、邮件订阅、邮件偏好修改、退订和后台登录。原有蜜罐与 IP 限流继续生效。" />
        </Space>,
      }]} />
    </Card>
  </Space>
}
