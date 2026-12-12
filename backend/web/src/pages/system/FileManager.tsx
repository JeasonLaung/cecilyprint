import { useCallback, useEffect, useMemo, useRef, useState, type Key, type PointerEvent as ReactPointerEvent } from 'react'
import {
  Breadcrumb, Button, Card, Checkbox, Col, Descriptions, Dropdown, Empty, Form, Image, Input,
  Modal, Pagination, Row, Space, Statistic, Tabs, Tag, Tree, Typography, Upload, message,
} from 'antd'
import { Table } from '../../components/ResizableTable'
import type { MenuProps, UploadProps } from 'antd'
import type { DataNode } from 'antd/es/tree'
import {
  CopyOutlined, DeleteOutlined, DownloadOutlined, EditOutlined, FileImageOutlined, FileOutlined,
  FolderAddOutlined, FolderOpenOutlined, InfoCircleOutlined, LinkOutlined, MoreOutlined, ReloadOutlined, ScissorOutlined,
  SettingOutlined, SnippetsOutlined, UploadOutlined,
} from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import {
  browse, copyEntry, deleteEntry, getFileSettings, listFiles, mkdir, moveEntry, updateFileSettings, uploadFile,
  type FileAsset, type FileURLSettings, type FSEntry,
} from '../../api/file'
import { adminFilePreviewURL, configureFileURLs } from '../../lib/fileUrl'
import './FileManager.css'

const ROOT_PATH = '.'
const MAX_UPLOAD_MB = 50
const DIRECTORY_PAGE_SIZE = 40
const DEFAULT_FILE_SETTINGS: FileURLSettings = {
  file_public_path: '/static/files',
  file_public_url: '',
  oss_bucket: '',
  oss_public_url: '',
  cdn_public_url: '',
}
type UploadRequestOption = Parameters<NonNullable<UploadProps['customRequest']>>[0]
type ClipboardEntry = { path: string; name: string; isDir: boolean; mode: 'copy' | 'cut' }
type ManagedEntry = {
  path: string
  name: string
  isDir: boolean
  size: number
  modTime?: number
  extension?: string
  mimeType?: string
  url?: string
  storageURI?: string
}
type MarqueeState = {
  active: boolean
  moved: boolean
  startX: number
  startY: number
  x: number
  y: number
  basePaths: string[]
}

function joinPath(parent: string, name: string) {
  return parent === ROOT_PATH ? name : `${parent}/${name}`
}

function parentPath(path: string) {
  const separator = path.lastIndexOf('/')
  return separator < 0 ? ROOT_PATH : path.slice(0, separator)
}

function formatSize(bytes: number) {
  if (!bytes) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  const unit = Math.min(Math.floor(Math.log(bytes) / Math.log(1024)), units.length - 1)
  return `${(bytes / 1024 ** unit).toFixed(unit ? 1 : 0)} ${units[unit]}`
}

function isImage(extension?: string, mimeType?: string) {
  return Boolean(mimeType?.startsWith('image/') || extension?.match(/^(png|jpe?g|gif|webp|svg|ico)$/i))
}

function filesToNodes(path: string, entries: FSEntry[]): DataNode[] {
  return entries.filter((entry) => entry.is_dir).map((entry) => ({
    key: joinPath(path, entry.name), title: entry.name, isLeaf: false,
  }))
}

function replaceTreeChildren(nodes: DataNode[], targetKey: string, children: DataNode[]): DataNode[] {
  return nodes.map((node) => {
    if (String(node.key) === targetKey) return { ...node, children }
    if (!node.children) return node
    return { ...node, children: replaceTreeChildren(node.children, targetKey, children) }
  })
}

function initialTree(): DataNode[] {
  return [{ key: ROOT_PATH, title: '根目录', isLeaf: false }]
}

