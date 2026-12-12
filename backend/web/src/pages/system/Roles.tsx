// 角色管理：列表 + 新建/编辑 + 权限绑定 + 删除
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
  Tree,
  message,
} from 'antd'
import { Table } from '../../components/ResizableTable'
import { PlusOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import type { DataNode } from 'antd/es/tree'
import {
  createRole,
  deleteRole,
  listPermissions,
  listRoles,
  updateRole,
  type Permission,
  type Role,
} from '../../api/system'

interface FormValues extends Partial<Role> {
  permission_ids?: number[]
}

// permissions 树 → antd Tree DataNode
function toTreeData(list: Permission[]): DataNode[] {
  return list.map((p) => ({
    key: p.id,
    title: `${p.name} (${p.code})`,
    children: p.children ? toTreeData(p.children) : [],
  }))
}

// 收集一棵树的所有 id（用于展开 + 全选）
function collectIDs(list: Permission[]): number[] {
  const ids: number[] = []
  for (const p of list) {
    ids.push(p.id)
    if (p.children) ids.push(...collectIDs(p.children))
  }
  return ids
}

export default function RolesPage() {
  const [rows, setRows] = useState<Role[]>([])
  const [total, setTotal] = useState(0)
  const [page, setPage] = useState(1)
  const [size, setSize] = useState(20)
  const [loading, setLoading] = useState(false)
  const [open, setOpen] = useState(false)
  const [editing, setEditing] = useState<Role | null>(null)
  const [perms, setPerms] = useState<Permission[]>([])
  const [filter, setFilter] = useState<{ q?: string; status?: string }>({})
  const [form] = Form.useForm<FormValues>()

  async function load() {
    setLoading(true)
    try {
      const r = await listRoles({ page, size, ...filter })
      setRows(r.list)
      setTotal(r.total)
    } catch (e) {
      message.error((e as Error).message)
    } finally {
      setLoading(false)
    }
  }

  async function loadPerms() {
    try {
      const list = await listPermissions()
      setPerms(list)
    } catch {
      // 忽略
    }
  }

  useEffect(() => {
    load()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [page, size, filter])

  useEffect(() => {
    loadPerms()
  }, [])

  function openCreate() {
    setEditing(null)
    form.resetFields()
    form.setFieldsValue({ status: 'active' })
    setOpen(true)
  }

  function openEdit(row: Role) {
    setEditing(row)
    form.setFieldsValue({
      ...row,
      permission_ids: row.permissions?.map((p) => p.id) || [],
    })
    setOpen(true)
  }

  async function submit() {
    const v = await form.validateFields()
    try {
      if (editing) {
        await updateRole(editing.id, v)
        message.success('已保存')
      } else {
        await createRole(v)
        message.success('已创建')
      }
      setOpen(false)
      load()
    } catch (e) {
      message.error((e as Error).message)
    }
  }

  async function remove(id: number) {
    try {
      await deleteRole(id)
      message.success('已删除')
      load()
    } catch (e) {
      message.error((e as Error).message)
    }
  }

  const columns: ColumnsType<Role> = [
    { title: 'ID', dataIndex: 'id', width: 60 },
    { title: 'Code', dataIndex: 'code', width: 140 },
    { title: '名称', dataIndex: 'name', width: 160 },
    { title: '描述', dataIndex: 'description' },
    {
      title: '权限数',
      dataIndex: 'permissions',
      width: 90,
      render: (ps: Permission[] = []) => ps.length,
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
      title: '操作',
      fixed: 'right',
      width: 160,
      render: (_, row) => (
        <Space>
          <Button size="small" onClick={() => openEdit(row)}>
            编辑
          </Button>
          <Popconfirm
            title={`删除 ${row.code}?`}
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

  const treeData = toTreeData(perms)
  const allKeys = collectIDs(perms)

  return (
    <Space direction="vertical" size="middle" style={{ width: '100%' }}>
      <Typography.Title level={4} style={{ margin: 0 }}>
        角色管理
      </Typography.Title>
      <Card>
        <Space style={{ marginBottom: 16, width: '100%', justifyContent: 'space-between' }} wrap>
          <Space wrap>
            <Input.Search
              placeholder="搜索 code / name"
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
            新建角色
          </Button>
        </Space>
        <Table
          rowKey="id"
          loading={loading}
          columns={columns}
          dataSource={rows}
          scroll={{ x: 1000 }}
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
        title={editing ? '编辑角色' : '新建角色'}
        open={open}
        onOk={submit}
        onCancel={() => setOpen(false)}
        okText="保存"
        cancelText="取消"
        width={680}
      >
        <Form form={form} layout="vertical" autoComplete="off">
          <Form.Item
            name="code"
            label="Code"
            rules={[{ required: true, message: '请输入 code' }]}
          >
            <Input placeholder="editor" disabled={!!editing} />
          </Form.Item>
          <Form.Item
            name="name"
            label="名称"
            rules={[{ required: true, message: '请输入名称' }]}
          >
            <Input placeholder="编辑员" />
          </Form.Item>
          <Form.Item name="description" label="描述">
            <Input.TextArea rows={2} />
          </Form.Item>
          <Form.Item name="status" label="状态">
            <Select
              options={[
                { label: '启用', value: 'active' },
                { label: '禁用', value: 'disabled' },
              ]}
            />
          </Form.Item>
          <Form.Item name="permission_ids" label="权限">
            <Tree
              checkable
              defaultExpandAll
              defaultCheckedKeys={editing?.permissions?.map((p) => p.id) || []}
              treeData={treeData}
              onCheck={(checked) => {
                const keys = Array.isArray(checked) ? checked : (checked as { checked: number[] }).checked
                form.setFieldsValue({ permission_ids: keys as number[] })
              }}
            />
            <Button
              size="small"
              type="link"
              onClick={() => form.setFieldsValue({ permission_ids: allKeys })}
            >
              全选
            </Button>
          </Form.Item>
        </Form>
      </Modal>
    </Space>
  )
}
