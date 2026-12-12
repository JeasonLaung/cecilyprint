// 构建发布：触发构建 / 上传 zip / SSE 日志 / 历史 / 回滚 / 配置
import { useCallback, useEffect, useState } from 'react'
import {
  Button,
  Card,
  Form,
  Input,
  Modal,
  Popconfirm,
  Radio,
  Switch,
  Space,
  Tag,
  Typography,
  Upload,
  message,
} from 'antd'
import { Table } from '../components/ResizableTable'
import { TimePicker } from 'antd'
import dayjs, { type Dayjs } from 'dayjs'
import type { UploadProps } from 'antd'
import { ClockCircleOutlined, DeleteOutlined, PlayCircleOutlined, SettingOutlined, StopOutlined, UploadOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { getToken } from '../api/client'
import {
  deleteBuild,
  getBuildConfig,
  getBuildSchedule,
  listBuilds,
  rollback,
  stopBuild,
  triggerBuild,
  updateBuildConfig,
  updateBuildSchedule,
  type BuildConfig,
  type BuildRecord,
  type BuildSchedule,
} from '../api/build'
import BuildLogDrawer from '../components/BuildLogDrawer'

type UploadRequestOption = Parameters<NonNullable<UploadProps['customRequest']>>[0]

const statusColor: Record<string, string> = {
  pending: 'default',
  running: 'processing',
  completed: 'green',
  failed: 'red',
  stopped: 'default',
  rolled_back: 'orange', triggered: 'cyan',
}

const statusLabel: Record<string, string> = {
  triggered: '云构建已触发', pending: '等待中', running: '构建中', completed: '已完成', failed: '失败', stopped: '已停止', rolled_back: '已回滚',
}

const sourceLabel: Record<string, string> = {
  build: '手动构建', upload: '上传发布', scheduled: '定时构建', cloudflare_hook: '云构建',
}

export default function BuildPage() {
  const [rows, setRows] = useState<BuildRecord[]>([])
  const [total, setTotal] = useState(0)
  const [page, setPage] = useState(1)
  const [size, setSize] = useState(20)
  const [loading, setLoading] = useState(false)
  const [filter, setFilter] = useState<{ status?: string }>({})

  // 触发构建 modal
  const [openTrigger, setOpenTrigger] = useState(false)
  const [triggerTarget, setTriggerTarget] = useState<'frontend' | 'admin'>('frontend')

  // 上传 zip modal
  const [openUpload, setOpenUpload] = useState(false)
  const [uploadTarget, setUploadTarget] = useState<'frontend' | 'admin'>('frontend')
  const [uploadFile, setUploadFile] = useState<File | null>(null)

  // 配置 modal
  const [openCfg, setOpenCfg] = useState(false)
  const [cfgForm] = Form.useForm<BuildConfig>()
 const publicationMode = Form.useWatch("frontend_mode", cfgForm)
 const [hookConfigured, setHookConfigured] = useState(false)
 const [notifyConfigured, setNotifyConfigured] = useState(false)

  const [schedule, setSchedule] = useState<BuildSchedule | null>(null)
  const [openSchedule, setOpenSchedule] = useState(false)
  const [scheduleEnabled, setScheduleEnabled] = useState(false)
  const [scheduleTarget, setScheduleTarget] = useState<'frontend' | 'admin'>('frontend')
  const [scheduleTime, setScheduleTime] = useState<Dayjs>(dayjs().hour(2).minute(0).second(0))

  // SSE 日志 drawer
  const [openLog, setOpenLog] = useState(false)
  const [logVersion, setLogVersion] = useState('')

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const r = await listBuilds({ page, size, ...filter })
      setRows(r.list)
      setTotal(r.total)
    } catch (e) {
      message.error((e as Error).message)
    } finally {
      setLoading(false)
    }
  }, [page, size, filter])

  useEffect(() => {
    const timer = window.setTimeout(() => { void load() }, 0)
    return () => window.clearTimeout(timer)
  }, [load])

  useEffect(() => {
    getBuildSchedule().then(setSchedule).catch((e) => message.error((e as Error).message))
  }, [])

  useEffect(() => {
 if (!rows.some(row => row.source_type === "cloudflare_hook" && ["pending", "triggered", "running"].includes(row.status))) return
 const timer = window.setInterval(() => { void load() }, 10000)
 return () => window.clearInterval(timer)
 }, [rows, load])

  async function onTrigger() {
    try {
      const rec = await triggerBuild(triggerTarget)
      message.success(rec.status === 'triggered' ? '已触发 Pages 云构建，配置部署通知后自动更新结果' : `已触发构建：${rec.version}`)
      setOpenTrigger(false)
      openLogStream(rec.version)
      load()
    } catch (e) {
      message.error((e as Error).message)
    }
  }

  async function onUpload(opt: UploadRequestOption) {
    if (!uploadFile) {
      opt.onError?.(new Error('no file'))
      return
    }
    const form = new FormData()
    form.append('file', uploadFile)
    form.append('target', uploadTarget)
    try {
      const resp = await fetch('/api/build/upload', {
        method: 'POST',
        headers: {
          Authorization: `Bearer ${getToken()}`,
        },
        body: form,
      })
      const json = await resp.json()
      if (resp.ok && json.code === 0) {
        message.success(`已上传：${json.data.version}`)
        setOpenUpload(false)
        setUploadFile(null)
        openLogStream(json.data.version as string)
        load()
        opt.onSuccess?.({})
      } else {
        throw new Error(json.message || 'upload failed')
      }
    } catch (e) {
      message.error((e as Error).message)
      opt.onError?.(e as Error)
    }
  }

  async function doRollback(id: number) {
    try {
      await rollback(id)
      message.success('已回滚')
      load()
    } catch (e) {
      message.error((e as Error).message)
    }
  }

  async function doStop(row: BuildRecord) {
    try {
      await stopBuild(row.id)
      message.success(`已停止构建发布：${row.version}`)
      void load()
    } catch (e) {
      message.error((e as Error).message)
    }
  }

  async function doDelete(row: BuildRecord) {
    try {
      await deleteBuild(row.id)
      message.success('构建发布日志已删除')
      if (rows.length === 1 && page > 1) {
        setPage(page - 1)
      } else {
        load()
      }
    } catch (e) {
      message.error((e as Error).message)
    }
  }

  async function openCfgModal() {
    try {
      const c = await getBuildConfig()
      cfgForm.setFieldsValue({...c, cloudflare_webhook_url: "", cloudflare_notification_secret: ""})
 setHookConfigured(c.cloudflare_webhook_configured)
 setNotifyConfigured(c.cloudflare_notification_configured)
      setOpenCfg(true)
    } catch (e) {
      message.error((e as Error).message)
    }
  }

  async function saveCfg() {
    const v = await cfgForm.validateFields()
    try {
      await updateBuildConfig(v)
      message.success('已保存')
      setOpenCfg(false)
    } catch (e) {
      message.error((e as Error).message)
    }
  }

  // SSE 日志
  function openLogStream(version: string) {
    setLogVersion(version)
    setOpenLog(true)
  }

  function openScheduleModal() {
    if (!schedule) return
    setScheduleEnabled(schedule.enabled)
    setScheduleTarget(schedule.target)
    setScheduleTime(dayjs().hour(schedule.hour).minute(schedule.minute).second(0))
    setOpenSchedule(true)
  }

  async function saveSchedule() {
    try {
      const saved = await updateBuildSchedule({
        enabled: scheduleEnabled,
        hour: scheduleTime.hour(),
        minute: scheduleTime.minute(),
        target: scheduleTarget,
      })
      setSchedule(saved)
      setOpenSchedule(false)
    } catch (e) {
      message.error((e as Error).message)
    }
  }

  const onLogFinished = useCallback(() => { void load() }, [load])

  const columns: ColumnsType<BuildRecord> = [
    { title: 'ID', dataIndex: 'id', width: 60 },
    { title: 'Version', dataIndex: 'version', width: 160 },
    {
      title: '类型',
      dataIndex: 'source_type',
      width: 80,
      render: (s: string) => <Tag>{sourceLabel[s] || s}</Tag>,
    },
    {
      title: '目标 / 来源',
      dataIndex: 'source_ref',
      render: (value: string) => value === 'frontend' ? '对外站点' : value === 'admin' ? '后台管理端' : value || '-',
    },
    {
      title: '状态',
      dataIndex: 'status',
      width: 110,
      render: (s: string) => <Tag color={statusColor[s] || 'default'}>{statusLabel[s] || s}</Tag>,
    },
    { title: '操作人', dataIndex: 'operator', width: 120 },
    {
      title: '开始时间',
      dataIndex: 'started_at',
      width: 170,
      render: (t?: number) => (t ? new Date(t * 1000).toLocaleString() : '-'),
    },
    {
      title: '完成时间',
      dataIndex: 'finished_at',
      width: 170,
      render: (t?: number) => (t ? new Date(t * 1000).toLocaleString() : '-'),
    },
    {
      title: '操作',
      fixed: 'right',
      width: 360,
      render: (_, row) => (
        <Space>
          <Button size="small" onClick={() => openLogStream(row.version)}>
            日志
          </Button>
          {row.source_type !== 'cloudflare_hook' && ['pending', 'running'].includes(row.status) && (
            <Popconfirm
              title={`停止 ${row.version}？`}
              description="系统将终止当前任务，已经完成的文件操作不会回退。"
              onConfirm={() => doStop(row)}
              okText="停止"
              cancelText="取消"
              okButtonProps={{ danger: true }}
            >
              <Button size="small" danger icon={<StopOutlined />}>停止</Button>
            </Popconfirm>
          )}
          {row.source_type !== 'cloudflare_hook' && row.status === 'completed' && (
            <Popconfirm
              title={`回滚到 ${row.version}?`}
              onConfirm={() => doRollback(row.id)}
              okText="回滚"
              cancelText="取消"
            >
              <Button size="small">回滚</Button>
            </Popconfirm>
          )}
          {!['pending', 'running'].includes(row.status) && (
            <Popconfirm
              title={`删除 ${row.version} 的日志记录？`}
              description="发布归档产物将保留。"
              onConfirm={() => doDelete(row)}
              okText="删除"
              cancelText="取消"
              okButtonProps={{ danger: true }}
            >
              <Button size="small" danger icon={<DeleteOutlined />}>删除</Button>
            </Popconfirm>
          )}
        </Space>
      ),
    },
  ]

  return (
    <Space direction="vertical" size="middle" style={{ width: '100%' }}>
      <Typography.Title level={4} style={{ margin: 0 }}>
        构建发布
      </Typography.Title>
      <Card
        size="small"
        title={<Space><ClockCircleOutlined />每日自动构建</Space>}
        extra={<Button type="link" icon={<SettingOutlined />} onClick={openScheduleModal}>设置</Button>}
      >
        <Space size="large" wrap>
          <Tag color={schedule?.enabled ? 'processing' : 'default'}>{schedule?.enabled ? '已启用' : '未启用'}</Tag>
          <Typography.Text>
            {schedule ? `${String(schedule.hour).padStart(2, '0')}:${String(schedule.minute).padStart(2, '0')}` : '--:--'}
          </Typography.Text>
          <Typography.Text type="secondary">
            {schedule?.target === 'admin' ? '后台管理端' : '对外站点'} · {schedule?.timezone || '加载中'}
          </Typography.Text>
          {schedule?.next_run_at && (
            <Typography.Text type="secondary">下次：{new Date(schedule.next_run_at * 1000).toLocaleString()}</Typography.Text>
          )}
        </Space>
      </Card>
      <Card>
        <Space style={{ marginBottom: 16, width: '100%', justifyContent: 'space-between' }} wrap>
          <Space wrap>
            <Radio.Group
              buttonStyle="solid"
              value={filter.status || ''}
              onChange={(e) => setFilter({ status: e.target.value || undefined })}
            >
              <Radio.Button value="">全部</Radio.Button>
              <Radio.Button value="completed">已完成</Radio.Button>
              <Radio.Button value="running">构建中</Radio.Button>
              <Radio.Button value="failed">失败</Radio.Button>
              <Radio.Button value="stopped">已停止</Radio.Button>
              <Radio.Button value="rolled_back">已回滚</Radio.Button>
            </Radio.Group>
          </Space>
          <Space>
            <Button icon={<SettingOutlined />} onClick={openCfgModal}>
              配置
            </Button>
            <Button
              type="primary"
              icon={<PlayCircleOutlined />}
              onClick={() => setOpenTrigger(true)}
            >
              触发构建
            </Button>
            <Button icon={<UploadOutlined />} onClick={() => setOpenUpload(true)}>
              上传 zip
            </Button>
          </Space>
        </Space>
        <Table
          rowKey="id"
          loading={loading}
          columns={columns}
          dataSource={rows}
          scroll={{ x: 1300 }}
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

      <Modal
        title="每日自动构建"
        open={openSchedule}
        onOk={saveSchedule}
        onCancel={() => setOpenSchedule(false)}
        okText="保存计划"
        cancelText="取消"
      >
        <Form layout="vertical">
          <Form.Item label="启用计划">
            <Switch checked={scheduleEnabled} onChange={setScheduleEnabled} checkedChildren="启用" unCheckedChildren="停用" />
          </Form.Item>
          <Form.Item label="每天执行时间">
            <TimePicker value={scheduleTime} onChange={(value) => value && setScheduleTime(value)} format="HH:mm" allowClear={false} />
          </Form.Item>
          <Form.Item label="构建目标">
            <Radio.Group value={scheduleTarget} onChange={(event) => setScheduleTarget(event.target.value)}>
              <Radio.Button value="frontend">对外站点</Radio.Button>
              <Radio.Button value="admin">后台管理端</Radio.Button>
            </Radio.Group>
          </Form.Item>
          <Typography.Paragraph type="secondary">计划按 {schedule?.timezone || '服务器'} 时区执行，保存后无需重启服务。</Typography.Paragraph>
        </Form>
      </Modal>

      <Modal
        title="触发构建"
        open={openTrigger}
        onOk={onTrigger}
        onCancel={() => setOpenTrigger(false)}
        okText="开始"
        cancelText="取消"
      >
        <Form layout="vertical">
          <Form.Item label="构建目标">
            <Radio.Group
              buttonStyle="solid"
              value={triggerTarget}
              onChange={(e) => setTriggerTarget(e.target.value)}
            >
              <Radio.Button value="frontend">对外站点 (Astro)</Radio.Button>
              <Radio.Button value="admin">后台 (Vite + React)</Radio.Button>
            </Radio.Group>
          </Form.Item>
          <Typography.Paragraph type="secondary">
            将复制源码到隔离的临时目录执行 npm ci + npm run build，再归档到 release 版本目录并发布，
            不会影响正在运行的开发服务。
          </Typography.Paragraph>
        </Form>
      </Modal>

      <Modal
        title="上传 zip"
        open={openUpload}
        onOk={() => onUpload({} as UploadRequestOption)}
        onCancel={() => setOpenUpload(false)}
        okText="上传并构建/释放"
        cancelText="取消"
      >
        <Form layout="vertical">
          <Form.Item label="释放目标">
            <Radio.Group
              buttonStyle="solid"
              value={uploadTarget}
              onChange={(e) => setUploadTarget(e.target.value)}
            >
              <Radio.Button value="frontend">对外站点</Radio.Button>
              <Radio.Button value="admin">后台</Radio.Button>
            </Radio.Group>
          </Form.Item>
          <Form.Item label="zip 文件" required>
            <Upload.Dragger
              accept=".zip"
              maxCount={1}
              beforeUpload={(f) => {
                setUploadFile(f as File)
                return false
              }}
              onRemove={() => {
                setUploadFile(null)
              }}
              fileList={uploadFile ? [{ uid: '-1', name: uploadFile.name, status: 'done' }] : []}
            >
              <p>点击或拖拽 zip 文件到此处</p>
            </Upload.Dragger>
          </Form.Item>
          <Typography.Paragraph type="secondary">
            源码包将在服务器隔离目录中解压并执行 npm ci 与 npm run build；已构建的静态产物包将直接归档并发布。
          </Typography.Paragraph>
        </Form>
      </Modal>

      <Modal
        title="构建发布配置"
        open={openCfg}
        onOk={saveCfg}
        onCancel={() => setOpenCfg(false)}
        okText="保存"
        cancelText="取消"
      >
        <Form form={cfgForm} layout="vertical">
          <Form.Item name="frontend_mode" label="前台发布方式"><Radio.Group options={[{value:'server',label:'服务器本地'},{value:'cloudflare',label:'Cloudflare Pages'}]} /></Form.Item>
          {publicationMode === 'cloudflare' && <>
            <Form.Item name="cloudflare_webhook_url" label="Deploy Hook URL" extra={hookConfigured ? '已加密保存；留空保留' : '填写 Pages 项目 Settings → Builds → Deploy hooks 中的地址'}><Input.Password autoComplete="new-password" /></Form.Item>
            <Form.Item name="cloudflare_project_name" label="Pages 项目名"><Input placeholder="cmclothes" /></Form.Item>
            <Form.Item name="cloudflare_notification_secret" label="通知验证密钥" rules={[{min:32,max:256}]} extra={notifyConfigured ? '已加密保存；留空保留' : '配置 32–256 字符随机密钥，并在 Cloudflare 通知 Webhook 中填写同一密钥'}><Input.Password autoComplete="new-password" /></Form.Item>
            <Typography.Paragraph copyable>/api/build/cloudflare/webhook</Typography.Paragraph>
            <Typography.Paragraph type="secondary">通知地址使用后台 HTTPS 域名加以上路径。接收部署开始、成功、失败；完整构建日志、取消和回滚请在 Pages 控制台操作。前台云构建从 Git 分支读取代码。</Typography.Paragraph>
          </>}

          <Form.Item name="build_frontend_dir" label="对外源码目录">
            <Input disabled />
          </Form.Item>
          <Form.Item name="build_astro_dist" label="Astro dist 目录">
            <Input disabled />
          </Form.Item>
          <Form.Item name="build_admin_dir" label="后台源码目录">
            <Input disabled />
          </Form.Item>
          <Form.Item name="build_admin_dist" label="后台 dist 目录">
            <Input disabled />
          </Form.Item>
          <Form.Item name="build_release_dir" label="Release 归档目录">
            <Input disabled />
          </Form.Item>
          <Form.Item name="deploy_frontend_dir" label="对外部署目录">
            <Input />
          </Form.Item>
          <Form.Item name="deploy_admin_dir" label="后台部署目录">
            <Input />
          </Form.Item>
        </Form>
      </Modal>

      <BuildLogDrawer
        open={openLog}
        version={logVersion}
        onClose={() => setOpenLog(false)}
        onFinished={onLogFinished}
      />
    </Space>
  )
}
