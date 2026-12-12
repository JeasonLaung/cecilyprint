import {
  ApiOutlined,
  CheckCircleFilled,
  InfoCircleOutlined,
  MailOutlined,
  SaveOutlined,
  SendOutlined,
} from '@ant-design/icons'
import {
  Alert,
  Button,
  Card,
  Col,
  Form,
  Input,
  InputNumber,
  Radio,
  Row,
  Select,
  Space,
  Switch,
  Tag,
  Tabs,
  Tooltip,
  Typography,
  message,
} from 'antd'
import { useEffect, useState } from 'react'
import axios from 'axios'
import type { ApiEnvelope } from '../../api/client'
import { listSiteMailboxes, type SiteMailbox } from '../../api/siteMail'
import {
  getEmailSettings,
  sendTestEmail,
  updateEmailSettings,
  type EmailSettings,
} from '../../api/system'

const defaults: EmailSettings = {
  provider: 'resend',
  from_email: '',
  from_name: 'Starpleats',
  resend_api_key: '',
  resend_api_key_configured: false,
  resend_webhook_secret: '',
  resend_webhook_configured: false,
  smtp_host: '',
  smtp_port: 587,
  smtp_username: '',
  smtp_password: '',
  smtp_password_configured: false,
  smtp_encryption: 'starttls',
  smtp_skip_tls_verify: false,
  mailbox_id: 0,
  relayme_api_url: '',
  relayme_key_id: '',
  relayme_secret: '',
  relayme_secret_configured: false,
}

function errorMessage(error: unknown) {
  if (axios.isAxiosError<ApiEnvelope>(error)) return error.response?.data?.message || error.message
  return error instanceof Error ? error.message : '操作失败'
}

