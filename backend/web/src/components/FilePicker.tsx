// 文件选择器：弹窗 + 文件管理器目录树
import { useCallback, useMemo, useState, type Key } from 'react'
import {
  Breadcrumb,
  Button,
  Checkbox,
  Empty,
  Input,
  Modal,
  Pagination,
  Space,
  Tooltip,
  Tree,
  Typography,
  Upload,
  message,
} from 'antd'
import type { DataNode } from 'antd/es/tree'
import type { UploadProps } from 'antd'
import {
  DeleteOutlined,
  EditOutlined,
  FileImageOutlined,
  InboxOutlined,
  UploadOutlined,
} from '@ant-design/icons'
import { browse, deleteEntry, deleteFile, listFiles, mkdir, moveEntry, uploadFile, type FileAsset, type FSEntry } from '../api/file'
import { adminFilePreviewURL } from '../lib/fileUrl'
import './FilePicker.css'

interface BaseProps {
  accept?: string
  // 限制最大尺寸 MB；为 0 表示不限制
  maxSize?: number
  buttonOnly?: boolean
  buttonText?: string
  // 多选时可选文件数量上限；不传表示不限制
  maxCount?: number
}

interface SingleProps extends BaseProps {
  multiple?: false
  value?: string
  onChange?: (url: string) => void
}

interface MultipleProps extends BaseProps {
  multiple: true
  value?: string[]
  onChange?: (urls: string[]) => void
}

type Props = SingleProps | MultipleProps
type UploadRequestOption = Parameters<NonNullable<UploadProps['customRequest']>>[0]
type PickerFile = {
  key: string
  path: string
  name: string
  url: string
  publicUrl: string
  size: number
  extension?: string
  mimeType?: string
  id?: number
}

const ROOT_PATH = '.'

function joinPath(parent: string, name: string) {
  return parent === ROOT_PATH ? name : `${parent}/${name}`
}

function parentPath(path: string) {
  const separator = path.lastIndexOf('/')
  return separator < 0 ? ROOT_PATH : path.slice(0, separator)
}

function formatSize(bytes: number) {
  if (!bytes) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB']
  const unit = Math.min(Math.floor(Math.log(bytes) / Math.log(1024)), units.length - 1)
  return `${(bytes / 1024 ** unit).toFixed(unit ? 1 : 0)} ${units[unit]}`
}

function isImage(extension?: string, mimeType?: string) {
  return Boolean(mimeType?.startsWith('image/') || extension?.match(/^(png|jpe?g|gif|webp|svg|ico)$/i))
}

function supportsAccept(file: PickerFile, accept?: string) {
  if (!accept) return true
  const tokens = accept.split(',').map((item) => item.trim().toLowerCase()).filter(Boolean)
  if (!tokens.length) return true
  const extension = file.extension?.toLowerCase() || file.name.split('.').pop()?.toLowerCase() || ''
  const mimeType = file.mimeType?.toLowerCase() || ''
  return tokens.some((token) => (
    token.startsWith('.') ? `.${extension}` === token
      : token.endsWith('/*') ? mimeType.startsWith(token.slice(0, -1))
        : token === mimeType
  ))
}

function pathFromURL(url: string) {
  try {
    if (url.toLowerCase().startsWith('local://')) return parentPath(decodeURIComponent(url.slice('local://'.length)))
    const pathname = new URL(url, window.location.origin).pathname
    const prefix = '/static/files/'
    if (!pathname.startsWith(prefix)) return ROOT_PATH
    return parentPath(decodeURIComponent(pathname.slice(prefix.length)))
  } catch {
    return ROOT_PATH
  }
}

