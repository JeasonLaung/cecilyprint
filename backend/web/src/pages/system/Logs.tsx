// 操作日志：列表 + 过滤 + 详情抽屉
import { useEffect, useState } from 'react'
import {
  Button,
  Card,
  DatePicker,
  Drawer,
  Input,
  Select,
  Space,
  Switch,
  Tag,
  Typography,
  message,
} from 'antd'
import { Table } from '../../components/ResizableTable'
import type { ColumnsType } from 'antd/es/table'
import type { RangePickerProps } from 'antd/es/date-picker'
import {
  getOperationLogSettings,
  listLogs,
  updateOperationLogSettings,
  type OperationLog,
} from '../../api/system'

const { RangePicker } = DatePicker

function formatLogTime(value: string | number): string {
  const date = typeof value === 'number'
    ? new Date(value < 1_000_000_000_000 ? value * 1000 : value)
    : new Date(value)
  return Number.isNaN(date.getTime()) ? '-' : date.toLocaleString('zh-CN', { hour12: false })
}

export default function LogsPage() {
  const [rows, setRows] = useState<OperationLog[]>([])
  const [total, setTotal] = useState(0)
  const [page, setPage] = useState(1)
  const [size, setSize] = useState(20)
  const [loading, setLoading] = useState(false)
  const [recordingEnabled, setRecordingEnabled] = useState(true)
  const [settingsLoading, setSettingsLoading] = useState(true)
  const [settingsSaving, setSettingsSaving] = useState(false)
  const [filter, setFilter] = useState<{
    username?: string
    method?: string
    path?: string
    status_code?: string
    start?: string
    end?: string
  }>({})
  const [detail, setDetail] = useState<OperationLog | null>(null)

  async function load() {
    setLoading(true)
    try {
      const r = await listLogs({ page, size, ...filter })
      setRows(r.list)
      setTotal(r.total)
    } catch (e) {
      message.error((e as Error).message)
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    load()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [page, size, filter])

  useEffect(() => {
    getOperationLogSettings()
      .then((settings) => setRecordingEnabled(settings.enabled))
      .catch((e) => message.error((e as Error).message))
      .finally(() => setSettingsLoading(false))
  }, [])

  async function toggleRecording(checked: boolean) {
    setSettingsSaving(true)
    try {
      const settings = await updateOperationLogSettings(checked)
      setRecordingEnabled(settings.enabled)
      message.success(settings.enabled ? '操作日志记录已开启' : '操作日志记录已关闭')
    } catch (e) {
      message.error((e as Error).message)
    } finally {
      setSettingsSaving(false)
    }
  }

  const onRangeChange: RangePickerProps['onChange'] = (range) => {
    if (range && range[0] && range[1]) {
      const start = String(Math.floor(range[0].unix()))
      const end = String(Math.floor(range[1].unix()))
      setFilter((f) => ({ ...f, start, end }))
    } else {
      setFilter((f) => ({ ...f, start: undefined, end: undefined }))
    }
  }

  const columns: ColumnsType<OperationLog> = [
    { title: 'ID', dataIndex: 'id', width: 70 },
    { title: '时间', dataIndex: 'created_at', width: 170, render: formatLogTime },
    { title: '用户', dataIndex: 'username', width: 120 },
    {
      title: '方法',
      dataIndex: 'method',
      width: 80,
      render: (m: string) => <Tag color="blue">{m}</Tag>,
    },
    { title: '路径', dataIndex: 'path' },
    {
      title: '状态码',
      dataIndex: 'status_code',
      width: 90,
      render: (s: number) => (
        <Tag color={s >= 200 && s < 300 ? 'green' : s >= 400 && s < 500 ? 'orange' : 'red'}>
          {s}
        </Tag>
      ),
    },
    { title: 'IP', dataIndex: 'ip', width: 140 },
    { title: '耗时 (ms)', dataIndex: 'latency_ms', width: 100, align: 'right' as const },
    {
      title: '操作',
      fixed: 'right',
      width: 90,
      render: (_, row) => (
        <Button size="small" onClick={() => setDetail(row)}>
          详情
        </Button>
      ),
    },
  ]

  return (
    <Space direction="vertical" size="middle" style={{ width: '100%' }}>
      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 16 }}>
        <Typography.Title level={4} style={{ margin: 0 }}>
          操作日志
        </Typography.Title>
        <Space>
          <Typography.Text>日志记录</Typography.Text>
          <Switch
            checked={recordingEnabled}
            loading={settingsLoading || settingsSaving}
            checkedChildren="开启"
            unCheckedChildren="关闭"
            onChange={toggleRecording}
          />
        </Space>
      </div>
      <Card>
        <Space style={{ marginBottom: 16, width: '100%' }} wrap>
          <Input
            placeholder="用户名"
            allowClear
            style={{ width: 140 }}
            onPressEnter={(e) => setFilter((f) => ({ ...f, username: (e.target as HTMLInputElement).value }))}
          />
          <Select
            placeholder="方法"
            allowClear
            style={{ width: 100 }}
            options={['GET', 'POST', 'PUT', 'DELETE'].map((m) => ({ label: m, value: m }))}
            onChange={(v) => setFilter((f) => ({ ...f, method: v }))}
          />
          <Input
            placeholder="路径（包含匹配）"
            allowClear
            style={{ width: 200 }}
            onPressEnter={(e) => setFilter((f) => ({ ...f, path: (e.target as HTMLInputElement).value }))}
          />
          <Input
            placeholder="状态码"
            allowClear
            style={{ width: 100 }}
            onPressEnter={(e) => setFilter((f) => ({ ...f, status_code: (e.target as HTMLInputElement).value }))}
          />
          <RangePicker showTime onChange={onRangeChange} />
        </Space>
        <Table
          rowKey="id"
          loading={loading}
          columns={columns}
          dataSource={rows}
          scroll={{ x: 1200 }}
          pagination={{
            current: page,
            pageSize: size,
            total,
            onChange: (p, s) => {
              setPage(p)
              setSize(s)
            },
            showSizeChanger: true,
          }}
        />
      </Card>
      <Drawer
        title={`日志详情 #${detail?.id || ''}`}
        open={!!detail}
        onClose={() => setDetail(null)}
        width={640}
      >
        {detail && (
          <Space direction="vertical" size="middle" style={{ width: '100%' }}>
            <Typography.Paragraph>
              <strong>用户：</strong>
              {detail.username} (#{detail.user_id || '-'})
            </Typography.Paragraph>
            <Typography.Paragraph>
              <strong>请求：</strong>
              {detail.method} {detail.path}
            </Typography.Paragraph>
            <Typography.Paragraph>
              <strong>状态：</strong>
              {detail.status_code} · 耗时 {detail.latency_ms} ms
            </Typography.Paragraph>
            <Typography.Paragraph>
              <strong>IP：</strong>
              {detail.ip}
            </Typography.Paragraph>
            <Typography.Paragraph>
              <strong>User-Agent：</strong>
              <br />
              {detail.user_agent || '-'}
            </Typography.Paragraph>
            <div>
              <Typography.Title level={5}>请求体</Typography.Title>
              <pre
                style={{
                  background: '#f5f5f5',
                  padding: 12,
                  borderRadius: 8,
                  whiteSpace: 'pre-wrap',
                  maxHeight: 320,
                  overflow: 'auto',
                }}
              >
                {detail.request_summary || '(empty)'}
              </pre>
            </div>
            <div>
              <Typography.Title level={5}>响应体</Typography.Title>
              <pre
                style={{
                  background: '#f5f5f5',
                  padding: 12,
                  borderRadius: 8,
                  whiteSpace: 'pre-wrap',
                  maxHeight: 320,
                  overflow: 'auto',
                }}
              >
                {detail.response_summary || '(empty)'}
              </pre>
            </div>
          </Space>
        )}
      </Drawer>
    </Space>
  )
}
