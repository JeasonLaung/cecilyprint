// 用户管理：列表 + 新建/编辑 + 角色绑定 + 删除
import { useEffect, useState } from 'react'
import {
  Button,
  Card,
  Form,
  Input,
  Modal,
  Popconfirm,
  Select,
  Space,
  Tag,
  Typography,
  message,
} from 'antd'
import { Table } from '../../components/ResizableTable'
import { PlusOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { bindSiteMailbox, listSiteMailboxes, type SiteMailbox } from '../../api/siteMail'
import {
  createUser,
  deleteUser,
  listAllRoles,
  listUsers,
  updateUser,
  type Role,
  type User,
} from '../../api/system'

interface FormValues extends Omit<Partial<User>, 'roles'> {
  password?: string
  role_ids?: number[]
  mailbox_ids?: number[]
}

export default function UsersPage() {
  const [rows, setRows] = useState<User[]>([])
  const [total, setTotal] = useState(0)
  const [page, setPage] = useState(1)
  const [size, setSize] = useState(20)
  const [loading, setLoading] = useState(false)
  const [open, setOpen] = useState(false)
  const [editing, setEditing] = useState<User | null>(null)
  const [roles, setRoles] = useState<Role[]>([])
  const [mailboxes, setMailboxes] = useState<SiteMailbox[]>([])
  const [filter, setFilter] = useState<{ q?: string; status?: string }>({})
  const [form] = Form.useForm<FormValues>()

  async function load() {
    setLoading(true)
    try {
      const r = await listUsers({ page, size, ...filter })
      setRows(r.list)
      setTotal(r.total)
    } catch (e) {
      message.error((e as Error).message)
    } finally {
      setLoading(false)
    }
  }

  async function loadRoles() {
    try {
      const [roleList, mailboxList] = await Promise.all([
        listAllRoles(),
        listSiteMailboxes(),
      ])
      setRoles(roleList)
      setMailboxes(mailboxList.list)
    } catch {
      // 忽略
    }
  }

  useEffect(() => {
    load()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [page, size, filter])

  useEffect(() => {
    loadRoles()
  }, [])

  function openCreate() {
    setEditing(null)
    form.resetFields()
    form.setFieldsValue({ status: 'active' })
    setOpen(true)
  }

  function openEdit(row: User) {
    setEditing(row)
    form.setFieldsValue({
      ...row,
      role_ids: row.roles?.map((r) => r.id) || [],
      password: '',
      mailbox_ids: mailboxes.filter((m) => m.user_ids?.includes(row.id)).map((m) => m.id),
    })
    setOpen(true)
  }

  async function submit() {
    const v = await form.validateFields()
    try {
      if (editing) {
        await updateUser(editing.id, v)
        await Promise.all(mailboxes.map((mailbox) => bindSiteMailbox(mailbox.id, (mailbox.user_ids || []).filter((id) => id !== editing.id).concat(v.mailbox_ids?.includes(mailbox.id) ? [editing.id] : []))))
        message.success('已保存')
      } else {
        const created = await createUser(v)
        await Promise.all(mailboxes.filter((mailbox) => v.mailbox_ids?.includes(mailbox.id)).map((mailbox) => bindSiteMailbox(mailbox.id, [...(mailbox.user_ids || []), created.id])))
        message.success('已创建')
      }
      const updatedMailboxes = await listSiteMailboxes()
      setMailboxes(updatedMailboxes.list)
      setOpen(false)
      load()
    } catch (e) {
      message.error((e as Error).message)
    }
  }

  async function remove(id: number) {
    try {
      await deleteUser(id)
      message.success('已删除')
      load()
    } catch (e) {
      message.error((e as Error).message)
    }
  }

  const columns: ColumnsType<User> = [
    { title: 'ID', dataIndex: 'id', width: 60 },
    { title: '用户名', dataIndex: 'username', width: 140 },
    { title: '昵称', dataIndex: 'nickname', width: 140, render: (value?: string) => value || '—' },
    { title: '邮箱', dataIndex: 'email', width: 200 },
    { title: '电话', dataIndex: 'phone', width: 140 },
    {
      title: '角色',
      dataIndex: 'roles',
      width: 200,
      render: (rs: Role[] = []) =>
        rs.map((r) => (
          <Tag key={r.id} color="blue">
            {r.code}
          </Tag>
        )),
    },
    {
      title: '状态',
      dataIndex: 'status',
      width: 90,
      render: (s) => (
        <Tag color={s === 'active' ? 'green' : 'default'}>{s === 'active' ? '启用' : '禁用'}</Tag>
      ),
    },
    {
      title: '最后登录',
      dataIndex: 'last_login_at',
      width: 160,
      render: (t?: number) => (t ? new Date(t * 1000).toLocaleString() : '-'),
    },
    {
      title: '操作',
      fixed: 'right',
      width: 160,
      render: (_, row) => (
        <Space>
          <Button size="small" onClick={() => openEdit(row)}>
            编辑
          </Button>
          <Popconfirm
            title={`删除 ${row.username}?`}
            onConfirm={() => remove(row.id)}
            okText="删除"
            cancelText="取消"
          >
            <Button size="small" danger>
              删除
            </Button>
          </Popconfirm>
        </Space>
      ),
    },
  ]

  return (
    <Space direction="vertical" size="middle" style={{ width: '100%' }}>
      <Typography.Title level={4} style={{ margin: 0 }}>
        用户管理
      </Typography.Title>
      <Card>
        <Space style={{ marginBottom: 16, width: '100%', justifyContent: 'space-between' }} wrap>
          <Space wrap>
            <Input.Search
              placeholder="搜索用户名 / 昵称 / 邮箱"
              allowClear
              style={{ width: 240 }}
              onSearch={(v) => setFilter((f) => ({ ...f, q: v }))}
            />
            <Select
              placeholder="状态"
              allowClear
              style={{ width: 120 }}
              options={[
                { label: '启用', value: 'active' },
                { label: '禁用', value: 'disabled' },
              ]}
              onChange={(v) => setFilter((f) => ({ ...f, status: v }))}
            />
          </Space>
          <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>
            新建用户
          </Button>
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
      <Modal
        title={editing ? '编辑用户' : '新建用户'}
        open={open}
        onOk={submit}
        onCancel={() => setOpen(false)}
        okText="保存"
        cancelText="取消"
        width={640}
      >
        <Form form={form} layout="vertical" autoComplete="off">
          <Form.Item
            name="username"
            label="用户名"
            rules={[{ required: true, message: '请输入用户名' }]}
          >
            <Input placeholder="editor1" />
          </Form.Item>
          <Form.Item name="nickname" label="昵称" rules={[{ max: 64, message: '昵称最多 64 个字符' }]}>
            <Input placeholder="前台发布报价时优先显示昵称" />
          </Form.Item>
          <Form.Item
            name="password"
            label="密码"
            rules={editing ? [] : [{ required: true, message: '请输入密码' }]}
            extra={editing ? '留空表示不修改密码' : undefined}
          >
            <Input.Password placeholder="至少 8 位" />
          </Form.Item>
          <Form.Item name="email" label="邮箱">
            <Input placeholder="user@example.com" />
          </Form.Item>
          <Form.Item name="phone" label="电话">
            <Input placeholder="+49 ..." />
          </Form.Item>
          <Form.Item name="status" label="状态">
            <Select
              options={[
                { label: '启用', value: 'active' },
                { label: '禁用', value: 'disabled' },
              ]}
            />
          </Form.Item>
          <Form.Item name="role_ids" label="角色（可多选）">
            <Select
              mode="multiple"
              placeholder="选择角色"
              options={roles.map((r) => ({ label: `${r.name} (${r.code})`, value: r.id }))}
            />
          </Form.Item>
          <Form.Item name="mailbox_ids" label="本站邮箱（可多选）">
            <Select mode="multiple" placeholder="绑定可使用的发件邮箱" options={mailboxes.map((mailbox) => ({ label: `${mailbox.name} <${mailbox.email}>`, value: mailbox.id }))} />
          </Form.Item>
        </Form>
      </Modal>
    </Space>
  )
}