function filesToNodes(path: string, entries: FSEntry[]): DataNode[] {
  return entries.filter((entry) => entry.is_dir).map((entry) => ({
    key: joinPath(path, entry.name),
    title: entry.name,
    isLeaf: false,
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

export default function FilePicker(props: Props) {
  const { accept, maxSize = 50, buttonOnly = false, buttonText = '选择', maxCount } = props
  const multiple = props.multiple === true
  const [open, setOpen] = useState(false)
  const [path, setPath] = useState(ROOT_PATH)
  const [entries, setEntries] = useState<FSEntry[]>([])
  const [treeData, setTreeData] = useState<DataNode[]>(initialTree)
  const [expandedKeys, setExpandedKeys] = useState<Key[]>([ROOT_PATH])
  const [loading, setLoading] = useState(false)
  const [selectedURLs, setSelectedURLs] = useState<string[]>([])
  const [flatMode, setFlatMode] = useState(false)
  const [flatRows, setFlatRows] = useState<FileAsset[]>([])
  const [total, setTotal] = useState(0)
  const [page, setPage] = useState(1)
  const [size, setSize] = useState(20)
  const [query, setQuery] = useState('')
  const [renameTarget, setRenameTarget] = useState<PickerFile>()
  const [renameName, setRenameName] = useState('')
  const [renameSaving, setRenameSaving] = useState(false)
  const [deleteTarget, setDeleteTarget] = useState<PickerFile>()
  const [deleting, setDeleting] = useState(false)

  const currentValues = useMemo(() => (
    Array.isArray(props.value) ? props.value : props.value ? [props.value] : []
  ), [props.value])

  const updateTreeDirectory = useCallback((directory: string, directoryEntries: FSEntry[]) => {
    const children = filesToNodes(directory, directoryEntries)
    setTreeData((nodes) => replaceTreeChildren(nodes, directory, children))
  }, [])

  const goDir = useCallback(async (nextPath: string) => {
    setLoading(true)
    try {
      const result = await browse(nextPath)
      setPath(result.path)
      setEntries(result.entries)
      setFlatMode(false)
      updateTreeDirectory(result.path, result.entries)
    } catch (error) {
      message.error((error as Error).message)
    } finally {
      setLoading(false)
    }
  }, [updateTreeDirectory])

  async function loadFlat(nextPage = page, nextSize = size, nextQuery = query) {
    setLoading(true)
    try {
      const result = await listFiles({ page: nextPage, size: nextSize, q: nextQuery })
      setFlatRows(result.list)
      setTotal(result.total)
    } catch (error) {
      message.error((error as Error).message)
    } finally {
      setLoading(false)
    }
  }

  async function prepareDirectory(targetPath: string) {
    const segments = targetPath === ROOT_PATH ? [] : targetPath.split('/')
    const paths = [ROOT_PATH, ...segments.map((_, index) => segments.slice(0, index + 1).join('/'))]
    let nextTree = initialTree()
    let currentResult = await browse(ROOT_PATH)
    nextTree = replaceTreeChildren(nextTree, ROOT_PATH, filesToNodes(ROOT_PATH, currentResult.entries))
    for (const directory of paths.slice(1)) {
      currentResult = await browse(directory)
      nextTree = replaceTreeChildren(nextTree, directory, filesToNodes(directory, currentResult.entries))
    }
    setTreeData(nextTree)
    setPath(currentResult.path)
    setEntries(currentResult.entries)
    setExpandedKeys(paths)
  }

  async function openPicker() {
    const initialSelection = multiple ? currentValues : currentValues.slice(0, 1)
    const initialPath = initialSelection[0] ? pathFromURL(initialSelection[0]) : path
    setSelectedURLs(initialSelection)
    setQuery('')
    setPage(1)
    setFlatMode(false)
    setOpen(true)
    setLoading(true)
    try {
      await prepareDirectory(initialPath)
    } catch (error) {
      message.error((error as Error).message)
    } finally {
      setLoading(false)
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

  async function onUpload(option: UploadRequestOption) {
    const file = option.file as File
    if (maxSize > 0 && file.size > maxSize * 1024 * 1024) {
      const error = new Error(`文件超过 ${maxSize}MB`)
      message.error(error.message)
      option.onError?.(error)
      return
    }
    try {
      const uploaded = await uploadFile(path, file)
      option.onSuccess?.({})
      message.success(`${file.name} 已上传`)
      await goDir(path)
      selectFile(uploaded.storage_uri || uploaded.url)
    } catch (error) {
      message.error((error as Error).message)
      option.onError?.(error as Error)
    }
  }

  async function createDir() {
    const name = window.prompt('目录名')?.trim()
    if (!name) return
    try {
      await mkdir(path, name)
      message.success('已创建目录')
      await goDir(path)
    } catch (error) {
      message.error((error as Error).message)
    }
  }

  function selectFile(url: string) {
    setSelectedURLs((previous) => {
      if (previous.includes(url)) return multiple ? previous.filter((item) => item !== url) : previous
      if (!multiple) return [url]
      if (maxCount && previous.length >= maxCount) {
        message.warning(`最多选择 ${maxCount} 个文件`)
        return previous
      }
      return [...previous, url]
    })
  }

  function confirmSelection() {
    if (!selectedURLs.length) return
    if (props.multiple) props.onChange?.(selectedURLs)
    else props.onChange?.(selectedURLs[0])
    setOpen(false)
  }

  async function refreshFiles() {
    if (flatMode) await loadFlat()
    else await goDir(path)
  }

  async function removeFile() {
    if (!deleteTarget) return
    setDeleting(true)
    try {
      if (deleteTarget.id) await deleteFile(deleteTarget.id)
      else await deleteEntry(deleteTarget.path)
      setSelectedURLs((previous) => previous.filter((url) => url !== deleteTarget.url))
      message.success('已删除')
      setDeleteTarget(undefined)
      await refreshFiles()
    } catch (error) {
      message.error((error as Error).message)
    } finally {
      setDeleting(false)
    }
  }

  function openRename(file: PickerFile) {
    setRenameTarget(file)
    setRenameName(file.name)
  }

  async function renameFile() {
    if (!renameTarget) return
    const nextName = renameName.trim()
    if (!nextName || /[\\/:*?"<>|]/.test(nextName)) {
      message.warning('请输入有效的文件名')
      return
    }
    if (nextName === renameTarget.name) {
      setRenameTarget(undefined)
      return
    }
    const destination = joinPath(parentPath(renameTarget.path), nextName)
    setRenameSaving(true)
    try {
      await moveEntry(renameTarget.path, destination)
      const nextURL = `local://${destination}`
      setSelectedURLs((previous) => previous.map((url) => url === renameTarget.url ? nextURL : url))
      message.success('重命名成功')
      setRenameTarget(undefined)
      await refreshFiles()
    } catch (error) {
      message.error((error as Error).message)
    } finally {
      setRenameSaving(false)
    }
  }

  const crumbs = path === ROOT_PATH ? [] : path.split('/')
  const files: PickerFile[] = flatMode
    ? flatRows.map((row) => ({ key: String(row.id), path: row.path, name: row.name, url: row.storage_uri || row.url, publicUrl: adminFilePreviewURL(row.storage_uri, row.url), size: row.size, extension: row.extension, mimeType: row.mime_type, id: row.id }))
    : entries.filter((entry) => !entry.is_dir).map((entry) => ({
      key: entry.name,
      path: joinPath(path, entry.name),
      name: entry.name,
      url: entry.storage_uri || entry.url || '',
      publicUrl: adminFilePreviewURL(entry.storage_uri, entry.url),
      size: entry.size,
      extension: entry.extension,
      mimeType: entry.mime_type,
    }))

  return <>
    {buttonOnly ? (
      <Button icon={<UploadOutlined />} onClick={() => void openPicker()}>{buttonText}</Button>
    ) : (
      <Space.Compact style={{ width: '100%' }}>
        <Input
          value={multiple ? (currentValues.length ? `已选择 ${currentValues.length} 个文件` : '') : props.value}
          placeholder="点击选择文件"
          readOnly
          onClick={() => void openPicker()}
        />
        <Button onClick={() => void openPicker()}>{buttonText}</Button>
      </Space.Compact>
    )}
    <Modal
      title="文件选择器"
      open={open}
      onCancel={() => setOpen(false)}
      width={1040}
      className="file-picker-modal"
      styles={{ body: { padding: 0 } }}
      footer={<Space>
        <Typography.Text type="secondary">已选 {selectedURLs.length}{maxCount ? ` / ${maxCount}` : ''} 个文件</Typography.Text>
        <Button onClick={() => setOpen(false)}>取消</Button>
        <Button type="primary" disabled={!selectedURLs.length} onClick={confirmSelection}>确认选择</Button>
      </Space>}
    >
      <div className="file-picker-layout">
        <aside className="file-picker-tree-panel">
          <Typography.Text strong>目录树</Typography.Text>
          <Tree
            blockNode
            selectedKeys={flatMode ? [] : [path]}
            expandedKeys={expandedKeys}
            treeData={treeData}
            loadData={(node) => loadTreeNode(String(node.key))}
            onExpand={(keys) => setExpandedKeys(keys)}
            onSelect={(keys) => { if (keys[0]) void goDir(String(keys[0])) }}
          />
        </aside>
        <section className="file-picker-main">
          <div className="file-picker-toolbar">
            <Breadcrumb items={[
              { title: <a onClick={() => void goDir(ROOT_PATH)}>根目录</a> },
              ...crumbs.map((crumb, index) => ({ title: <a onClick={() => void goDir(crumbs.slice(0, index + 1).join('/'))}>{crumb}</a> })),
            ]} />
            <Space wrap>
              <Input.Search
                allowClear
                placeholder="搜索文件名或路径"
                style={{ width: 210 }}
                onSearch={(value) => {
                  const nextQuery = value.trim()
                  setQuery(nextQuery)
                  setPage(1)
                  if (nextQuery) {
                    setFlatMode(true)
                    void loadFlat(1, size, nextQuery)
                  }
                  else void goDir(path)
                }}
              />
              <Button onClick={() => void createDir()}>新建目录</Button>
              <Upload accept={accept} showUploadList={false} customRequest={onUpload}>
                <Button type="primary" icon={<UploadOutlined />}>上传</Button>
              </Upload>
            </Space>
          </div>
          <Upload.Dragger
            className="file-picker-dropzone"
            accept={accept}
            multiple
            showUploadList={false}
            openFileDialogOnClick={false}
            customRequest={onUpload}
          >
            <div className="file-picker-drop-hint"><InboxOutlined /> 拖拽文件到此区域自动上传</div>
            <div className="file-picker-content">
              {files.length ? <div className="file-picker-grid">
              {files.map((file) => {
                const selected = selectedURLs.includes(file.url)
                const accepted = supportsAccept(file, accept)
                return <Tooltip key={file.key} title={accepted ? file.name : '该文件类型不符合当前选择限制'}>
                  <div
                    className={`file-picker-card${selected ? ' is-selected' : ''}${accepted ? '' : ' is-disabled'}`}
                    role="button"
                    tabIndex={accepted ? 0 : -1}
                    onClick={() => { if (accepted) selectFile(file.url) }}
                    onKeyDown={(event) => {
                      if (accepted && (event.key === 'Enter' || event.key === ' ')) {
                        event.preventDefault()
                        selectFile(file.url)
                      }
                    }}
                  >
                    <Checkbox checked={selected} className="file-picker-card-check" />
                    {isImage(file.extension, file.mimeType)
                      ? <img className="file-picker-card-preview" src={file.publicUrl} alt="" loading="lazy" decoding="async" />
                      : <div className="file-picker-card-file"><FileImageOutlined /></div>}
                    <Typography.Text ellipsis={{ tooltip: file.name }} className="file-picker-card-name">{file.name}</Typography.Text>
                    <Typography.Text type="secondary" className="file-picker-card-meta">{formatSize(file.size)}</Typography.Text>
                    <Space.Compact className="file-picker-card-actions">
                      <Button
                        type="text"
                        size="small"
                        icon={<EditOutlined />}
                        aria-label={`重命名 ${file.name}`}
                        onClick={(event) => { event.stopPropagation(); openRename(file) }}
                      />
                      <Button
                        type="text"
                        danger
                        size="small"
                        icon={<DeleteOutlined />}
                        aria-label={`删除 ${file.name}`}
                        onClick={(event) => { event.stopPropagation(); setDeleteTarget(file) }}
                      />
                    </Space.Compact>
                  </div>
                </Tooltip>
              })}
              </div> : <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={loading ? '正在加载文件…' : '当前目录暂无文件'} />}
            </div>
          </Upload.Dragger>
          {flatMode && <div className="file-picker-pagination">
            <Pagination
              current={page}
              pageSize={size}
              total={total}
              size="small"
              showSizeChanger
              showTotal={(count) => `共 ${count} 个文件`}
              onChange={(nextPage, nextSize) => {
                const targetPage = nextSize !== size ? 1 : nextPage
                setPage(targetPage)
                setSize(nextSize)
                void loadFlat(targetPage, nextSize, query)
              }}
            />
          </div>}
        </section>
      </div>
    </Modal>
    <Modal
      title="重命名文件"
      open={Boolean(renameTarget)}
      confirmLoading={renameSaving}
      okText="保存"
      cancelText="取消"
      onOk={() => void renameFile()}
      onCancel={() => { if (!renameSaving) setRenameTarget(undefined) }}
    >
      <Input
        autoFocus
        maxLength={255}
        value={renameName}
        onChange={(event) => setRenameName(event.target.value)}
        onPressEnter={() => void renameFile()}
      />
    </Modal>
    <Modal
      title={`删除“${deleteTarget?.name || ''}”？`}
      open={Boolean(deleteTarget)}
      confirmLoading={deleting}
      okText="删除"
      cancelText="取消"
      okButtonProps={{ danger: true }}
      onOk={() => void removeFile()}
      onCancel={() => { if (!deleting) setDeleteTarget(undefined) }}
    >
      <Typography.Text>该文件将从服务器永久移除。</Typography.Text>
    </Modal>
  </>
}