export default function FileManagerPage() {
  const [path, setPath] = useState(ROOT_PATH)
  const [entries, setEntries] = useState<FSEntry[]>([])
  const [treeData, setTreeData] = useState<DataNode[]>(initialTree)
  const [expandedKeys, setExpandedKeys] = useState<Key[]>([ROOT_PATH])
  const [directoryLoading, setDirectoryLoading] = useState(false)
  const [directoryPage, setDirectoryPage] = useState(1)
  const [directoryPageSize, setDirectoryPageSize] = useState(DIRECTORY_PAGE_SIZE)
  const [directoryQuery, setDirectoryQuery] = useState('')
  const [selectionMode, setSelectionMode] = useState(false)
  const [selectedPaths, setSelectedPaths] = useState<string[]>([])
  const [selectionAnchor, setSelectionAnchor] = useState<number>()
  const [marquee, setMarquee] = useState<MarqueeState>()
  const gridWrapRef = useRef<HTMLDivElement>(null)
  const cardRefs = useRef(new Map<string, HTMLDivElement>())
  const [files, setFiles] = useState<FileAsset[]>([])
  const [filesLoading, setFilesLoading] = useState(false)
  const [uploading, setUploading] = useState(false)
  const [total, setTotal] = useState(0)
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(20)
  const [query, setQuery] = useState('')
  const [activeTab, setActiveTab] = useState('directory')
  const [folderOpen, setFolderOpen] = useState(false)
  const [folderSaving, setFolderSaving] = useState(false)
  const [folderForm] = Form.useForm<{ name: string }>()
  const [renameTarget, setRenameTarget] = useState<{ path: string; name: string }>()
  const [renameSaving, setRenameSaving] = useState(false)
  const [renameForm] = Form.useForm<{ name: string }>()
  const [clipboard, setClipboard] = useState<ClipboardEntry[]>([])
  const [pasting, setPasting] = useState(false)
  const [detailTarget, setDetailTarget] = useState<ManagedEntry>()
  const [previewURL, setPreviewURL] = useState<string>()
  const [deleteTargets, setDeleteTargets] = useState<ManagedEntry[]>([])
  const [deleting, setDeleting] = useState(false)
  const [settingsOpen, setSettingsOpen] = useState(false)
  const [settingsLoading, setSettingsLoading] = useState(false)
  const [settingsSaving, setSettingsSaving] = useState(false)
  const [settingsForm] = Form.useForm<FileURLSettings>()

  async function openSettings() {
    setSettingsOpen(true)
    setSettingsLoading(true)
    try {
      const settings = await getFileSettings()
      settingsForm.setFieldsValue(settings)
    } catch (error) {
      message.error((error as Error).message)
      setSettingsOpen(false)
    } finally {
      setSettingsLoading(false)
    }
  }

  async function saveSettings() {
    const values = await settingsForm.validateFields()
    setSettingsSaving(true)
    try {
      const settings = await updateFileSettings(values)
      configureFileURLs(settings)
      settingsForm.setFieldsValue(settings)
      setSettingsOpen(false)
      await Promise.all([openDirectory(path), loadFiles()])
    } catch (error) {
      message.error((error as Error).message)
    } finally {
      setSettingsSaving(false)
    }
  }

  const updateTreeDirectory = useCallback((directory: string, directoryEntries: FSEntry[]) => {
    setTreeData((nodes) => replaceTreeChildren(nodes, directory, filesToNodes(directory, directoryEntries)))
  }, [])

  const openDirectory = useCallback(async (nextPath: string) => {
    setDirectoryLoading(true)
    try {
      const result = await browse(nextPath)
      setPath(result.path)
      setEntries(result.entries)
      setDirectoryPage(1)
      setDirectoryQuery('')
      setSelectedPaths([])
      setSelectionAnchor(undefined)
      updateTreeDirectory(result.path, result.entries)
      setExpandedKeys((keys) => Array.from(new Set([...keys, result.path])))
    } catch (error) {
      message.error((error as Error).message)
    } finally {
      setDirectoryLoading(false)
    }
  }, [updateTreeDirectory])

  const loadFiles = useCallback(async () => {
    setFilesLoading(true)
    try {
      const result = await listFiles({ page, size: pageSize, q: query })
      setFiles(result.list)
      setTotal(result.total)
    } catch (error) {
      message.error((error as Error).message)
    } finally {
      setFilesLoading(false)
    }
  }, [page, pageSize, query])

  useEffect(() => { void openDirectory(ROOT_PATH) }, [openDirectory])
  useEffect(() => { void loadFiles() }, [loadFiles])
  useEffect(() => {
    getFileSettings().then(configureFileURLs).catch((error) => message.error((error as Error).message))
  }, [])

  const directoryCount = useMemo(() => entries.filter((entry) => entry.is_dir).length, [entries])
  const fileCount = entries.length - directoryCount
  const crumbs = path === ROOT_PATH ? [] : path.split('/')
  const filteredEntries = useMemo(() => {
    const keyword = directoryQuery.trim().toLocaleLowerCase()
    return keyword ? entries.filter((entry) => entry.name.toLocaleLowerCase().includes(keyword)) : entries
  }, [directoryQuery, entries])
  const pagedEntries = useMemo(() => {
    const start = (directoryPage - 1) * directoryPageSize
    return filteredEntries.slice(start, start + directoryPageSize)
  }, [directoryPage, directoryPageSize, filteredEntries])
  const selectedEntries = useMemo<ManagedEntry[]>(() => entries.flatMap((entry) => {
    const entryPath = joinPath(path, entry.name)
    return selectedPaths.includes(entryPath) ? [{
      path: entryPath, name: entry.name, isDir: entry.is_dir, size: entry.size,
      modTime: entry.mod_time, extension: entry.extension, mimeType: entry.mime_type,
      url: entry.url, storageURI: entry.storage_uri,
    }] : []
  }), [entries, path, selectedPaths])

  async function copyURL(url: string) {
    try {
      await navigator.clipboard.writeText(new URL(url, window.location.origin).toString())
      message.success('文件地址已复制')
    } catch {
      message.warning('复制失败，请打开文件后手动复制地址')
    }
  }

  async function onUpload(option: UploadRequestOption) {
    const file = option.file as File
    if (file.size > MAX_UPLOAD_MB * 1024 * 1024) {
      const error = new Error(`文件不能超过 ${MAX_UPLOAD_MB}MB`)
      message.error(error.message)
      option.onError?.(error)
      return
    }
    setUploading(true)
    try {
      await uploadFile(path, file)
      option.onSuccess?.({})
      message.success(`${file.name} 上传成功`)
      await Promise.all([openDirectory(path), loadFiles()])
    } catch (error) {
      message.error((error as Error).message)
      option.onError?.(error as Error)
    } finally {
      setUploading(false)
    }
  }

  async function createFolder() {
    const { name } = await folderForm.validateFields()
    setFolderSaving(true)
    try {
      await mkdir(path, name.trim())
      message.success('目录已创建')
      setFolderOpen(false)
      folderForm.resetFields()
      await openDirectory(path)
    } catch (error) {
      message.error((error as Error).message)
    } finally {
      setFolderSaving(false)
    }
  }

  async function removeTargets() {
    if (!deleteTargets.length) return
    setDeleting(true)
    try {
      await Promise.all(deleteTargets.map((entry) => deleteEntry(entry.path)))
      message.success(`已删除 ${deleteTargets.length} 项`)
      setDeleteTargets([])
      await Promise.all([openDirectory(path), loadFiles()])
    } catch (error) {
      message.error(`删除失败：${(error as Error).message}`)
    } finally {
      setDeleting(false)
    }
  }

  function openRename(targetPath: string, name: string) {
    setRenameTarget({ path: targetPath, name })
  }

  useEffect(() => {
    if (renameTarget) renameForm.setFieldsValue({ name: renameTarget.name })
  }, [renameForm, renameTarget])

  async function renameEntry() {
    if (!renameTarget) return
    const { name } = await renameForm.validateFields()
    const nextName = name.trim()
    if (nextName === renameTarget.name) {
      setRenameTarget(undefined)
      return
    }
    setRenameSaving(true)
    try {
      await moveEntry(renameTarget.path, joinPath(parentPath(renameTarget.path), nextName))
      message.success('重命名成功')
      setRenameTarget(undefined)
      await Promise.all([openDirectory(path), loadFiles()])
    } catch (error) {
      message.error((error as Error).message)
    } finally {
      setRenameSaving(false)
    }
  }

  function putOnClipboard(targetPath: string, name: string, isDir: boolean, mode: 'copy' | 'cut') {
    setClipboard([{ path: targetPath, name, isDir, mode }])
    message.success(mode === 'copy' ? '已复制到剪贴板' : '已剪切到剪贴板')
  }

  function putBatchOnClipboard(mode: 'copy' | 'cut') {
    if (!selectedEntries.length) return
    setClipboard(selectedEntries.map((entry) => ({
      path: entry.path, name: entry.name, isDir: entry.isDir, mode,
    })))
    message.success(`已${mode === 'copy' ? '复制' : '剪切'} ${selectedEntries.length} 项到剪贴板`)
  }

  function copyName(name: string, isDir: boolean, names = new Set(entries.map((entry) => entry.name.toLocaleLowerCase()))) {
    const dot = isDir ? -1 : name.lastIndexOf('.')
    const stem = dot > 0 ? name.slice(0, dot) : name
    const extension = dot > 0 ? name.slice(dot) : ''
    let candidate = `${stem} - 副本${extension}`
    let index = 2
    while (names.has(candidate.toLocaleLowerCase())) {
      candidate = `${stem} - 副本 (${index})${extension}`
      index += 1
    }
    return candidate
  }

  async function pasteClipboard() {
    if (!clipboard.length) return
    const names = new Set(entries.map((entry) => entry.name.toLocaleLowerCase()))
    const plans = clipboard.map((item) => {
      let targetName = item.name
      const targetExists = names.has(targetName.toLocaleLowerCase())
      if (targetExists && item.mode === 'copy') targetName = copyName(targetName, item.isDir, names)
      names.add(targetName.toLocaleLowerCase())
      return { item, targetName, targetExists }
    })
    if (plans.some(({ item, targetExists }) => targetExists && item.mode === 'cut')) {
      message.warning('当前目录存在同名项目，请先重命名或选择其他目录')
      return
    }
    setPasting(true)
    try {
      for (const { item, targetName } of plans) {
        const destination = joinPath(path, targetName)
        if (item.mode === 'copy') await copyEntry(item.path, destination)
        else await moveEntry(item.path, destination)
      }
      const isCut = clipboard[0]?.mode === 'cut'
      message.success(`${isCut ? '移动' : '复制'}成功，共 ${plans.length} 项`)
      if (isCut) setClipboard([])
      await Promise.all([openDirectory(path), loadFiles()])
    } catch (error) {
      message.error((error as Error).message)
    } finally {
      setPasting(false)
    }
  }

  function previewImage(url: string) {
    setPreviewURL(url)
  }

  function showFileDetail(entry: ManagedEntry) {
    setDetailTarget(entry)
  }

  function downloadEntries(targets: ManagedEntry[]) {
    const downloadable = targets.filter((entry) => !entry.isDir && entry.url)
    downloadable.forEach((entry) => {
      const link = document.createElement('a')
      link.href = new URL(entry.url!, window.location.origin).toString()
      link.download = entry.name
      link.rel = 'noopener'
      document.body.appendChild(link)
      link.click()
      link.remove()
    })
    if (!downloadable.length) message.warning('请选择文件后下载')
    else if (downloadable.length < targets.length) message.info('目录已跳过，仅下载选中的文件')
  }

  function toggleSelection(targetPath: string) {
    setSelectedPaths((paths) => paths.includes(targetPath)
      ? paths.filter((item) => item !== targetPath)
      : [...paths, targetPath])
  }

  function selectCard(event: React.MouseEvent, index: number, targetPath: string) {
    if (event.shiftKey && selectionAnchor !== undefined) {
      const start = Math.min(selectionAnchor, index)
      const end = Math.max(selectionAnchor, index)
      const range = pagedEntries.slice(start, end + 1).map((entry) => joinPath(path, entry.name))
      setSelectedPaths((paths) => Array.from(new Set([...paths, ...range])))
      setSelectionMode(true)
      return
    }
    if (event.ctrlKey || event.metaKey || selectionMode) {
      toggleSelection(targetPath)
      setSelectionAnchor(index)
      setSelectionMode(true)
    }
  }

  function beginMarquee(event: ReactPointerEvent<HTMLDivElement>) {
    const wrap = event.currentTarget
    if (event.pointerType !== 'mouse' || event.button !== 0 || !(event.target instanceof Element) ||
      !wrap.contains(event.target) ||
      event.target.closest('.file-manager-card, .ant-pagination, button, a, input, label')) return
    const bounds = wrap.getBoundingClientRect()
    const x = event.clientX - bounds.left + wrap.scrollLeft
    const y = event.clientY - bounds.top + wrap.scrollTop
    event.preventDefault()
    wrap.setPointerCapture(event.pointerId)
    const basePaths = event.ctrlKey || event.shiftKey ? selectedPaths : []
    if (!basePaths.length) setSelectedPaths([])
    setMarquee({ active: true, moved: false, startX: x, startY: y, x, y, basePaths })
  }

  function moveMarquee(event: ReactPointerEvent<HTMLDivElement>) {
    if (!marquee?.active) return
    const wrap = event.currentTarget
    const bounds = wrap.getBoundingClientRect()
    const x = event.clientX - bounds.left + wrap.scrollLeft
    const y = event.clientY - bounds.top + wrap.scrollTop
    const moved = marquee.moved || Math.abs(x - marquee.startX) > 3 || Math.abs(y - marquee.startY) > 3
    const left = Math.min(marquee.startX, x)
    const top = Math.min(marquee.startY, y)
    const right = Math.max(marquee.startX, x)
    const bottom = Math.max(marquee.startY, y)
    const hits = moved ? pagedEntries.flatMap((entry) => {
      const entryPath = joinPath(path, entry.name)
      const card = cardRefs.current.get(entryPath)
      if (!card) return []
      const cardBounds = card.getBoundingClientRect()
      const cardLeft = cardBounds.left - bounds.left + wrap.scrollLeft
      const cardTop = cardBounds.top - bounds.top + wrap.scrollTop
      const intersects = cardLeft < right && cardLeft + cardBounds.width > left &&
        cardTop < bottom && cardTop + cardBounds.height > top
      return intersects ? [entryPath] : []
    }) : []
    setSelectedPaths(Array.from(new Set([...marquee.basePaths, ...hits])))
    setMarquee({ ...marquee, moved, x, y })
  }

  function endMarquee(event: ReactPointerEvent<HTMLDivElement>) {
    if (!marquee?.active) return
    if (event.currentTarget.hasPointerCapture(event.pointerId)) event.currentTarget.releasePointerCapture(event.pointerId)
    if (marquee.moved) {
      setSelectionMode(true)
      const lastSelectedIndex = pagedEntries.findLastIndex((entry) => selectedPaths.includes(joinPath(path, entry.name)))
      if (lastSelectedIndex >= 0) setSelectionAnchor(lastSelectedIndex)
    }
    setMarquee(undefined)
  }

  const batchActionMenu: MenuProps = {
    items: [
      { key: 'copy', icon: <CopyOutlined />, label: '复制' },
      { key: 'cut', icon: <ScissorOutlined />, label: '剪切' },
      { key: 'download', icon: <DownloadOutlined />, label: '下载' },
      { type: 'divider' },
      { key: 'delete', icon: <DeleteOutlined />, label: '删除', danger: true },
    ],
    onClick: ({ key }) => {
      if (key === 'copy' || key === 'cut') putBatchOnClipboard(key)
      if (key === 'download') downloadEntries(selectedEntries)
      if (key === 'delete') setDeleteTargets(selectedEntries)
    },
  }

  function actionMenu(
    targetPath: string,
    name: string,
    isDir: boolean,
    url?: string,
    metadata?: { extension?: string; mimeType?: string; size?: number; modTime?: number; storageURI?: string },
  ): MenuProps {
    const imageURL = adminFilePreviewURL(metadata?.storageURI, url)
    const managedEntry: ManagedEntry = {
      path: targetPath, name, isDir, url, storageURI: metadata?.storageURI,
      extension: metadata?.extension, mimeType: metadata?.mimeType,
      size: metadata?.size || 0, modTime: metadata?.modTime,
    }
    const imageFile = !isDir && Boolean(url) && isImage(metadata?.extension, metadata?.mimeType)
    return {
      items: [
        ...(isDir ? [{ key: 'open', icon: <FolderOpenOutlined />, label: '打开目录' }] : []),
        ...(imageFile ? [{ key: 'preview', icon: <FileImageOutlined />, label: '查看图片' }] : []),
        { key: 'detail', icon: <InfoCircleOutlined />, label: isDir ? '目录详情' : '文件详情' },
        { key: 'rename', icon: <EditOutlined />, label: '重命名' },
        { key: 'copy', icon: <CopyOutlined />, label: '复制' },
        { key: 'cut', icon: <ScissorOutlined />, label: '剪切' },
        ...(url ? [{ key: 'url', icon: <LinkOutlined />, label: '复制文件地址' }] : []),
        ...(url ? [{ key: 'download', icon: <DownloadOutlined />, label: '下载文件' }] : []),
        { type: 'divider' as const },
        { key: 'delete', icon: <DeleteOutlined />, label: '删除', danger: true },
      ],
      onClick: ({ key }) => {
        if (key === 'open') {
          if (isDir) void openDirectory(targetPath)
        }
        if (key === 'preview' && imageURL) previewImage(imageURL)
        if (key === 'detail') showFileDetail(managedEntry)
        if (key === 'rename') openRename(targetPath, name)
        if (key === 'copy' || key === 'cut') putOnClipboard(targetPath, name, isDir, key)
        if (key === 'url' && url) void copyURL(url)
        if (key === 'download') downloadEntries([managedEntry])
        if (key === 'delete') setDeleteTargets([managedEntry])
      },
    }
  }

  async function loadTreeNode(key: string) {
    try {
      const result = await browse(key)
      updateTreeDirectory(result.path, result.entries)
    } catch (error) {
      message.error((error as Error).message)
    }
  }

  const fileColumns: ColumnsType<FileAsset> = [
    { title: 'ID', dataIndex: 'id', width: 70 },
    {
      title: '文件', dataIndex: 'name', width: 300,
      render: (name: string, row) => <Space size="middle">
        {isImage(row.extension, row.mime_type)
          ? <img
            src={adminFilePreviewURL(row.storage_uri, row.url)}
            alt=""
            loading="lazy"
            decoding="async"
            width={42}
            height={42}
            style={{ borderRadius: 6, cursor: 'zoom-in', objectFit: 'contain' }}
            onClick={() => previewImage(adminFilePreviewURL(row.storage_uri, row.url))}
          />
          : <FileImageOutlined style={{ color: '#1677ff', fontSize: 22 }} />}
        <div style={{ minWidth: 0 }}>
          <Typography.Text ellipsis={{ tooltip: name }} style={{ display: 'block', maxWidth: 210 }}>{name}</Typography.Text>
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>{row.extension || row.mime_type || '文件'}</Typography.Text>
        </div>
      </Space>,
    },
    { title: '存储路径', dataIndex: 'path', width: 330, render: (value: string) => <Typography.Text copyable={{ text: value }} code>{value}</Typography.Text> },
    { title: '大小', dataIndex: 'size', width: 110, render: formatSize },
    { title: '上传者', dataIndex: 'uploader', width: 120, render: (value: string) => value || '-' },
    {
      title: '操作', fixed: 'right', width: 130,
      render: (_, row) => <Space.Compact>
        <Button size="small" onClick={() => showFileDetail({
          path: row.path, name: row.name, isDir: false, size: row.size, modTime: row.created_at,
          extension: row.extension, mimeType: row.mime_type, url: row.url, storageURI: row.storage_uri,
        })}>详情</Button>
        <Dropdown menu={actionMenu(row.path, row.name, false, row.url, {
          extension: row.extension, mimeType: row.mime_type, size: row.size, modTime: row.created_at,
          storageURI: row.storage_uri,
        })} trigger={['click']}>
          <Button size="small" icon={<MoreOutlined />} aria-label={`操作 ${row.name}`} />
        </Dropdown>
      </Space.Compact>,
    },
  ]

  return <Space direction="vertical" size="large" style={{ width: '100%' }}>
    <div className="file-manager-page-header">
      <div>
        <Typography.Title level={4} style={{ margin: 0 }}>文件管理</Typography.Title>
        <Typography.Text type="secondary">统一管理后台上传文件；所有业务表单均从这里选择已上传资源。</Typography.Text>
      </div>
      <Button icon={<SettingOutlined />} onClick={() => void openSettings()}>配置</Button>
    </div>
    <Row gutter={[16, 16]}>
      <Col xs={24} sm={8}><Card size="small"><Statistic title="全部文件" value={total} prefix={<FileOutlined />} /></Card></Col>
      <Col xs={12} sm={8}><Card size="small"><Statistic title="当前目录文件" value={fileCount} prefix={<FileImageOutlined />} /></Card></Col>
      <Col xs={12} sm={8}><Card size="small"><Statistic title="当前子目录" value={directoryCount} prefix={<FolderOpenOutlined />} /></Card></Col>
    </Row>
    <Card
      styles={{ body: { paddingTop: 8 } }}
      title="目录与文件"
      extra={<Space wrap>
        {clipboard.length > 0 && <>
          <Tag
            color={clipboard[0]?.mode === 'copy' ? 'blue' : 'orange'}
            closable
            onClose={() => setClipboard([])}
          >
            {clipboard[0]?.mode === 'copy' ? '已复制' : '已剪切'}：
            {clipboard.length === 1 ? clipboard[0].name : `${clipboard.length} 项`}
          </Tag>
          <Button icon={<SnippetsOutlined />} loading={pasting} onClick={pasteClipboard}>粘贴到此处</Button>
        </>}
        <Button icon={<FolderAddOutlined />} onClick={() => setFolderOpen(true)}>新建目录</Button>
        <Upload multiple showUploadList={false} customRequest={onUpload}>
          <Button type="primary" loading={uploading} icon={<UploadOutlined />}>上传文件</Button>
        </Upload>
      </Space>}
    >
      <Tabs activeKey={activeTab} onChange={setActiveTab} items={[
        {
          key: 'directory', label: '目录浏览',
          children: <div className="file-manager-browser">
            <aside className="file-manager-tree-panel">
              <Typography.Text strong>目录树</Typography.Text>
              <Tree
                blockNode
                selectedKeys={[path]}
                expandedKeys={expandedKeys}
                treeData={treeData}
                loadData={(node) => loadTreeNode(String(node.key))}
                onExpand={(keys) => setExpandedKeys(keys)}
                onSelect={(keys) => { if (keys[0]) void openDirectory(String(keys[0])) }}
              />
            </aside>
            <section className="file-manager-directory">
              <div className="file-manager-directory-toolbar">
                <Breadcrumb items={[
                  { title: <a onClick={() => void openDirectory(ROOT_PATH)}>文件根目录</a> },
                  ...crumbs.map((crumb, index) => ({ title: <a onClick={() => void openDirectory(crumbs.slice(0, index + 1).join('/'))}>{crumb}</a> })),
                ]} />
                <Space wrap>
                  <Input.Search
                    allowClear
                    value={directoryQuery}
                    placeholder="搜索当前目录文件或文件夹"
                    style={{ width: 230 }}
                    onChange={(event) => {
                      setDirectoryQuery(event.target.value)
                      setDirectoryPage(1)
                      setSelectedPaths([])
                      setSelectionAnchor(undefined)
                    }}
                  />
                  {selectionMode && <>
                    <Checkbox
                      indeterminate={selectedPaths.length > 0 && selectedPaths.length < pagedEntries.length}
                      checked={pagedEntries.length > 0 && selectedPaths.length === pagedEntries.length}
                      onChange={(event) => setSelectedPaths(event.target.checked
                        ? pagedEntries.map((entry) => joinPath(path, entry.name))
                        : [])}
                    >本页全选</Checkbox>
                    <Typography.Text type="secondary">已选 {selectedPaths.length} 项</Typography.Text>
                    <Dropdown menu={batchActionMenu} trigger={['click']} disabled={!selectedPaths.length}>
                      <Button icon={<MoreOutlined />}>选择操作</Button>
                    </Dropdown>
                  </>}
                  <Button
                    type={selectionMode ? 'primary' : 'default'}
                    onClick={() => {
                      setSelectionMode((enabled) => !enabled)
                      setSelectedPaths([])
                      setSelectionAnchor(undefined)
                    }}
                  >{selectionMode ? '退出批量' : '批量操作'}</Button>
                  <Button icon={<ReloadOutlined />} loading={directoryLoading} onClick={() => void openDirectory(path)}>刷新</Button>
                </Space>
              </div>
              <div
                ref={gridWrapRef}
                className={`file-manager-grid-wrap${marquee?.active ? ' is-selecting' : ''}`}
                aria-busy={directoryLoading}
                onPointerDown={beginMarquee}
                onPointerMove={moveMarquee}
                onPointerUp={endMarquee}
                onPointerCancel={endMarquee}
              >
                {filteredEntries.length ? <div className="file-manager-grid">
                  {pagedEntries.map((entry, index) => {
                    const targetPath = joinPath(path, entry.name)
                    const managedEntry: ManagedEntry = {
                      path: targetPath, name: entry.name, isDir: entry.is_dir, size: entry.size,
                      modTime: entry.mod_time, extension: entry.extension, mimeType: entry.mime_type, url: entry.url,
                      storageURI: entry.storage_uri,
                    }
                    const selected = selectedPaths.includes(targetPath)
                    return <Dropdown
                      key={`${entry.is_dir ? 'directory' : 'file'}-${entry.name}`}
                      menu={actionMenu(targetPath, entry.name, entry.is_dir, entry.url, {
                        extension: entry.extension,
                        mimeType: entry.mime_type,
                        size: entry.size,
                        modTime: entry.mod_time,
                        storageURI: entry.storage_uri,
                      })}
                      trigger={['contextMenu']}
                    >
                      <div
                        ref={(node) => {
                          if (node) cardRefs.current.set(targetPath, node)
                          else cardRefs.current.delete(targetPath)
                        }}
                        className={`file-manager-card${selected ? ' is-selected' : ''}`}
                        role="button"
                        tabIndex={0}
                        title={`${entry.name}（右键查看更多与操作）`}
                        onClick={(event) => selectCard(event, index, targetPath)}
                        onDoubleClick={() => {
                          if (selectionMode) return
                          if (entry.is_dir) void openDirectory(targetPath)
                          else if (entry.url && isImage(entry.extension, entry.mime_type)) previewImage(adminFilePreviewURL(entry.storage_uri, entry.url))
                          else showFileDetail(managedEntry)
                        }}
                        onKeyDown={(event) => {
                          if (event.key !== 'Enter') return
                          if (selectionMode) {
                            toggleSelection(targetPath)
                            return
                          }
                          if (entry.is_dir) void openDirectory(targetPath)
                          else if (entry.url && isImage(entry.extension, entry.mime_type)) previewImage(adminFilePreviewURL(entry.storage_uri, entry.url))
                          else showFileDetail(managedEntry)
                        }}
                      >
                        {selectionMode && <Checkbox
                          className="file-manager-card-check"
                          checked={selected}
                          onClick={(event) => event.stopPropagation()}
                          onChange={() => {
                            toggleSelection(targetPath)
                            setSelectionAnchor(index)
                          }}
                        />}
                        <div className={`file-manager-card-preview${entry.is_dir ? ' is-directory' : ''}`}>
                          {entry.is_dir
                            ? <FolderOpenOutlined />
                            : isImage(entry.extension, entry.mime_type) && entry.url
                              ? <img
                                src={adminFilePreviewURL(entry.storage_uri, entry.url)}
                                alt=""
                                loading="lazy"
                                decoding="async"
                                style={{
                                  display: 'block',
                                  width: 'auto',
                                  height: 'auto',
                                  maxWidth: '100%',
                                  maxHeight: '100%',
                                  objectFit: 'contain',
                                }}
                              />
                              : <FileOutlined />}
                        </div>
                        <Typography.Text ellipsis={{ tooltip: entry.name }} className="file-manager-card-name">{entry.name}</Typography.Text>
                      </div>
                    </Dropdown>
                  })}
                </div> : <Empty
                  image={Empty.PRESENTED_IMAGE_SIMPLE}
                  description={directoryLoading ? '正在加载文件…' : directoryQuery ? '当前目录没有匹配项目' : '当前目录暂无文件'}
                />}
                {marquee?.active && marquee.moved && <div
                  className="file-manager-marquee"
                  style={{
                    left: Math.min(marquee.startX, marquee.x),
                    top: Math.min(marquee.startY, marquee.y),
                    width: Math.abs(marquee.x - marquee.startX),
                    height: Math.abs(marquee.y - marquee.startY),
                  }}
                />}
                {filteredEntries.length > DIRECTORY_PAGE_SIZE && <div className="file-manager-pagination">
                  <Pagination
                    current={directoryPage}
                    pageSize={directoryPageSize}
                    total={filteredEntries.length}
                    showSizeChanger
                    pageSizeOptions={[20, 40, 80, 120]}
                    showTotal={(count) => `共 ${count} 项`}
                    onChange={(nextPage, nextSize) => {
                      setDirectoryPage(nextSize !== directoryPageSize ? 1 : nextPage)
                      setDirectoryPageSize(nextSize)
                      setSelectedPaths([])
                      setSelectionAnchor(undefined)
                    }}
                  />
                </div>}
              </div>
            </section>
          </div>,
        },
        {
          key: 'all', label: '全部文件',
          children: <Space direction="vertical" size="middle" style={{ width: '100%' }}>
            <Space wrap style={{ width: '100%', justifyContent: 'space-between' }}>
              <Input.Search allowClear placeholder="搜索文件名或路径" style={{ width: 'min(100%, 320px)' }} onSearch={(value) => { setPage(1); setQuery(value.trim()) }} />
              <Button icon={<ReloadOutlined />} onClick={loadFiles}>刷新</Button>
            </Space>
            <Table rowKey="id" loading={filesLoading} columns={fileColumns} dataSource={files} scroll={{ x: 1050 }} pagination={{
              current: page, pageSize, total, showSizeChanger: true, showTotal: (count) => `共 ${count} 个文件`,
              onChange: (nextPage, nextSize) => { setPage(nextSize !== pageSize ? 1 : nextPage); setPageSize(nextSize) },
            }} />
          </Space>,
        },
      ]} />
    </Card>
    <Image.PreviewGroup
      items={previewURL ? [previewURL] : []}
      preview={{
        visible: Boolean(previewURL),
        onVisibleChange: (visible) => { if (!visible) setPreviewURL(undefined) },
      }}
    />
    <Modal
      title="文件存储与访问配置"
      open={settingsOpen}
      width={760}
      confirmLoading={settingsSaving}
      okText="保存配置"
      cancelText="取消"
      onOk={() => void saveSettings()}
      onCancel={() => { if (!settingsSaving) setSettingsOpen(false) }}
      closable={!settingsSaving}
      maskClosable={!settingsSaving}
    >
      <Form
        form={settingsForm}
        layout="vertical"
        initialValues={DEFAULT_FILE_SETTINGS}
        disabled={settingsLoading}
        requiredMark="optional"
      >
        <Card size="small" title="本地环境" className="file-settings-card">
          <Row gutter={16}>
            <Col xs={24} md={12}>
              <Form.Item
                name="file_public_path"
                label="访问路径前缀"
                rules={[
                  { required: true, message: '请输入访问路径前缀' },
                  { pattern: /^\/(?!api(?:\/|$))[a-zA-Z0-9/_-]+$/, message: '例如 /static/files 或 /media' },
                ]}
              >
                <Input placeholder="/static/files" />
              </Form.Item>
            </Col>
            <Col xs={24} md={12}>
              <Form.Item name="file_public_url" label="公共基础 URL" rules={[{ type: 'url', message: '请输入完整 HTTP(S) 地址' }]}>
                <Input placeholder="https://files.example.com" />
              </Form.Item>
            </Col>
          </Row>
        </Card>
        <Card size="small" title="OSS" className="file-settings-card">
          <Row gutter={16}>
            <Col xs={24} md={8}><Form.Item name="oss_bucket" label="Bucket"><Input placeholder="starpleats-assets" /></Form.Item></Col>
            <Col xs={24} md={16}><Form.Item name="oss_public_url" label="公共基础 URL" rules={[{ type: 'url', message: '请输入完整 HTTP(S) 地址' }]}><Input placeholder="https://bucket.oss.example.com" /></Form.Item></Col>
          </Row>
        </Card>
        <Card size="small" title="CDN" className="file-settings-card">
          <Form.Item name="cdn_public_url" label="公共基础 URL" rules={[{ type: 'url', message: '请输入完整 HTTP(S) 地址' }]}>
            <Input placeholder="https://cdn.example.com/assets" />
          </Form.Item>
        </Card>
        <Typography.Text type="secondary">本地、OSS 与 CDN 配置彼此独立，可同时启用；系统按文件的 local://、oss:// 或 cdn:// 地址选择对应访问配置。</Typography.Text>
      </Form>
    </Modal>
    <Modal
      title={deleteTargets.length === 1 ? `删除“${deleteTargets[0].name}”？` : `删除选中的 ${deleteTargets.length} 项？`}
      open={deleteTargets.length > 0}
      confirmLoading={deleting}
      okText="删除"
      cancelText="取消"
      okButtonProps={{ danger: true }}
      closable={!deleting}
      maskClosable={!deleting}
      onOk={() => void removeTargets()}
      onCancel={() => { if (!deleting) setDeleteTargets([]) }}
    >
      <Typography.Text>
        {deleteTargets.some((entry) => entry.isDir)
          ? '选中的目录及其中所有文件将从服务器永久移除。'
          : '选中的文件将从服务器永久移除。'}
      </Typography.Text>
    </Modal>
    <Modal
      title={detailTarget?.isDir ? '目录详情' : '文件详情'}
      open={Boolean(detailTarget)}
      footer={<Button onClick={() => setDetailTarget(undefined)}>关闭</Button>}
      onCancel={() => setDetailTarget(undefined)}
    >
      {detailTarget && <Descriptions bordered column={1} size="small">
        <Descriptions.Item label="名称">{detailTarget.name}</Descriptions.Item>
        <Descriptions.Item label="类型">
          {detailTarget.isDir ? '目录' : detailTarget.extension || detailTarget.mimeType || '文件'}
        </Descriptions.Item>
        {!detailTarget.isDir && <Descriptions.Item label="大小">{formatSize(detailTarget.size)}</Descriptions.Item>}
        <Descriptions.Item label="修改时间">
          {detailTarget.modTime ? new Date(detailTarget.modTime * 1000).toLocaleString() : '-'}
        </Descriptions.Item>
        <Descriptions.Item label="存储路径">
          <Typography.Text copyable={{ text: detailTarget.path }}>{detailTarget.path}</Typography.Text>
        </Descriptions.Item>
        {detailTarget.url && <Descriptions.Item label="文件地址">
          <Space direction="vertical" size="small" style={{ width: '100%' }}>
            <Typography.Text className="file-manager-detail-url">
              {new URL(detailTarget.url, window.location.origin).toString()}
            </Typography.Text>
            <Space wrap>
              <Button size="small" icon={<LinkOutlined />} onClick={() => void copyURL(detailTarget.url!)}>复制文件地址</Button>
              <Button size="small" icon={<DownloadOutlined />} onClick={() => downloadEntries([detailTarget])}>下载文件</Button>
            </Space>
          </Space>
        </Descriptions.Item>}
      </Descriptions>}
    </Modal>
    <Modal title="新建目录" open={folderOpen} confirmLoading={folderSaving} okText="创建" cancelText="取消" onOk={createFolder} onCancel={() => { setFolderOpen(false); folderForm.resetFields() }}>
      <Form form={folderForm} layout="vertical" preserve={false}>
        <Form.Item name="name" label="目录名称" rules={[
          { required: true, whitespace: true, message: '请输入目录名称' },
          { pattern: /^[^\\/:*?"<>|]+$/, message: '目录名不能包含 \\ / : * ? " < > |' },
        ]}>
          <Input autoFocus maxLength={100} placeholder="例如：products" />
        </Form.Item>
        <Typography.Text type="secondary">创建位置：{path === ROOT_PATH ? '文件根目录' : path}</Typography.Text>
      </Form>
    </Modal>
    <Modal
      title="重命名"
      open={Boolean(renameTarget)}
      confirmLoading={renameSaving}
      okText="保存"
      cancelText="取消"
      onOk={renameEntry}
      onCancel={() => { setRenameTarget(undefined); renameForm.resetFields() }}
    >
      <Form form={renameForm} layout="vertical" preserve={false}>
        <Form.Item name="name" label="新名称" rules={[
          { required: true, whitespace: true, message: '请输入名称' },
          { pattern: /^[^\\/:*?"<>|]+$/, message: '名称不能包含 \\ / : * ? " < > |' },
        ]}>
          <Input autoFocus maxLength={255} onPressEnter={() => void renameEntry()} />
        </Form.Item>
      </Form>
    </Modal>
  </Space>
}
