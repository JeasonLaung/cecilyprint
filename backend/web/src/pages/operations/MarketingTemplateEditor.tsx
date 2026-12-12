import { ArrowLeftOutlined, SaveOutlined, SendOutlined } from '@ant-design/icons'
import { Alert, Button, Card, Col, Form, Input, Row, Space, Table, Tag, Typography, message } from 'antd'
import type { ColumnsType } from 'antd/es/table'
import { useEffect, useState } from 'react'
import { useNavigate, useParams, useSearchParams } from 'react-router-dom'
import {
  createMarketingTemplate, getMarketingTemplate, sendMarketingTemplateTest,
  updateMarketingTemplate, type MarketingTemplate,
} from '../../api/marketing'
import RichTextEditor from '../../components/RichTextEditor'

type TemplateForm = Pick<MarketingTemplate, 'name' | 'subject' | 'body'>

const variables = [
  { variable: '{{unsubscribe_url}}', purpose: '退订或邮件偏好链接', behavior: '群发时按订阅者生成专属链接；测试邮件使用站点地址。' },
  { variable: '{{settings_url}}', purpose: '邮件偏好设置链接', behavior: '与退订链接使用同一套订阅者专属管理地址。' },
  { variable: '{{site_url}}', purpose: '网站地址', behavior: '发送时替换为当前后台配置的公开站点 URL。' },
  { variable: '{{today_inventory_prices}}', purpose: '今日库存价格', behavior: '库存价格广播时替换为操作人员填写的价格内容。' },
  { variable: '{{tracking_pixel}}', purpose: '打开追踪 GIF', behavior: '每次实际发送或测试发送生成唯一 ID，用于记录首次打开、最后打开和打开次数；未填写时系统自动追加到正文末尾。' },
]

export default function MarketingTemplateEditorPage() {
  const [form] = Form.useForm<TemplateForm>()
  const navigate = useNavigate()
  const { id } = useParams()
  const [searchParams] = useSearchParams()
  const copyID = searchParams.get('copy')
  const templateID = id ? Number(id) : undefined
  const [currentID, setCurrentID] = useState<number | undefined>(templateID)
  const [loading, setLoading] = useState(Boolean(templateID || copyID))
  const [saving, setSaving] = useState(false)
  const [testEmail, setTestEmail] = useState('')
  const [testing, setTesting] = useState(false)

  useEffect(() => {
    let cancelled = false
    const sourceID = templateID || (copyID ? Number(copyID) : undefined)
    if (!sourceID) {
      form.setFieldsValue({ name: '', subject: '', body: '<p><br></p>' })
      setLoading(false)
      return
    }
    setLoading(true)
    getMarketingTemplate(sourceID)
      .then((template) => {
        if (cancelled) return
        form.setFieldsValue({
          name: copyID && !templateID ? `${template.name} - Copy`.slice(0, 120) : template.name,
          subject: template.subject,
          body: template.body,
        })
      })
      .catch((error) => { if (!cancelled) message.error((error as Error).message) })
      .finally(() => { if (!cancelled) setLoading(false) })
    return () => { cancelled = true }
  }, [copyID, form, templateID])

  async function save() {
    const values = await form.validateFields()
    setSaving(true)
    try {
      const template = currentID
        ? await updateMarketingTemplate(currentID, values)
        : await createMarketingTemplate(values)
      setCurrentID(template.id)
      message.success(currentID ? '模板已更新' : '模板已创建，可以发送测试邮件')
      if (!currentID) navigate(`/email/templates/${template.id}/edit`, { replace: true })
    } catch (error) {
      message.error((error as Error).message)
    } finally {
      setSaving(false)
    }
  }

  async function sendTest() {
    if (!currentID) {
      message.info('请先保存模板，再发送测试邮件')
      return
    }
    const email = testEmail.trim()
    if (!email) {
      message.warning('请输入测试收件邮箱')
      return
    }
    setTesting(true)
    try {
      await sendMarketingTemplateTest(currentID, email)
      message.success(`测试邮件已发送至 ${email}，打开记录可在发送日志中查看`)
    } catch (error) {
      message.error((error as Error).message)
    } finally {
      setTesting(false)
    }
  }

  const variableColumns: ColumnsType<(typeof variables)[number]> = [
    { title: '可替换参数', dataIndex: 'variable', width: 230, render: (value) => <Typography.Text code copyable>{value}</Typography.Text> },
    { title: '用途', dataIndex: 'purpose', width: 170 },
    { title: '替换与统计规则', dataIndex: 'behavior' },
  ]

  const pageTitle = currentID ? '编辑邮件模板' : copyID ? '复制邮件模板' : '新建邮件模板'

  return <Space direction="vertical" size="middle" style={{ width: '100%' }}>
    <div className="content-editor-header">
      <Space>
        <Button icon={<ArrowLeftOutlined />} onClick={() => navigate('/email/templates')}>返回</Button>
        <div>
          <Typography.Title level={4} style={{ margin: 0 }}>{pageTitle}</Typography.Title>
          <Typography.Text type="secondary">编辑邮件内容、插入动态参数并验证实际发送效果。</Typography.Text>
        </div>
      </Space>
      <Button type="primary" icon={<SaveOutlined />} loading={saving} onClick={() => void save()}>保存模板</Button>
    </div>

    <Row gutter={[16, 16]}>
      <Col xs={24} xl={16}>
        <Card loading={loading} title="模板内容">
          <Form form={form} layout="vertical" preserve={false}>
            <Form.Item name="name" label="模板名称" rules={[{ required: true, message: '请输入模板名称' }, { max: 120 }]}>
              <Input placeholder="例如：欧洲批发库存更新" />
            </Form.Item>
            <Form.Item name="subject" label="邮件主题" rules={[{ required: true, message: '请输入邮件主题' }, { max: 255 }]}>
              <Input placeholder="收件人看到的邮件标题" />
            </Form.Item>
            <Form.Item name="body" label="邮件正文" extra="可在正文中直接粘贴下方参数；打开追踪 GIF 未手动放置时会自动追加。" rules={[{ required: true, message: '请输入邮件正文' }]}>
              <RichTextEditor minHeight={460} />
            </Form.Item>
          </Form>
        </Card>
      </Col>
      <Col xs={24} xl={8}>
        <Space direction="vertical" size="middle" style={{ width: '100%' }}>
          <Card title={<Space><SendOutlined />发送测试</Space>}>
            <Space direction="vertical" style={{ width: '100%' }}>
              <Typography.Text type="secondary">测试邮件也会生成唯一追踪 ID，并写入统一发送日志。</Typography.Text>
              <Input type="email" value={testEmail} onChange={(event) => setTestEmail(event.target.value)} onPressEnter={() => void sendTest()} placeholder="buyer@example.com" />
              <Button type="primary" block icon={<SendOutlined />} disabled={!currentID} loading={testing} onClick={() => void sendTest()}>发送测试邮件</Button>
              {!currentID && <Typography.Text type="secondary">保存模板后即可测试发送。</Typography.Text>}
            </Space>
          </Card>
          <Alert showIcon type="info" message="打开统计说明" description="每封邮件使用独立的 1×1 GIF 地址。邮箱客户端请求该地址时，系统记录首次打开、最后打开与累计次数；部分客户端会拦截或预加载图片。" />
        </Space>
      </Col>
    </Row>

    <Card title={<Space>可替换参数 <Tag color="blue">发送时替换</Tag></Space>}>
      <Table rowKey="variable" size="small" pagination={false} columns={variableColumns} dataSource={variables} scroll={{ x: 850 }} />
    </Card>
  </Space>
}