export default function EmailSettingsPage() {
  const [form] = Form.useForm<EmailSettings>()
  const [testForm] = Form.useForm<{ to: string }>()
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [testing, setTesting] = useState(false)
  const [saved, setSaved] = useState<EmailSettings>(defaults)
  const [mailboxes, setMailboxes] = useState<SiteMailbox[]>([])
  const [mailboxesLoading, setMailboxesLoading] = useState(true)
  const [source, setSource] = useState<'manual' | 'mailbox'>('manual')
  const provider = Form.useWatch('provider', form) || 'resend'
  const mailboxID = Form.useWatch('mailbox_id', form)
  const selectedMailbox = mailboxes.find(row => row.id === mailboxID)

  useEffect(() => {
    listSiteMailboxes().then(result => setMailboxes(result.list))
      .catch(error => message.error(errorMessage(error)))
      .finally(() => setMailboxesLoading(false))
  }, [])

  useEffect(() => {
    getEmailSettings()
      .then((settings) => {
        const values = { ...defaults, ...settings, resend_api_key: '', resend_webhook_secret: '', smtp_password: '', relayme_secret: '' }
        setSource(settings.mailbox_id ? 'mailbox' : 'manual')
        setSaved(values)
        form.setFieldsValue(values)
      })
      .catch((error) => message.error(errorMessage(error)))
      .finally(() => setLoading(false))
  }, [form])

  async function save() {
    await form.validateFields()
    // Preserve direct configuration when its fields are hidden by mailbox reuse.
    const values = form.getFieldsValue(true) as EmailSettings
    setSaving(true)
    try {
      const result = await updateEmailSettings({ ...values, mailbox_id: source === 'mailbox' ? values.mailbox_id : 0 })
      const next = { ...defaults, ...result, resend_api_key: '', resend_webhook_secret: '', smtp_password: '', relayme_secret: '' }
      setSaved(next)
      form.setFieldsValue(next)
      message.success('邮箱配置已保存并立即生效')
    } catch (error) {
      message.error(errorMessage(error))
    } finally {
      setSaving(false)
    }
  }

  async function test() {
    const { to } = await testForm.validateFields()
    setTesting(true)
    try {
      await sendTestEmail(to)
      message.success(`测试邮件已发送至 ${to}`)
    } catch (error) {
      message.error(errorMessage(error))
    } finally {
      setTesting(false)
    }
  }

  const secretSuffix = (configured: boolean) => configured
    ? <Tag color="success" icon={<CheckCircleFilled />}>已配置，留空则不修改</Tag>
    : <Tag>尚未配置</Tag>

  return <Space direction="vertical" size="middle" style={{ width: '100%' }}>
    <div className="content-editor-header">
      <div>
        <Space><MailOutlined style={{ color: '#1677ff', fontSize: 22 }} /><Typography.Title level={4} style={{ margin: 0 }}>邮箱配置</Typography.Title></Space>
        <Typography.Text type="secondary">配置系统邮件发送通道，价格订阅、通知与本页测试邮件使用这里保存的设置；手写邮件使用“本站邮箱列表”中选定邮箱的配置。</Typography.Text>
      </div>
      <Button type="primary" icon={<SaveOutlined />} loading={saving} onClick={save}>保存配置</Button>
    </div>

    <Alert showIcon type="info" message="API 密钥、Webhook Signing Secret 与 SMTP 密码会加密保存，页面不会回显原值。配置保存后无需重启服务。" />

    <Card loading={loading}>
      <Form form={form} layout="vertical" initialValues={defaults} requiredMark="optional">
        <Form.Item name="provider" hidden><Input /></Form.Item>
        <Tabs activeKey={provider} onChange={key => {
          form.setFieldValue('provider', key)
          form.setFieldValue('mailbox_id', 0)
        }} items={[
          { key: 'resend', label: <Space><ApiOutlined />Resend API</Space> },
          { key: 'smtp', label: <Space><MailOutlined />SMTP</Space> },
          { key: 'quguo', label: <Space><ApiOutlined />趣果 Relayme HTTP API</Space> },
        ]} />
        <Form.Item label="配置来源">
          <Radio.Group value={source} onChange={event => {
            setSource(event.target.value)
            form.setFieldValue('mailbox_id', 0)
          }} options={[{ value: 'manual', label: '单独配置' }, { value: 'mailbox', label: '选择本站邮箱' }]} />
        </Form.Item>

        {source === 'mailbox' ? <Card type="inner" title="复用本站邮箱配置">
          <Form.Item name="mailbox_id" label="发件邮箱" rules={[{ validator: (_, value) =>
            mailboxes.some(row => row.id === value && row.enabled && row.provider === provider)
              ? Promise.resolve() : Promise.reject(new Error('请选择已启用且发送方式一致的本站邮箱'))
          }]}>
            <Select loading={mailboxesLoading} showSearch optionFilterProp="label" placeholder="选择已配置的本站邮箱"
              options={mailboxes.filter(row => row.enabled && row.provider === provider).map(row => ({
                value: row.id, label: `${row.name} · ${row.from_name || row.name} <${row.email}>`,
              }))} />
          </Form.Item>
          <Typography.Paragraph type="secondary">订阅成功邮件、每日报价通知及其他系统邮件将使用该邮箱的发件地址、名称和发送凭据。修改本站邮箱配置后，后续发送自动使用最新配置。</Typography.Paragraph>
          {selectedMailbox && <Typography.Text>当前发件邮箱：{selectedMailbox.email}</Typography.Text>}
          {!mailboxesLoading && !mailboxes.some(row => row.enabled && row.provider === provider) &&
            <Alert showIcon type="info" message="请先在“本站邮箱列表”添加并启用此发送方式的邮箱，或切换到“单独配置”。" />}
        </Card> : <>

        <Row gutter={16}>
          <Col xs={24} md={12}>
            <Form.Item name="from_email" label="发件邮箱" rules={[{ required: true, message: '请输入发件邮箱' }, { type: 'email', message: '邮箱格式不正确' }]}>
              <Input placeholder="notifications@example.com" />
            </Form.Item>
          </Col>
          <Col xs={24} md={12}>
            <Form.Item name="from_name" label="发件人名称">
              <Input placeholder="Starpleats" />
            </Form.Item>
          </Col>
        </Row>

        {provider === 'resend' ? <Card type="inner" title="Resend 配置">
          <Form.Item
            name="resend_api_key"
            label={<Space wrap><span>API Key</span>{secretSuffix(saved.resend_api_key_configured)}</Space>}
            rules={[{ validator: (_, value) => value || saved.resend_api_key_configured ? Promise.resolve() : Promise.reject(new Error('请输入 Resend API Key')) }]}
          >
            <Input.Password autoComplete="new-password" placeholder={saved.resend_api_key_configured ? '留空保持当前 API Key' : 're_xxxxxxxxx'} />
          </Form.Item>
          <Form.Item
            name="resend_webhook_secret"
            label={<Space wrap><span>Webhook Signing Secret</span>{secretSuffix(saved.resend_webhook_configured)}</Space>}
            rules={[{ validator: (_, value) => !value || value.startsWith('whsec_') ? Promise.resolve() : Promise.reject(new Error('Signing Secret 应以 whsec_ 开头')) }]}
          >
            <Input.Password autoComplete="new-password" placeholder={saved.resend_webhook_configured ? '留空保持当前 Signing Secret' : 'whsec_xxxxxxxxx'} />
          </Form.Item>
          <Typography.Text type="secondary">在 Resend 中将 Webhook 地址设置为 /api/public/email/webhooks/resend，并订阅邮件投递事件。</Typography.Text>
        </Card> : provider === 'quguo' ? <Card type="inner" title="趣果 Relayme HTTP API 配置">
          <Form.Item name="relayme_api_url" label="Relayme API 根地址" extra="发信请求将提交至此地址的 /api/external/v1/emails。" rules={[{ required: true, type: 'url', message: '请输入 HTTP 或 HTTPS 根地址' }]}>
            <Input placeholder="https://mail.example.com" />
          </Form.Item>
          <Form.Item name="relayme_key_id" label="Key ID" rules={[{ required: true, whitespace: true, message: '请输入 Key ID' }]}><Input /></Form.Item>
          <Form.Item name="relayme_secret" label={<Space wrap><span>客户端密钥（Secret）</span>{secretSuffix(!!saved.relayme_secret_configured)}</Space>}
            rules={[{ validator: (_, value) => value?.trim() || saved.relayme_secret_configured ? Promise.resolve() : Promise.reject(new Error('请输入客户端密钥')) }]}>
            <Input.Password autoComplete="new-password" placeholder={saved.relayme_secret_configured ? '留空保持当前密钥' : '请输入客户端密钥'} />
          </Form.Item>
        </Card> : <Card type="inner" title="SMTP 配置">
          <Row gutter={16}>
            <Col xs={24} md={16}>
              <Form.Item name="smtp_host" label="SMTP 服务器" rules={[{ required: true, message: '请输入 SMTP 服务器' }]}>
                <Input placeholder="smtp.example.com" />
              </Form.Item>
            </Col>
            <Col xs={24} md={8}>
              <Form.Item name="smtp_port" label="端口" rules={[{ required: true, message: '请输入端口' }]}>
                <InputNumber min={1} max={65535} style={{ width: '100%' }} />
              </Form.Item>
            </Col>
          </Row>
          <Row gutter={16}>
            <Col xs={24} md={12}>
              <Form.Item name="smtp_username" label="用户名">
                <Input autoComplete="username" placeholder="通常为完整邮箱地址" />
              </Form.Item>
            </Col>
            <Col xs={24} md={12}>
              <Form.Item name="smtp_password" label={<Space wrap><span>密码/授权码</span>{secretSuffix(saved.smtp_password_configured)}</Space>}>
                <Input.Password autoComplete="new-password" placeholder={saved.smtp_password_configured ? '留空保持当前密码' : '请输入密码或授权码'} />
              </Form.Item>
            </Col>
          </Row>
          <Form.Item name="smtp_encryption" label="连接加密" rules={[{ required: true }]} style={{ maxWidth: 360, marginBottom: 16 }}>
            <Select options={[
              { value: 'starttls', label: 'STARTTLS（通常端口 587）' },
              { value: 'tls', label: 'SSL/TLS（通常端口 465）' },
              { value: 'none', label: '不加密（不推荐）' },
            ]} />
          </Form.Item>
          <Form.Item
            name="smtp_skip_tls_verify"
            label={<>跳过 TLS 证书验证<Tooltip title="当 SMTP 主机使用 IP 地址（证书 SAN 仅绑定域名）或服务器使用自签名证书时开启。开启后不再校验证书，仅在受信任网络内使用。"><InfoCircleOutlined style={{ marginInlineStart: 6, color: '#94a3b8' }} /></Tooltip></>}
            valuePropName="checked"
            style={{ marginBottom: 0 }}
          >
            <Switch />
          </Form.Item>
        </Card>}
        </>}
      </Form>
    </Card>

    <Card title={<Space><SendOutlined />发送测试邮件</Space>}>
      <Typography.Paragraph type="secondary">测试会使用上方已经保存的配置。修改配置后请先保存，再发送测试邮件。</Typography.Paragraph>
      <Form form={testForm} layout="inline" onFinish={test} style={{ rowGap: 12 }}>
        <Form.Item name="to" style={{ flex: '1 1 300px', marginInlineEnd: 12 }} rules={[{ required: true, message: '请输入收件邮箱' }, { type: 'email', message: '邮箱格式不正确' }]}>
          <Input prefix={<MailOutlined />} placeholder="测试收件邮箱" />
        </Form.Item>
        <Form.Item style={{ marginInlineEnd: 0 }}>
          <Button type="primary" ghost icon={<SendOutlined />} htmlType="submit" loading={testing}>发送测试邮件</Button>
        </Form.Item>
      </Form>
    </Card>
  </Space>
}
