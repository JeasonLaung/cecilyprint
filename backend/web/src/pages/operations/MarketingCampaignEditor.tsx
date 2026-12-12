import { ArrowLeftOutlined, CopyOutlined, SaveOutlined } from '@ant-design/icons'
import { Alert, Button, Card, Form, Input, Select, Space, Spin, Typography, message } from 'antd'
import { useEffect, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import {
  createMarketingCampaign, getMarketingCampaign, listMarketingTemplates, updateMarketingCampaign,
  type CampaignInput, type MarketingCampaign, type MarketingTemplate,
} from '../../api/marketing'
import RichTextEditor from '../../components/RichTextEditor'

export default function MarketingCampaignEditorPage() {
  const { id } = useParams()
  const campaignID = id ? Number(id) : 0
  const nav = useNavigate()
  const [form] = Form.useForm<CampaignInput>()
  const [campaign, setCampaign] = useState<MarketingCampaign | null>(null)
  const [templates, setTemplates] = useState<MarketingTemplate[]>([])
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [copiedTemplate, setCopiedTemplate] = useState('')
  const basePath = '/operations/marketing-campaigns'

  useEffect(() => {
    let active = true
    Promise.all([
      listMarketingTemplates({ size: 200 }),
      campaignID ? getMarketingCampaign(campaignID) : Promise.resolve(null),
    ]).then(([templatePage, current]) => {
      if (!active) return
      setTemplates(templatePage.list)
      setCampaign(current)
      form.setFieldsValue(current ? {
        name: current.name, template_id: current.template_id, subject: current.subject, body: current.body,
      } : { name: '', template_id: null, subject: '', body: '<p><br></p>' })
    }).catch((error) => {
      message.error((error as Error).message)
      nav(basePath, { replace: true })
    }).finally(() => active && setLoading(false))
    return () => { active = false }
  }, [basePath, campaignID, form, nav])

  const locked = !!campaign && (campaign.status === 'sending' || campaign.status === 'completed' || campaign.success_count > 0)

  function selectTemplate(templateID?: number) {
    form.setFieldValue('template_id', templateID || null)
    if (!templateID) {
      setCopiedTemplate('')
      return
    }
    const template = templates.find((item) => item.id === templateID)
    if (!template) return
    form.setFieldsValue({ subject: template.subject, body: template.body })
    setCopiedTemplate(template.name)
  }

  async function save() {
    const values = await form.validateFields()
    setSaving(true)
    try {
      if (campaignID) await updateMarketingCampaign(campaignID, values)
      else await createMarketingCampaign(values)
      message.success('营销活动已保存')
      nav(basePath)
    } catch (error) {
      message.error((error as Error).message)
    } finally {
      setSaving(false)
    }
  }

  if (loading) return <Spin size="large" style={{ display: 'block', margin: '80px auto' }} />

  return <Space direction="vertical" size="middle" style={{ width: '100%' }}>
    <div className="content-editor-header">
      <Space>
        <Button icon={<ArrowLeftOutlined />} onClick={() => nav(basePath)}>返回</Button>
        <div>
          <Typography.Title level={4} style={{ margin: 0 }}>{campaignID ? '编辑营销活动' : '新建营销活动'}</Typography.Title>
          <Typography.Text type="secondary">面向所有已确认且活跃的邮件订阅者。</Typography.Text>
        </div>
      </Space>
      <Space>
        <Button onClick={() => nav(basePath)}>取消</Button>
        {!locked && <Button type="primary" icon={<SaveOutlined />} loading={saving} onClick={save}>保存活动</Button>}
      </Space>
    </div>

    {locked && <Alert type="info" showIcon message="该活动已有投递记录，内容已锁定" description="为保证投递审计与实际邮件一致，请复制创建新活动后再修改内容。" />}
    {copiedTemplate && <Alert type="success" showIcon icon={<CopyOutlined />} closable onClose={() => setCopiedTemplate('')}
      message={`已复制模板“${copiedTemplate}”`} description="主题与正文已经成为活动的独立副本，继续修改不会影响原模板。" />}

    <Card>
      <Form form={form} layout="vertical" disabled={locked}>
        <Form.Item name="name" label="活动名称" rules={[{ required: true, message: '请输入活动名称' }, { max: 120 }]}>
          <Input size="large" placeholder="仅在后台展示，例如：9 月新品到货通知" />
        </Form.Item>
        <Form.Item name="template_id" label="复用模板" extra="选择后会复制模板主题与正文；保存后两者可独立修改。">
          <Select
            allowClear
            showSearch
            optionFilterProp="label"
            placeholder="可选：从模板快速开始"
            options={templates.map((item) => ({ label: item.name, value: item.id }))}
            onChange={selectTemplate}
          />
        </Form.Item>
        <Form.Item name="subject" label="邮件主题" rules={[{ required: true, message: '请输入邮件主题' }, { max: 255 }]}>
          <Input placeholder="收件人看到的邮件标题" />
        </Form.Item>
        <Form.Item name="body" label="邮件正文" extra="系统会在邮件末尾自动追加退订入口；也可在正文中使用 {{unsubscribe_url}} 指定退订链接地址。" rules={[{ required: true, message: '请输入邮件正文' }]}>
          <RichTextEditor minHeight={460} disabled={locked} />
        </Form.Item>
      </Form>
    </Card>
  </Space>
}
