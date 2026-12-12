import {
  CheckCircleFilled,
  LinkOutlined,
  RobotOutlined,
  SaveOutlined,
} from '@ant-design/icons'
import {
  Alert,
  Button,
  Card,
  Col,
  Form,
  Input,
  InputNumber,
  Row,
  Select,
  Space,
  Switch,
  Tag,
  Typography,
  message,
} from 'antd'
import axios from 'axios'
import { useEffect, useState } from 'react'
import type { ApiEnvelope } from '../../api/client'
import {
  getAISettings,
  updateAISettings,
  type AISettings,
} from '../../api/system'

const defaults: AISettings = {
  ai_api_key: '',
  ai_api_key_configured: false,
  ai_base_url: '',
  ai_model: '',
  ai_wire_api: 'responses',
  ai_timeout_seconds: 60,
  ai_enabled: false,
}

function errorMessage(error: unknown) {
  if (axios.isAxiosError<ApiEnvelope>(error)) return error.response?.data?.message || error.message
  return error instanceof Error ? error.message : '操作失败'
}

export default function AISettingsPage() {
  const [form] = Form.useForm<AISettings>()
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [saved, setSaved] = useState<AISettings>(defaults)
  const enabled = Form.useWatch('ai_enabled', form) ?? false

  useEffect(() => {
    getAISettings()
      .then((settings) => {
        const values = { ...defaults, ...settings, ai_api_key: '' }
        setSaved(values)
        form.setFieldsValue(values)
      })
      .catch((error) => message.error(errorMessage(error)))
      .finally(() => setLoading(false))
  }, [form])

  async function save() {
    const values = await form.validateFields()
    setSaving(true)
    try {
      const result = await updateAISettings(values)
      const next = { ...defaults, ...result, ai_api_key: '' }
      setSaved(next)
      form.setFieldsValue(next)
      message.success('AI 配置已保存并立即生效')
    } catch (error) {
      message.error(errorMessage(error))
    } finally {
      setSaving(false)
    }
  }

  return <Space direction="vertical" size="middle" style={{ width: '100%' }}>
    <div className="content-editor-header">
      <div>
        <Space><RobotOutlined style={{ color: '#722ed1', fontSize: 22 }} /><Typography.Title level={4} style={{ margin: 0 }}>AI 配置</Typography.Title></Space>
        <Typography.Text type="secondary">统一管理后台调用 AI 服务时使用的接口、模型、协议和超时时间。</Typography.Text>
      </div>
      <Button type="primary" icon={<SaveOutlined />} loading={saving} onClick={save}>保存配置</Button>
    </div>

    <Alert
      showIcon
      type="info"
      message="AI_API_KEY 会加密保存且不会在页面回显；留空表示保留当前密钥。其他配置以独立配置项存入 admin_settings。"
    />

    <Card loading={loading}>
      <Form form={form} layout="vertical" initialValues={defaults} requiredMark="optional">
        <Card type="inner" title="启用状态" style={{ marginBottom: 16 }}>
          <Form.Item name="ai_enabled" label="AI_ENABLED" valuePropName="checked" style={{ marginBottom: 0 }}>
            <Switch checkedChildren="已启用" unCheckedChildren="已停用" />
          </Form.Item>
          {!enabled && <Typography.Text type="secondary">停用时可以先保存未完成的配置，启用前需补全 API Key、Base URL 和模型。</Typography.Text>}
        </Card>

        <Row gutter={16}>
          <Col xs={24} lg={12}>
            <Form.Item
              name="ai_api_key"
              label={<Space wrap><span>AI_API_KEY</span>{saved.ai_api_key_configured
                ? <Tag color="success" icon={<CheckCircleFilled />}>已配置，留空则不修改</Tag>
                : <Tag>尚未配置</Tag>}</Space>}
              rules={[{
                validator: (_, value) => !enabled || value || saved.ai_api_key_configured
                  ? Promise.resolve()
                  : Promise.reject(new Error('启用 AI 时请输入 AI_API_KEY')),
              }]}
            >
              <Input.Password
                autoComplete="new-password"
                placeholder={saved.ai_api_key_configured ? '留空保持当前 API Key' : 'sk-...'}
              />
            </Form.Item>
          </Col>
          <Col xs={24} lg={12}>
            <Form.Item
              name="ai_base_url"
              label="AI_BASE_URL"
              rules={[
                { required: enabled, message: '启用 AI 时请输入 AI_BASE_URL' },
                { type: 'url', message: '请输入有效的 HTTP(S) 地址' },
              ]}
            >
              <Input prefix={<LinkOutlined />} placeholder="https://api.openai.com/v1" />
            </Form.Item>
          </Col>
        </Row>

        <Row gutter={16}>
          <Col xs={24} lg={12}>
            <Form.Item name="ai_model" label="AI_MODEL" rules={[{ required: enabled, message: '启用 AI 时请输入 AI_MODEL' }]}>
              <Input prefix={<RobotOutlined />} placeholder="输入服务商支持的模型名称" />
            </Form.Item>
          </Col>
          <Col xs={24} sm={12} lg={6}>
            <Form.Item name="ai_wire_api" label="AI_WIRE_API" rules={[{ required: true }]}>
              <Select options={[
                { label: 'Responses API', value: 'responses' },
                { label: 'Chat Completions', value: 'chat' },
              ]} />
            </Form.Item>
          </Col>
          <Col xs={24} sm={12} lg={6}>
            <Form.Item
              name="ai_timeout_seconds"
              label="AI_TIMEOUT_SECONDS"
              rules={[{ required: true, message: '请输入超时时间' }]}
            >
              <InputNumber min={1} max={600} addonAfter="秒" style={{ width: '100%' }} />
            </Form.Item>
          </Col>
        </Row>

        <Typography.Text type="secondary">
          Responses API 适用于 <Typography.Text code>/responses</Typography.Text>；Chat Completions 适用于 <Typography.Text code>/chat/completions</Typography.Text>。Base URL 请填写到版本路径，例如 <Typography.Text code>https://api.openai.com/v1</Typography.Text>。
        </Typography.Text>
      </Form>
    </Card>
  </Space>
}
