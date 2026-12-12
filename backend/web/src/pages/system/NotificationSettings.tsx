import { BellOutlined, CheckCircleFilled, SaveOutlined, SendOutlined } from '@ant-design/icons'
import { Alert, Button, Card, Col, Form, Input, Row, Space, Switch, Tag, Typography, message } from 'antd'
import { useEffect, useState } from 'react'
import {
  getNotificationSettings,
  sendTestRobotNotification,
  updateNotificationSettings,
  type NotificationSettings,
  type RobotChannelSettings,
} from '../../api/system'

type Platform = 'feishu' | 'wecom' | 'dingtalk'

const emptyChannel = (): RobotChannelSettings => ({
  enabled: false,
  webhook_url: '',
  webhook_configured: false,
  signing_secret: '',
  signing_secret_configured: false,
})

const defaults: NotificationSettings = {
  admin_url: '',
  feishu: emptyChannel(),
  wecom: emptyChannel(),
  dingtalk: emptyChannel(),
}

const platformMeta: Array<{ key: Platform; name: string; description: string; webhookHint: string; supportsSecret: boolean }> = [
  { key: 'feishu', name: '飞书', description: '使用飞书群自定义机器人接收询盘卡片。', webhookHint: 'https://open.feishu.cn/open-apis/bot/v2/hook/...', supportsSecret: true },
  { key: 'wecom', name: '企业微信', description: '使用企业微信群机器人接收 Markdown 通知。', webhookHint: 'https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=...', supportsSecret: false },
  { key: 'dingtalk', name: '钉钉', description: '使用钉钉群自定义机器人接收询盘通知。', webhookHint: 'https://oapi.dingtalk.com/robot/send?access_token=...', supportsSecret: true },
]

function blankSecrets(settings: NotificationSettings): NotificationSettings {
  return {
    ...settings,
    feishu: { ...settings.feishu, webhook_url: '', signing_secret: '' },
    wecom: { ...settings.wecom, webhook_url: '', signing_secret: '' },
    dingtalk: { ...settings.dingtalk, webhook_url: '', signing_secret: '' },
  }
}

export default function NotificationSettingsPage() {
  const [form] = Form.useForm<NotificationSettings>()
  const [saved, setSaved] = useState<NotificationSettings>(defaults)
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [testing, setTesting] = useState<Platform>()

  useEffect(() => {
    getNotificationSettings()
      .then((settings) => {
        const next = blankSecrets(settings)
        setSaved(next)
        form.setFieldsValue(next)
      })
      .catch((error) => message.error((error as Error).message))
      .finally(() => setLoading(false))
  }, [form])

  async function save() {
    const values = await form.validateFields()
    setSaving(true)
    try {
      const result = blankSecrets(await updateNotificationSettings(values))
      setSaved(result)
      form.setFieldsValue(result)
      message.success('机器人通知配置已保存并立即生效')
    } catch (error) {
      message.error((error as Error).message)
    } finally {
      setSaving(false)
    }
  }

  async function test(platform: Platform) {
    setTesting(platform)
    try {
      await sendTestRobotNotification(platform)
      message.success(`${platformMeta.find((item) => item.key === platform)?.name}测试通知已发送`)
    } catch (error) {
      message.error((error as Error).message)
    } finally {
      setTesting(undefined)
    }
  }

  const configuredTag = (configured: boolean, label: string) => configured
    ? <Tag color="success" icon={<CheckCircleFilled />}>{label}已配置，留空则不修改</Tag>
    : <Tag>{label}尚未配置</Tag>

  return <Space direction="vertical" size="middle" style={{ width: '100%' }}>
    <div className="content-editor-header">
      <div>
        <Space><BellOutlined style={{ color: '#1677ff', fontSize: 22 }} /><Typography.Title level={4} style={{ margin: 0 }}>机器人通知</Typography.Title></Space>
        <Typography.Text type="secondary">统一管理飞书、企业微信与钉钉机器人，新询盘会发送到所有已启用通道。</Typography.Text>
      </div>
      <Button type="primary" icon={<SaveOutlined />} loading={saving} onClick={save}>保存配置</Button>
    </div>

    <Alert showIcon type="info" message="Webhook 与签名密钥会加密保存且不会回显。测试使用已保存的配置，修改后请先保存。" />

    <Card loading={loading}>
      <Form form={form} layout="vertical" initialValues={defaults} requiredMark="optional">
        <Form.Item
          name="admin_url"
          label="后台访问地址"
          extra="通知中的详情按钮会跳转到此域名；未登录时会先登录，再自动返回询盘详情。"
          rules={[{ required: true, message: '请输入后台访问地址' }, { type: 'url', message: '请输入完整的 HTTPS 地址' }, { pattern: /^https:\/\/[^/?#]+\/?$/i, message: '地址仅保留 HTTPS 协议与域名' }]}
        >
          <Input placeholder="https://admin.starpleats.com" />
        </Form.Item>

        <Row gutter={[16, 16]}>
          {platformMeta.map((platform) => (
            <Col xs={24} xl={8} key={platform.key}>
              <Card
                type="inner"
                title={platform.name}
                extra={<Form.Item name={[platform.key, 'enabled']} valuePropName="checked" noStyle><Switch checkedChildren="启用" unCheckedChildren="停用" /></Form.Item>}
                style={{ height: '100%' }}
              >
                <Typography.Paragraph type="secondary">{platform.description}</Typography.Paragraph>
                <Form.Item
                  name={[platform.key, 'webhook_url']}
                  label={<Space wrap><span>Webhook</span>{configuredTag(saved[platform.key].webhook_configured, 'Webhook')}</Space>}
                >
                  <Input.Password autoComplete="new-password" placeholder={saved[platform.key].webhook_configured ? '留空保持当前 Webhook' : platform.webhookHint} />
                </Form.Item>
                {platform.supportsSecret && <Form.Item
                  name={[platform.key, 'signing_secret']}
                  label={<Space wrap><span>签名密钥</span>{configuredTag(saved[platform.key].signing_secret_configured, '密钥')}</Space>}
                  extra="机器人未启用签名校验时可留空。"
                >
                  <Input.Password autoComplete="new-password" placeholder={saved[platform.key].signing_secret_configured ? '留空保持当前签名密钥' : '请输入机器人签名密钥'} />
                </Form.Item>}
                <Button icon={<SendOutlined />} loading={testing === platform.key} disabled={!!testing} onClick={() => test(platform.key)}>发送测试通知</Button>
              </Card>
            </Col>
          ))}
        </Row>
      </Form>
    </Card>
  </Space>
}
