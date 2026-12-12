// 菜单/权限管理：列表（树形）+ 新建/编辑 + 删除
import { useEffect, useState } from 'react'
import {
  Button,
  Card,
  Form,
  Input,
  InputNumber,
  Modal,
  Popconfirm,
  Select,
  Space,
  Tag,
  Typography,
  Tree,
  message,
} from 'antd'
import { HolderOutlined, PlusOutlined } from '@ant-design/icons'
import type { DataNode } from 'antd/es/tree'
import type { TreeProps } from 'antd'
import {
  createPermission,
  deletePermission,
  listPermissions,
  reorderPermissions,
  updatePermission,
  type Permission,
} from '../../api/system'

interface FormValues extends Partial<Permission> {}

export default function PermissionsPage() {
  const [tree, setTree] = useState<Permission[]>([])
  const [open, setOpen] = useState(false)
  const [editing, setEditing] = useState<Permission | null>(null)
  const [sorting, setSorting] = useState(false)
  const [expandedKeys, setExpandedKeys] = useState<React.Key[]>([])
  const [form] = Form.useForm<FormValues>()

  async function load() {
    try {
      const list = await listPermissions()
      setTree(list)
      setExpandedKeys(flattenIDs(list))
    } catch (e) {
      message.error((e as Error).message)
    }
  }

  useEffect(() => {
    let active = true
    listPermissions()
      .then((list) => {
        if (!active) return
        setTree(list)
        setExpandedKeys(flattenIDs(list))
      })
      .catch((e: Error) => message.error(e.message))
    return () => {
      active = false
    }
  }, [])

  function openCreate(parent?: Permission) {
    setEditing(null)
    form.resetFields()
    form.setFieldsValue({
      type: 'api',
      status: 'active',
      sort_order: 0,
      parent_id: parent?.id,
    })
    setOpen(true)
  }

  function openEdit(row: Permission) {
    setEditing(row)
    form.setFieldsValue(row)
    setOpen(true)
  }

  async function submit() {
    const v = await form.validateFields()
    try {
      if (editing) {
        await updatePermission(editing.id, v)
        message.success('已保存')
      } else {
        await createPermission(v)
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
      await deletePermission(id)
      message.success('已删除')
      load()
    } catch (e) {
      message.error((e as Error).message)
    }
  }

  function removeNode(list: Permission[], id: number): [Permission[], Permission | null] {
    let removed: Permission | null = null
    const next: Permission[] = []
    for (const item of list) {
      if (item.id === id) {
        removed = item
        continue
      }
      const [children, child] = removeNode(item.children || [], id)
      if (child) removed = child
      next.push({ ...item, children })
    }
    return [next, removed]
  }

  function insertNode(list: Permission[], parentID: number | null, index: number, node: Permission): Permission[] {
    if (parentID === null) {
      const next = [...list]
      next.splice(index, 0, node)
      return next
    }
    return list.map((item) => item.id === parentID
      ? { ...item, children: [...(item.children || []).slice(0, index), node, ...(item.children || []).slice(index)] }
      : { ...item, children: insertNode(item.children || [], parentID, index, node) })
  }

  function findNode(list: Permission[], id: number): Permission | null {
    for (const item of list) {
      if (item.id === id) return item
      const found = findNode(item.children || [], id)
      if (found) return found
    }
    return null
  }

  function flattenIDs(list: Permission[]): number[] {
    return list.flatMap((item) => [item.id, ...flattenIDs(item.children || [])])
  }

  function flattenPositions(list: Permission[], parentID: number | null = null): Array<{ id: number; parent_id: number | null; sort_order: number }> {
    return list.flatMap((item, index) => [
      { id: item.id, parent_id: parentID, sort_order: (index + 1) * 10 },
      ...flattenPositions(item.children || [], item.id),
    ])
  }

  function normalizeTree(list: Permission[], parentID: number | null = null): Permission[] {
    return list.map((item, index) => ({
      ...item,
      parent_id: parentID,
      sort_order: (index + 1) * 10,
      children: normalizeTree(item.children || [], item.id),
    }))
  }

  const onDrop: TreeProps['onDrop'] = async (info) => {
    const dragID = Number(info.dragNode.key)
    const dropID = Number(info.node.key)
    const dropNode = findNode(tree, dropID)
    if (!dropNode || dragID === dropID) return

    const [withoutDrag, dragged] = removeNode(tree, dragID)
    if (!dragged) return
    if (findNode(dragged.children || [], dropID)) {
      message.warning('不能将父节点移入它的子节点')
      return
    }
    const dropPosition = info.dropPosition - Number(info.node.pos.split('-').at(-1))
    let parentID: number | null
    let index: number
    if (!info.dropToGap) {
      parentID = dropID
      index = dropNode.children?.length || 0
    } else {
      parentID = dropNode.parent_id ?? null
      const siblings = parentID === null ? withoutDrag : findNode(withoutDrag, parentID)?.children || []
      const targetIndex = siblings.findIndex((item) => item.id === dropID)
      index = Math.max(0, targetIndex + (dropPosition > 0 ? 1 : 0))
    }
    const nextTree = normalizeTree(insertNode(withoutDrag, parentID, index, { ...dragged, parent_id: parentID }))
    const previousTree = tree
    setTree(nextTree)
    setSorting(true)
    try {
      await reorderPermissions(flattenPositions(nextTree))
      message.success('菜单位置已保存')
    } catch (e) {
      setTree(previousTree)
      message.error((e as Error).message)
    } finally {
      setSorting(false)
    }
  }

  // 树形展示
  function toData(list: Permission[]): DataNode[] {
    return list.map((p) => ({
      key: p.id,
      title: (
        <div className="permission-tree-node">
          <Space size={8} className="permission-tree-node__main">
            <HolderOutlined className="permission-tree-node__handle" />
            <Typography.Text strong>{p.name}</Typography.Text>
            <Tag color={p.type === 'menu' ? 'blue' : p.type === 'api' ? 'green' : 'purple'}>
              {p.type}
            </Tag>
            {p.path && (
              <Typography.Text code style={{ fontSize: 12 }}>
                {p.type === 'api' && p.method ? `${p.method} ` : ''}{p.path}
              </Typography.Text>
            )}
          </Space>
          <Space size={0} className="permission-tree-node__actions">
            <Button size="small" type="link" onClick={() => openEdit(p)}>
              编辑
            </Button>
            <Button size="small" type="link" onClick={() => openCreate(p)}>
              新建子节点
            </Button>
            <Popconfirm
              title={`删除 ${p.code}?`}
              onConfirm={() => remove(p.id)}
              okText="删除"
              cancelText="取消"
            >
              <Button size="small" type="link" danger>
                删除
              </Button>
            </Popconfirm>
          </Space>
        </div>
      ),
      children: p.children?.length ? toData(p.children) : undefined,
    }))
  }

  return (
    <Space direction="vertical" size="middle" style={{ width: '100%' }}>
      <Typography.Title level={4} style={{ margin: 0 }}>
        菜单/权限管理
      </Typography.Title>
      <Card
        title={
          <Space direction="vertical" size={0}>
            <span>菜单/权限树</span>
            <Typography.Text type="secondary" style={{ fontSize: 12 }}>
              拖拽节点调整顺序，或移入其他节点下
            </Typography.Text>
          </Space>
        }
        extra={<Space>
          {sorting && <Tag color="processing">正在保存排序</Tag>}
          <Button type="primary" icon={<PlusOutlined />} onClick={() => openCreate()}>
            新建根节点
          </Button>
        </Space>}
      >
        <Tree
          className="permission-tree"
          treeData={toData(tree)}
          expandedKeys={expandedKeys}
          onExpand={(keys) => setExpandedKeys(keys)}
          showLine
          selectable={false}
          blockNode
          draggable={sorting ? false : { icon: false }}
          onDrop={onDrop}
        />
      </Card>
      <Modal
        title={editing ? '编辑权限' : '新建权限'}
        open={open}
        onOk={submit}
        onCancel={() => setOpen(false)}
        okText="保存"
        cancelText="取消"
        width={640}
      >
        <Form form={form} layout="vertical" autoComplete="off">
          <Form.Item
            name="code"
            label="Code"
            rules={[{ required: true, message: '请输入 code' }]}
          >
            <Input placeholder="product:sku:create" disabled={!!editing} />
          </Form.Item>
          <Form.Item
            name="name"
            label="名称"
            rules={[{ required: true, message: '请输入名称' }]}
          >
            <Input placeholder="商品管理" />
          </Form.Item>
          <Form.Item name="type" label="类型">
            <Select
              options={[
                { label: '菜单 menu', value: 'menu' },
                { label: 'API', value: 'api' },
                { label: '数据 data', value: 'data' },
              ]}
            />
          </Form.Item>
          <Form.Item name="parent_id" label="父节点 ID">
            <InputNumber style={{ width: '100%' }} min={0} />
          </Form.Item>
          <Form.Item name="path" label="路径 / 接口 Path">
            <Input placeholder="/api/catalog/products" />
          </Form.Item>
          <Form.Item name="icon" label="菜单图标">
            <Select
              allowClear
              options={[
                { label: '总览', value: 'dashboard' },
                { label: '商品', value: 'appstore' },
                { label: '系统/安全', value: 'safety' },
                { label: '构建', value: 'build' },
                { label: '趋势', value: 'line-chart' },
              ]}
            />
          </Form.Item>
          <Form.Item name="method" label="HTTP Method">
            <Select
              options={['GET', 'POST', 'PUT', 'DELETE'].map((m) => ({ label: m, value: m }))}
            />
          </Form.Item>
          <Form.Item name="sort_order" label="排序">
            <InputNumber style={{ width: '100%' }} min={0} />
          </Form.Item>
          <Form.Item name="status" label="状态">
            <Select
              options={[
                { label: '启用', value: 'active' },
                { label: '禁用', value: 'disabled' },
              ]}
            />
          </Form.Item>
        </Form>
      </Modal>
    </Space>
  )
}
