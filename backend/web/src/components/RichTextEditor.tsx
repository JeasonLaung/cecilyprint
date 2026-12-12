import {
  AlignCenterOutlined, AlignLeftOutlined, AlignRightOutlined, BoldOutlined, ClearOutlined,
  CodeOutlined, EyeOutlined, FormatPainterOutlined, ItalicOutlined, LinkOutlined,
  OrderedListOutlined, PictureOutlined, RedoOutlined, TableOutlined, UnderlineOutlined,
  UndoOutlined, UnorderedListOutlined, VerticalAlignBottomOutlined, VerticalAlignMiddleOutlined,
  VerticalAlignTopOutlined, VideoCameraOutlined, DeleteOutlined,
} from '@ant-design/icons'
import {
  Button, Divider, Input, InputNumber, Modal, Radio, Select, Space, Switch, Tooltip, Typography,
} from 'antd'
import { useEffect, useRef, useState, type CSSProperties } from 'react'
import FilePicker from './FilePicker'
import { publicFileURL } from '../lib/fileUrl'

interface Props {
  value?: string
  onChange?: (html: string) => void
  placeholder?: string
  minHeight?: number
  disabled?: boolean
}

type MediaType = 'image' | 'video'
type MediaSource = 'file' | 'url' | 'iframe'
type SizeUnit = 'px' | '%'
type TableSelection = { table: HTMLTableElement; cell: HTMLTableCellElement }
type ImageSelection = { image: HTMLImageElement; width: number; height: number; naturalWidth: number; naturalHeight: number }
type ImageSelectionBounds = { left: number; top: number; width: number; height: number }
type ImageResizeDirection = 'nw' | 'n' | 'ne' | 'e' | 'se' | 's' | 'sw' | 'w'
type ImageDisplay = 'block' | 'inline'
type ImageAlignment = 'left' | 'center' | 'right'
type PaintedFormat = Record<string, string>
type ResizeState =
  | { type: 'column'; table: HTMLTableElement; column: number; startX: number; leftWidth: number; rightWidth: number }
  | { type: 'row'; row: HTMLTableRowElement; startY: number; height: number }
  | { type: 'image'; image: HTMLImageElement; direction: ImageResizeDirection; startX: number; startY: number; width: number; ratio: number }

type CommandButtonProps = {
  title: string
  icon: React.ReactNode
  command: string
  disabled?: boolean
  run: (command: string) => void
}

function escapeAttribute(value: string) {
  return value.replace(/&/g, '&amp;').replace(/"/g, '&quot;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
}

function escapeHTML(value: string) {
  return value.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
}

function iframeURL(value: string) {
  const input = value.trim()
  const template = document.createElement('template')
  template.innerHTML = input
  const source = input.startsWith('<') ? template.content.querySelector('iframe')?.getAttribute('src') : input
  if (!source) return ''
  try {
    const url = new URL(source)
    return url.protocol === 'https:' ? url.href : ''
  } catch {
    return ''
  }
}

function videoEmbedURL(value: string) {
  try {
    const url = new URL(value.trim())
    if (url.protocol !== 'https:' && url.protocol !== 'http:') return ''
    const host = url.hostname.toLowerCase().replace(/^www\./, '')
    const parts = url.pathname.split('/').filter(Boolean)
    if (host === 'youtu.be' || host === 'youtube.com' || host === 'm.youtube.com' || host === 'music.youtube.com' || host === 'youtube-nocookie.com') {
      const id = host === 'youtu.be' ? parts[0] : url.pathname === '/watch' ? url.searchParams.get('v') : ['embed', 'shorts', 'live'].includes(parts[0]) ? parts[1] : ''
      return id && /^[a-zA-Z0-9_-]+$/.test(id) ? `https://www.youtube-nocookie.com/embed/${id}` : ''
    }
    if (host === 'vimeo.com' || host === 'player.vimeo.com') {
      const id = host === 'player.vimeo.com' && parts[0] === 'video' ? parts[1] : parts[0]
      if (!id || !/^\d+$/.test(id)) return ''
      const hash = url.searchParams.get('h') || (host === 'vimeo.com' ? parts[1] : '')
      return `https://player.vimeo.com/video/${id}${hash && /^[a-zA-Z0-9]+$/.test(hash) ? `?h=${hash}` : ''}`
    }
    if (host === 'dailymotion.com' || host === 'dai.ly') {
      const id = host === 'dai.ly' ? parts[0] : parts[0] === 'video' || (parts[0] === 'embed' && parts[1] === 'video') ? parts[parts[0] === 'embed' ? 2 : 1] : ''
      return id && /^[a-zA-Z0-9]+$/.test(id) ? `https://www.dailymotion.com/embed/video/${id}` : ''
    }
    return ''
  } catch {
    return ''
  }
}

function iframeDimensions(value: string) {
  const template = document.createElement('template')
  template.innerHTML = value
  const iframe = template.content.querySelector('iframe')
  const dimension = (name: 'width' | 'height') => {
    const raw = iframe?.getAttribute(name) || ''
    const match = raw.match(/^(\d+(?:\.\d{1,2})?)(px|%)?$/)
    const parsed = Number(match?.[1])
    const unit = match?.[2] === '%' ? '%' : 'px'
    return { value: match && parsed > 0 && parsed <= (unit === '%' ? name === 'width' ? 100 : 400 : 4096) ? parsed : null, unit: unit as SizeUnit }
  }
  return { width: dimension('width'), height: dimension('height') }
}

function videoSize(width: number | null, widthUnit: SizeUnit, height: number | null, heightUnit: SizeUnit, responsive: boolean) {
  const widthValue = width ? `${width}${widthUnit}` : ''
  const heightValue = height ? `${height}${heightUnit}` : ''
  const fixedPixels = Boolean(width && widthUnit === 'px' && !responsive)
  const ratio = height && heightUnit === '%' ? `100/${height}` : width && height && widthUnit === 'px' && responsive ? `${width}/${height}` : ''
  const ratioNumber = height && heightUnit === '%' ? 100 / height : width && height && widthUnit === 'px' && responsive ? width / height : null
  const style = `${widthValue ? `width:${widthValue};max-width:${fixedPixels ? 'none' : '100%'};` : ''}${ratio ? `height:auto;aspect-ratio:${ratio};` : heightValue ? `height:${heightValue};` : ''}`
  const attributes = `${width && widthUnit === 'px' ? ` width="${width}"` : ''}${height && heightUnit === 'px' ? ` height="${height}"` : ''}`
  const previewStyle: CSSProperties = {
    width: ratioNumber && ratioNumber < 1 ? `min(${widthValue || '100%'}, ${Math.max(1, Math.floor(294 * ratioNumber))}px)` : widthValue || undefined,
    maxWidth: fixedPixels ? 'none' : '100%',
    height: ratio ? 'auto' : heightValue || undefined,
    aspectRatio: ratio || undefined,
  }
  return { style, attributes, previewStyle }
}

function editableHTML(value: string) {
  const template = document.createElement('template')
  template.innerHTML = value
  template.content.querySelectorAll<HTMLElement>('[src]').forEach((element) => {
    const stored = element.getAttribute('src') || ''
    const resolved = publicFileURL(stored)
    if (resolved !== stored) {
      element.dataset.fileUri = stored
      element.setAttribute('src', resolved)
    }
  })
  return template.innerHTML
}

function storedHTML(editor: HTMLElement) {
  const clone = editor.cloneNode(true) as HTMLElement
  clone.querySelectorAll<HTMLElement>('[data-file-uri]').forEach((element) => {
    element.setAttribute('src', element.dataset.fileUri || '')
    delete element.dataset.fileUri
  })
  clone.querySelectorAll<HTMLElement>('[data-rich-text-selected]').forEach((element) => delete element.dataset.richTextSelected)
  return clone.innerHTML
}

function CommandButton({ title, icon, command, disabled, run }: CommandButtonProps) {
  return <Tooltip title={title}><Button type="text" icon={icon} disabled={disabled} onMouseDown={(event) => {
    event.preventDefault()
    run(command)
  }} /></Tooltip>
}

export default function RichTextEditor({
  value = '', onChange, placeholder = '请输入正文…', minHeight = 360, disabled = false,
}: Props) {
  const editorRef = useRef<HTMLDivElement>(null)
  const selectionRef = useRef<Range | null>(null)
  const resizeRef = useRef<ResizeState | null>(null)
  const previewResizeCleanupRef = useRef<() => void>(() => undefined)
  const [sourceMode, setSourceMode] = useState(false)
  const [previewOpen, setPreviewOpen] = useState(false)
  const [previewHTML, setPreviewHTML] = useState('')
  const [previewWidth, setPreviewWidth] = useState(900)
  const [linkOpen, setLinkOpen] = useState(false)
  const [link, setLink] = useState('')
  const [mediaType, setMediaType] = useState<MediaType | null>(null)
  const [mediaSource, setMediaSource] = useState<MediaSource>('file')
  const [mediaURL, setMediaURL] = useState('')
  const [mediaAlt, setMediaAlt] = useState('')
  const [mediaWidth, setMediaWidth] = useState<number | null>(null)
  const [mediaHeight, setMediaHeight] = useState<number | null>(null)
  const [mediaWidthUnit, setMediaWidthUnit] = useState<SizeUnit>('px')
  const [mediaHeightUnit, setMediaHeightUnit] = useState<SizeUnit>('px')
  const [mediaResponsive, setMediaResponsive] = useState(true)
  const [tableOpen, setTableOpen] = useState(false)
  const [tableRows, setTableRows] = useState(3)
  const [tableColumns, setTableColumns] = useState(3)
  const [tableHeader, setTableHeader] = useState(true)
  const [tableCaption, setTableCaption] = useState('')
  const [selectedTable, setSelectedTable] = useState<TableSelection | null>(null)
  const [tableWidth, setTableWidth] = useState('100%')
  const [selectedImage, setSelectedImage] = useState<ImageSelection | null>(null)
  const [imageSelectionBounds, setImageSelectionBounds] = useState<ImageSelectionBounds | null>(null)
  const [lockImageRatio, setLockImageRatio] = useState(true)
  const [imageDisplay, setImageDisplay] = useState<ImageDisplay>('block')
  const [imageAlignment, setImageAlignment] = useState<ImageAlignment>('center')
  const [tableBorderWidth, setTableBorderWidth] = useState(1)
  const [formatPainter, setFormatPainter] = useState<PaintedFormat | null>(null)
  const toolbarDisabled = disabled || sourceMode

  useEffect(() => {
    const editor = editorRef.current
    if (editor && !sourceMode && storedHTML(editor) !== value) {
      editor.innerHTML = editableHTML(value)
      setSelectedTable(null)
      setSelectedImage(null)
    }
  }, [value, sourceMode])

  useEffect(() => () => previewResizeCleanupRef.current(), [])

  useEffect(() => {
    function resize(event: MouseEvent) {
      const current = resizeRef.current
      if (!current) return
      event.preventDefault()
      if (current.type === 'row') {
        current.row.style.height = `${Math.max(36, current.height + event.clientY - current.startY)}px`
        return
      }
      if (current.type === 'image') {
        const x = event.clientX - current.startX
        const y = (event.clientY - current.startY) * current.ratio
        const delta = current.direction === 'e' ? x
          : current.direction === 'w' ? -x
            : current.direction === 's' ? y
              : current.direction === 'n' ? -y
                : current.direction === 'se' ? (x + y) / 2
                  : current.direction === 'sw' ? (-x + y) / 2
                    : current.direction === 'ne' ? (x - y) / 2
                      : (-x - y) / 2
        const width = Math.max(24, Math.round(current.width + delta))
        const height = Math.max(24, Math.round(width / current.ratio))
        current.image.style.width = `${width}px`
        current.image.style.height = `${height}px`
        refreshImageSelectionBounds(current.image)
        setSelectedImage((selected) => selected?.image === current.image ? { ...selected, width, height } : selected)
        return
      }
      const total = current.leftWidth + current.rightWidth
      const nextLeft = Math.max(48, Math.min(total - 48, current.leftWidth + event.clientX - current.startX))
      const nextRight = total - nextLeft
      Array.from(current.table.rows).forEach((row) => {
        const left = row.cells[current.column]
        const right = row.cells[current.column + 1]
        if (left && right) {
          left.style.width = `${nextLeft}px`
          right.style.width = `${nextRight}px`
        }
      })
    }
    function finishResize() {
      if (!resizeRef.current) return
      resizeRef.current = null
      document.body.classList.remove('rich-text-is-resizing')
      document.body.style.cursor = ''
      emit()
    }
    document.addEventListener('mousemove', resize)
    document.addEventListener('mouseup', finishResize)
    return () => {
      document.removeEventListener('mousemove', resize)
      document.removeEventListener('mouseup', finishResize)
      document.body.classList.remove('rich-text-is-resizing')
      document.body.style.cursor = ''
    }
  })

  useEffect(() => {
    if (!selectedImage) {
      setImageSelectionBounds(null)
      return
    }
    const refresh = () => refreshImageSelectionBounds(selectedImage.image)
    refresh()
    document.addEventListener('scroll', refresh, true)
    window.addEventListener('resize', refresh)
    return () => {
      document.removeEventListener('scroll', refresh, true)
      window.removeEventListener('resize', refresh)
    }
  }, [selectedImage?.image])

  function rememberSelection() {
    const selection = window.getSelection()
    if (selection?.rangeCount && editorRef.current?.contains(selection.anchorNode)) {
      selectionRef.current = selection.getRangeAt(0).cloneRange()
    }
  }

  function restoreSelection() {
    const selection = window.getSelection()
    if (!selectionRef.current || !selection) return
    selection.removeAllRanges()
    selection.addRange(selectionRef.current)
  }

  function emit() {
    if (editorRef.current) onChange?.(storedHTML(editorRef.current))
    rememberSelection()
  }

  function openPreview() {
    const current = sourceMode ? value : editorRef.current ? storedHTML(editorRef.current) : value
    setPreviewHTML(editableHTML(current))
    setPreviewWidth((width) => clampPreviewWidth(width))
    setPreviewOpen(true)
  }

  function clampPreviewWidth(width: number) {
    const max = Math.max(240, window.innerWidth - 32)
    return Math.max(Math.min(480, max), Math.min(max, width))
  }

  function startPreviewResize(event: React.PointerEvent<HTMLSpanElement>) {
    event.preventDefault()
    event.stopPropagation()
    const pointerId = event.pointerId
    const startX = event.clientX
    const startWidth = event.currentTarget.parentElement?.getBoundingClientRect().width || previewWidth
    const move = (moveEvent: PointerEvent) => {
      if (moveEvent.pointerId === pointerId) {
        setPreviewWidth(clampPreviewWidth(startWidth + (moveEvent.clientX - startX) * 2))
      }
    }
    const stop = () => {
      document.removeEventListener('pointermove', move)
      document.removeEventListener('pointerup', end)
      document.removeEventListener('pointercancel', end)
      document.body.classList.remove('rich-text-preview-is-resizing')
      previewResizeCleanupRef.current = () => undefined
    }
    const end = (endEvent: PointerEvent) => {
      if (endEvent.pointerId === pointerId) stop()
    }
    previewResizeCleanupRef.current()
    previewResizeCleanupRef.current = stop
    document.body.classList.add('rich-text-preview-is-resizing')
    document.addEventListener('pointermove', move)
    document.addEventListener('pointerup', end)
    document.addEventListener('pointercancel', end)
  }

  function insertHTML(html: string) {
    restoreSelection()
    editorRef.current?.focus()
    document.execCommand('insertHTML', false, html)
    emit()
  }

  function run(command: string, commandValue?: string) {
    if (toolbarDisabled) return
    if (selectedImage && ['justifyLeft', 'justifyCenter', 'justifyRight'].includes(command)) {
      applyImageLayout('block', command === 'justifyLeft' ? 'left' : command === 'justifyRight' ? 'right' : 'center')
      return
    }
    editorRef.current?.focus()
    restoreSelection()
    document.execCommand(command, false, commandValue)
    emit()
  }

  function captureFormat() {
    rememberSelection()
    const range = selectionRef.current
    const surface = editorRef.current
    if (!range || !surface) return
    const node = range.startContainer
    const element = (node.nodeType === Node.ELEMENT_NODE ? node : node.parentElement) as HTMLElement | null
    if (!element || !surface.contains(element)) return
    const computed = window.getComputedStyle(element)
    const properties = [
      'font-family', 'font-size', 'font-weight', 'font-style', 'text-decoration-line',
      'color', 'background-color', 'line-height', 'letter-spacing', 'text-align',
    ]
    const format = Object.fromEntries(properties.map((property) => [property, computed.getPropertyValue(property)]))
    setFormatPainter(format)
  }

  function applyFormatPainter(event: React.MouseEvent<HTMLDivElement>) {
    if (!formatPainter) return
    const surface = editorRef.current
    const selection = window.getSelection()
    if (!surface || !selection?.rangeCount) return
    const range = selection.getRangeAt(0)
    if (!surface.contains(range.commonAncestorContainer)) return
    if (range.collapsed) {
      const target = (event.target as Element).closest('p, h1, h2, h3, blockquote, li, td, th, div') as HTMLElement | null
      if (target && target !== surface) {
        Object.entries(formatPainter).forEach(([property, nextValue]) => target.style.setProperty(property, nextValue))
      }
    } else {
      const blocks = Array.from(surface.querySelectorAll<HTMLElement>('p, h1, h2, h3, blockquote, li, td, th'))
        .filter((block) => range.intersectsNode(block))
      if (blocks.length > 1) {
        blocks.forEach((block) => Object.entries(formatPainter)
          .forEach(([property, nextValue]) => block.style.setProperty(property, nextValue)))
      } else {
        const span = document.createElement('span')
        Object.entries(formatPainter).forEach(([property, nextValue]) => span.style.setProperty(property, nextValue))
        span.appendChild(range.extractContents())
        range.insertNode(span)
        selection.removeAllRanges()
        const paintedRange = document.createRange()
        paintedRange.selectNodeContents(span)
        selection.addRange(paintedRange)
      }
    }
    setFormatPainter(null)
    emit()
  }

  function openMedia(type: MediaType) {
    rememberSelection()
    setMediaType(type)
    setMediaSource('file')
    setMediaURL('')
    setMediaAlt('')
    setMediaWidth(null)
    setMediaHeight(null)
    setMediaWidthUnit('px')
    setMediaHeightUnit('px')
    setMediaResponsive(true)
  }

  function setVideoPreset(width: number, height: number, unit: SizeUnit) {
    setMediaWidth(width)
    setMediaHeight(height)
    setMediaWidthUnit(unit)
    setMediaHeightUnit(unit)
    setMediaResponsive(true)
  }

  function insertMedia() {
    const url = mediaURL.trim()
    if (!url || !mediaType) return
    const { attributes: dimensions, style: sizeStyle } = videoSize(mediaWidth, mediaWidthUnit, mediaHeight, mediaHeightUnit, mediaResponsive)
    const embedURL = mediaType === 'video' && (mediaSource === 'iframe' || mediaSource === 'url')
      ? mediaSource === 'iframe' ? iframeURL(url) : videoEmbedURL(url)
      : ''
    if (mediaType === 'video' && mediaSource === 'iframe' && !embedURL) return
    if (embedURL) {
      const title = escapeAttribute(mediaAlt.trim() || '嵌入视频')
      insertHTML(`<iframe src="${escapeAttribute(embedURL)}" title="${title}"${dimensions} loading="lazy" allowfullscreen sandbox="allow-scripts allow-same-origin allow-presentation"${sizeStyle ? ` style="${sizeStyle}"` : ''}></iframe><p><br></p>`)
      setMediaType(null)
      return
    }
    const resolvedURL = publicFileURL(url)
    const safeURL = escapeAttribute(resolvedURL)
    const storedURI = resolvedURL !== url ? ` data-file-uri="${escapeAttribute(url)}"` : ''
    const safeAlt = escapeAttribute(mediaAlt.trim())
    if (mediaType === 'image') {
      insertHTML(`<img src="${safeURL}"${storedURI} alt="${safeAlt}" loading="lazy"><p><br></p>`)
    } else {
      const description = safeAlt || '视频'
      insertHTML(`<video src="${safeURL}"${storedURI}${dimensions} controls preload="metadata" aria-label="${description}" title="${description}" style="display:block;${sizeStyle || 'width:100%;height:auto;max-width:100%;'}margin:16px auto">您的浏览器不支持视频播放。</video><p><br></p>`)
    }
    setMediaType(null)
  }

  function insertLink() {
    const next = link.trim()
    if (!next) return
    restoreSelection()
    editorRef.current?.focus()
    document.execCommand('createLink', false, next)
    emit()
    setLink('')
    setLinkOpen(false)
  }

  function openTable() {
    rememberSelection()
    setTableRows(3)
    setTableColumns(3)
    setTableHeader(true)
    setTableCaption('')
    setTableOpen(true)
  }

  function insertTable() {
    const rows = Math.max(1, Math.min(20, tableRows))
    const columns = Math.max(1, Math.min(12, tableColumns))
    const caption = tableCaption.trim() ? `<caption>${escapeHTML(tableCaption.trim())}</caption>` : ''
    const header = tableHeader
      ? `<thead><tr>${Array.from({ length: columns }, (_, index) => `<th scope="col">表头 ${index + 1}</th>`).join('')}</tr></thead>`
      : ''
    const body = Array.from({ length: rows }, () =>
      `<tr>${Array.from({ length: columns }, () => '<td><br></td>').join('')}</tr>`,
    ).join('')
    insertHTML(`<table data-border-width="1" style="width:100%;border-collapse:collapse;table-layout:fixed">${caption}${header}<tbody>${body}</tbody></table><p><br></p>`)
    setTableOpen(false)
  }

  function selectTableCell(cell: HTMLTableCellElement) {
    const table = cell.closest('table') as HTMLTableElement | null
    if (!table) return
    setSelectedTable({ table, cell })
    const storedWidth = Number(table.dataset.borderWidth)
    setTableBorderWidth(Number.isFinite(storedWidth) ? storedWidth : 1)
    setTableWidth(table.style.width || '100%')
  }

  function applyTableWidth() {
    if (!selectedTable) return
    const width = tableWidth.replace(/\s+/g, '')
    if (!/^\d+(?:\.\d+)?(?:px|%)$/.test(width)) {
      setTableWidth(selectedTable.table.style.width || '100%')
      return
    }
    selectedTable.table.style.width = width
    setTableWidth(width)
    emit()
  }

  function selectImage(image: HTMLImageElement) {
    const surface = editorRef.current
    if (!surface?.contains(image)) return
    surface.querySelectorAll<HTMLImageElement>('img[data-rich-text-selected]').forEach((item) => delete item.dataset.richTextSelected)
    image.dataset.richTextSelected = 'true'
    const width = Math.max(1, Math.round(image.getBoundingClientRect().width || image.width || image.naturalWidth))
    const height = Math.max(1, Math.round(image.getBoundingClientRect().height || image.height || image.naturalHeight))
    setSelectedImage({ image, width, height, naturalWidth: image.naturalWidth || width, naturalHeight: image.naturalHeight || height })
    setImageDisplay(image.dataset.imageDisplay === 'inline' ? 'inline' : 'block')
    setImageAlignment(image.dataset.imageAlignment === 'left' || image.dataset.imageAlignment === 'right' ? image.dataset.imageAlignment : 'center')
    refreshImageSelectionBounds(image)
  }

  function refreshImageSelectionBounds(image: HTMLImageElement) {
    const surface = editorRef.current
    if (!surface?.contains(image)) {
      setImageSelectionBounds(null)
      return
    }
    const rect = image.getBoundingClientRect()
    setImageSelectionBounds(rect.width ? { left: rect.left, top: rect.top, width: rect.width, height: rect.height } : null)
  }

  function clearSelectedImage() {
    if (selectedImage) delete selectedImage.image.dataset.richTextSelected
    setSelectedImage(null)
    setImageSelectionBounds(null)
  }

  function updateImageSize(width?: number, height?: number) {
    if (!selectedImage) return
    const ratio = selectedImage.width / selectedImage.height || 1
    let nextWidth = Math.max(1, Math.round(width || selectedImage.width))
    let nextHeight = Math.max(1, Math.round(height || selectedImage.height))
    if (lockImageRatio) {
      if (width !== undefined) nextHeight = Math.max(1, Math.round(nextWidth / ratio))
      else if (height !== undefined) nextWidth = Math.max(1, Math.round(nextHeight * ratio))
    }
    selectedImage.image.style.width = `${nextWidth}px`
    selectedImage.image.style.height = `${nextHeight}px`
    refreshImageSelectionBounds(selectedImage.image)
    setSelectedImage({ ...selectedImage, width: nextWidth, height: nextHeight })
    emit()
  }

  function resetImageSize() {
    if (!selectedImage) return
    selectedImage.image.style.width = `${selectedImage.naturalWidth}px`
    selectedImage.image.style.height = `${selectedImage.naturalHeight}px`
    refreshImageSelectionBounds(selectedImage.image)
    setSelectedImage({ ...selectedImage, width: selectedImage.naturalWidth, height: selectedImage.naturalHeight })
    emit()
  }

  function applyImageLayout(display: ImageDisplay, alignment: ImageAlignment) {
    if (!selectedImage) return
    const image = selectedImage.image
    image.dataset.imageDisplay = display
    image.dataset.imageAlignment = alignment
    if (display === 'inline') {
      image.style.display = 'inline-block'
      image.style.margin = '0 4px'
      image.style.verticalAlign = 'middle'
    } else {
      image.style.display = 'block'
      image.style.marginTop = '16px'
      image.style.marginBottom = '16px'
      image.style.verticalAlign = ''
      image.style.marginLeft = alignment === 'left' ? '0' : 'auto'
      image.style.marginRight = alignment === 'right' ? '0' : 'auto'
    }
    setImageDisplay(display)
    setImageAlignment(alignment)
    refreshImageSelectionBounds(image)
    emit()
  }

  function startImageResize(event: React.MouseEvent<HTMLButtonElement>, direction: ImageResizeDirection) {
    if (!selectedImage) return
    event.preventDefault()
    event.stopPropagation()
    resizeRef.current = {
      type: 'image', image: selectedImage.image, direction, startX: event.clientX, startY: event.clientY,
      width: selectedImage.width, ratio: selectedImage.width / selectedImage.height || 1,
    }
    document.body.classList.add('rich-text-is-resizing')
    document.body.style.cursor = 'nwse-resize'
  }

  function imageSelectionStyle() {
    return imageSelectionBounds || { display: 'none' }
  }

  function applyTableBorder(width: number) {
    if (!selectedTable) return
    selectedTable.table.dataset.borderWidth = String(width)
    Array.from(selectedTable.table.querySelectorAll('th, td')).forEach((cell) => {
      ;(cell as HTMLElement).style.border = width === 0 ? 'none' : `${width}px solid #d9d9d9`
    })
    setTableBorderWidth(width)
    emit()
  }

  function applyCellVerticalAlign(alignment: 'top' | 'middle' | 'bottom') {
    if (!selectedTable) return
    selectedTable.cell.style.verticalAlign = alignment
    setSelectedTable({ ...selectedTable })
    emit()
  }

  function addTableRow() {
    if (!selectedTable) return
    const sourceRow = selectedTable.cell.parentElement as HTMLTableRowElement
    const body = selectedTable.table.tBodies[0] || selectedTable.table.createTBody()
    const row = body.insertRow(sourceRow.parentElement === body ? sourceRow.sectionRowIndex + 1 : 0)
    const count = Math.max(1, sourceRow.cells.length)
    for (let index = 0; index < count; index += 1) {
      const cell = row.insertCell()
      cell.innerHTML = '<br>'
      const source = sourceRow.cells[index]
      if (source) {
        cell.style.width = source.style.width
        cell.style.border = source.style.border
      }
    }
    setSelectedTable({ table: selectedTable.table, cell: row.cells[0] })
    emit()
  }

  function addTableColumn() {
    if (!selectedTable) return
    const column = selectedTable.cell.cellIndex
    Array.from(selectedTable.table.rows).forEach((row) => {
      const source = row.cells[Math.min(column, row.cells.length - 1)]
      const cell = document.createElement(source?.tagName.toLowerCase() === 'th' ? 'th' : 'td')
      cell.innerHTML = '<br>'
      if (source) cell.style.border = source.style.border
      row.insertBefore(cell, row.cells[column + 1] || null)
    })
    emit()
  }

  function deleteTableRow() {
    if (!selectedTable) return
    const table = selectedTable.table
    const row = selectedTable.cell.parentElement as HTMLTableRowElement
    if (table.rows.length <= 1) return
    const nextRow = row.rowIndex > 0 ? table.rows[row.rowIndex - 1] : table.rows[1]
    row.remove()
    setSelectedTable({ table, cell: nextRow.cells[Math.min(selectedTable.cell.cellIndex, nextRow.cells.length - 1)] })
    emit()
  }

  function deleteTableColumn() {
    if (!selectedTable) return
    const table = selectedTable.table
    const column = selectedTable.cell.cellIndex
    if (selectedTable.cell.parentElement && (selectedTable.cell.parentElement as HTMLTableRowElement).cells.length <= 1) return
    Array.from(table.rows).forEach((row) => row.cells[column]?.remove())
    const nextCell = table.rows[0]?.cells[Math.max(0, column - 1)]
    if (nextCell) setSelectedTable({ table, cell: nextCell })
    emit()
  }

  function deleteTable() {
    if (!selectedTable) return
    selectedTable.table.remove()
    setSelectedTable(null)
    emit()
  }

  function tableResizeCandidate(event: React.MouseEvent<HTMLDivElement>) {
    if (resizeRef.current) return
    const cell = (event.target as Element).closest('th, td') as HTMLTableCellElement | null
    const surface = editorRef.current
    if (!cell || !surface?.contains(cell)) {
      surface?.classList.remove('is-column-resize', 'is-row-resize')
      return
    }
    const rect = cell.getBoundingClientRect()
    const row = cell.parentElement as HTMLTableRowElement
    const nearRight = Math.abs(event.clientX - rect.right) <= 5 && cell.cellIndex < row.cells.length - 1
    const nearBottom = Math.abs(event.clientY - rect.bottom) <= 5
    surface.classList.toggle('is-column-resize', nearRight)
    surface.classList.toggle('is-row-resize', !nearRight && nearBottom)
  }

  function startTableResize(event: React.MouseEvent<HTMLDivElement>) {
    const cell = (event.target as Element).closest('th, td') as HTMLTableCellElement | null
    const surface = editorRef.current
    if (!cell || !surface?.contains(cell)) return
    const rect = cell.getBoundingClientRect()
    const row = cell.parentElement as HTMLTableRowElement
    const table = cell.closest('table') as HTMLTableElement
    if (Math.abs(event.clientX - rect.right) <= 5 && cell.cellIndex < row.cells.length - 1) {
      event.preventDefault()
      resizeRef.current = {
        type: 'column', table, column: cell.cellIndex, startX: event.clientX,
        leftWidth: rect.width, rightWidth: row.cells[cell.cellIndex + 1].getBoundingClientRect().width,
      }
    } else if (Math.abs(event.clientY - rect.bottom) <= 5) {
      event.preventDefault()
      resizeRef.current = { type: 'row', row, startY: event.clientY, height: row.getBoundingClientRect().height }
    }
    if (resizeRef.current) {
      selectTableCell(cell)
      document.body.classList.add('rich-text-is-resizing')
      document.body.style.cursor = resizeRef.current.type === 'column' ? 'col-resize' : 'row-resize'
    }
  }

  const mediaLabel = mediaType === 'video' ? '视频' : '图片'
  const embedPreviewURL = mediaType === 'video'
    ? mediaSource === 'iframe' ? iframeURL(mediaURL) : mediaSource === 'url' ? videoEmbedURL(mediaURL) : ''
    : ''
  const previewSize = videoSize(mediaWidth, mediaWidthUnit, mediaHeight, mediaHeightUnit, mediaResponsive).previewStyle

  return <div className={`rich-text-editor${disabled ? ' is-disabled' : ''}`}>
    <div className="rich-text-toolbar">
      <CommandButton title="撤销" icon={<UndoOutlined />} command="undo" disabled={toolbarDisabled} run={run} />
      <CommandButton title="重做" icon={<RedoOutlined />} command="redo" disabled={toolbarDisabled} run={run} />
      <Divider type="vertical" />
      <Select
        size="small"
        defaultValue="p"
        disabled={toolbarDisabled}
        style={{ width: 112 }}
        options={[
          { label: '正文', value: 'p' }, { label: '标题 2', value: 'h2' },
          { label: '标题 3', value: 'h3' }, { label: '引用', value: 'blockquote' },
        ]}
        onChange={(tag) => run('formatBlock', tag)}
      />
      <Divider type="vertical" />
      <CommandButton title="粗体" icon={<BoldOutlined />} command="bold" disabled={toolbarDisabled} run={run} />
      <CommandButton title="斜体" icon={<ItalicOutlined />} command="italic" disabled={toolbarDisabled} run={run} />
      <CommandButton title="下划线" icon={<UnderlineOutlined />} command="underline" disabled={toolbarDisabled} run={run} />
      <Divider type="vertical" />
      <CommandButton title="左对齐" icon={<AlignLeftOutlined />} command="justifyLeft" disabled={toolbarDisabled} run={run} />
      <CommandButton title="居中对齐" icon={<AlignCenterOutlined />} command="justifyCenter" disabled={toolbarDisabled} run={run} />
      <CommandButton title="右对齐" icon={<AlignRightOutlined />} command="justifyRight" disabled={toolbarDisabled} run={run} />
      <Tooltip title={formatPainter ? '请选择目标文字' : '格式刷：先选择源文字'}><Button
        type={formatPainter ? 'primary' : 'text'}
        icon={<FormatPainterOutlined />}
        disabled={toolbarDisabled}
        onMouseDown={(event) => {
          event.preventDefault()
          if (formatPainter) setFormatPainter(null)
          else captureFormat()
        }}
      /></Tooltip>
      <Divider type="vertical" />
      <CommandButton title="无序列表" icon={<UnorderedListOutlined />} command="insertUnorderedList" disabled={toolbarDisabled} run={run} />
      <CommandButton title="有序列表" icon={<OrderedListOutlined />} command="insertOrderedList" disabled={toolbarDisabled} run={run} />
      <Divider type="vertical" />
      <Tooltip title="插入链接"><Button type="text" icon={<LinkOutlined />} disabled={toolbarDisabled} onMouseDown={(event) => {
        event.preventDefault()
        rememberSelection()
        setLinkOpen(true)
      }} /></Tooltip>
      <Tooltip title="插入图片"><Button type="text" icon={<PictureOutlined />} disabled={toolbarDisabled} onMouseDown={(event) => {
        event.preventDefault()
        openMedia('image')
      }} /></Tooltip>
      <Tooltip title="插入视频"><Button type="text" icon={<VideoCameraOutlined />} disabled={toolbarDisabled} onMouseDown={(event) => {
        event.preventDefault()
        openMedia('video')
      }} /></Tooltip>
      <Tooltip title="插入表格"><Button type="text" icon={<TableOutlined />} disabled={toolbarDisabled} onMouseDown={(event) => {
        event.preventDefault()
        openTable()
      }} /></Tooltip>
      <CommandButton title="清除格式" icon={<ClearOutlined />} command="removeFormat" disabled={toolbarDisabled} run={run} />
      <span className="rich-text-toolbar-spacer" />
      <Button type="text" icon={<EyeOutlined />} onClick={openPreview}>预览</Button>
      <Tooltip title="HTML 源码"><Button type={sourceMode ? 'primary' : 'text'} icon={<CodeOutlined />} disabled={disabled} onClick={() => setSourceMode((current) => !current)} /></Tooltip>
    </div>
    {selectedTable && !sourceMode && !disabled && <div className="rich-text-table-toolbar">
      <Typography.Text strong>表格</Typography.Text>
      <Button size="small" onClick={addTableRow}>添加行</Button>
      <Button size="small" onClick={addTableColumn}>添加列</Button>
      <Button size="small" onClick={deleteTableRow} disabled={selectedTable.table.rows.length <= 1}>删除行</Button>
      <Button size="small" onClick={deleteTableColumn} disabled={(selectedTable.cell.parentElement as HTMLTableRowElement).cells.length <= 1}>删除列</Button>
      <span className="rich-text-table-border-label">表格宽度</span>
      <Input
        size="small"
        className="rich-text-table-width-input"
        value={tableWidth}
        placeholder="100% 或 720px"
        onChange={(event) => setTableWidth(event.target.value)}
        onBlur={applyTableWidth}
        onPressEnter={applyTableWidth}
      />
      <span className="rich-text-table-border-label">边框</span>
      <Select
        size="small"
        value={tableBorderWidth}
        onChange={applyTableBorder}
        style={{ width: 92 }}
        options={[0, 1, 2, 3, 4].map((width) => ({ label: width === 0 ? '无边框' : `${width}px`, value: width }))}
      />
      <span className="rich-text-table-border-label">垂直对齐</span>
      <Tooltip title="上对齐"><Button size="small" type={selectedTable.cell.style.verticalAlign === 'top' ? 'primary' : 'default'} icon={<VerticalAlignTopOutlined />} onClick={() => applyCellVerticalAlign('top')} /></Tooltip>
      <Tooltip title="垂直居中"><Button size="small" type={selectedTable.cell.style.verticalAlign === 'middle' ? 'primary' : 'default'} icon={<VerticalAlignMiddleOutlined />} onClick={() => applyCellVerticalAlign('middle')} /></Tooltip>
      <Tooltip title="下对齐"><Button size="small" type={selectedTable.cell.style.verticalAlign === 'bottom' ? 'primary' : 'default'} icon={<VerticalAlignBottomOutlined />} onClick={() => applyCellVerticalAlign('bottom')} /></Tooltip>
      <Tooltip title="删除整个表格"><Button size="small" danger type="text" icon={<DeleteOutlined />} onClick={deleteTable} /></Tooltip>
      <Typography.Text type="secondary" className="rich-text-table-help">宽度支持 % 或 px；拖动单元格右边缘调列宽，拖动下边缘调行高</Typography.Text>
    </div>}
    {selectedImage && !sourceMode && !disabled && <div className="rich-text-image-toolbar">
      <Typography.Text strong>图片尺寸</Typography.Text>
      <label className="rich-text-image-size">宽度<InputNumber min={1} value={selectedImage.width} onChange={(next) => updateImageSize(Number(next) || 1)} addonAfter="px" /></label>
      <label className="rich-text-image-size">高度<InputNumber min={1} value={selectedImage.height} onChange={(next) => updateImageSize(undefined, Number(next) || 1)} addonAfter="px" /></label>
      <span className="rich-text-table-border-label">锁定比例</span>
      <Switch size="small" checked={lockImageRatio} onChange={setLockImageRatio} />
      <Button size="small" onClick={resetImageSize}>原始尺寸</Button>
      <span className="rich-text-table-border-label">布局</span>
      <Radio.Group size="small" value={imageDisplay} onChange={(event) => applyImageLayout(event.target.value, imageAlignment)}>
        <Radio.Button value="block">独占一行</Radio.Button><Radio.Button value="inline">行内</Radio.Button>
      </Radio.Group>
      <Typography.Text type="secondary" className="rich-text-table-help">使用顶部对齐按钮调整图片位置</Typography.Text>
    </div>}
    {sourceMode ? (
      <Input.TextArea value={value} disabled={disabled} onChange={(event) => onChange?.(event.target.value)} style={{ minHeight }} />
    ) : (
      <div
        ref={editorRef}
        className={`rich-text-surface${formatPainter ? ' is-format-painter' : ''}`}
        contentEditable={!disabled}
        data-placeholder={placeholder}
        style={{ minHeight }}
        suppressContentEditableWarning
        onInput={emit}
        onClick={(event) => {
          const image = (event.target as Element).closest('img') as HTMLImageElement | null
          const cell = (event.target as Element).closest('th, td') as HTMLTableCellElement | null
          if (image && editorRef.current?.contains(image)) selectImage(image)
          else clearSelectedImage()
          if (cell && editorRef.current?.contains(cell)) selectTableCell(cell)
          else setSelectedTable(null)
        }}
        onMouseMove={tableResizeCandidate}
        onMouseDown={startTableResize}
        onMouseLeave={() => editorRef.current?.classList.remove('is-column-resize', 'is-row-resize')}
        onKeyUp={rememberSelection}
        onMouseUp={(event) => {
          if (formatPainter) applyFormatPainter(event)
          else rememberSelection()
        }}
        onBlur={rememberSelection}
      />
    )}
    {selectedImage && !sourceMode && !disabled && <div className="rich-text-image-selection" style={imageSelectionStyle()}>
      {(['nw', 'n', 'ne', 'e', 'se', 's', 'sw', 'w'] as ImageResizeDirection[]).map((direction) => <button
        key={direction}
        type="button"
        className={`rich-text-image-resize-handle is-${direction}`}
        aria-label={`拖动${direction}锚点以按比例缩放图片`}
        title="拖动以按比例缩放图片"
        onMouseDown={(event) => startImageResize(event, direction)}
      />)}
    </div>}
    <div className="rich-text-footer"><Typography.Text type="secondary">支持文字格式、链接、图片、视频与表格；媒体文件统一通过文件管理器上传和选择。</Typography.Text></div>

    <Modal
      title="正文预览"
      open={previewOpen}
      onCancel={() => { previewResizeCleanupRef.current(); setPreviewOpen(false) }}
      footer={null}
      width={previewWidth}
      destroyOnHidden
      modalRender={(modal) => <div className="rich-text-preview-dialog">
        {modal}
        <span
          className="rich-text-preview-resize-handle"
          role="separator"
          aria-label="调整预览宽度"
          aria-orientation="vertical"
          aria-valuemin={Math.min(480, Math.max(240, window.innerWidth - 32))}
          aria-valuemax={Math.max(240, window.innerWidth - 32)}
          aria-valuenow={previewWidth}
          tabIndex={0}
          title="拖动调整宽度；方向键可微调"
          onPointerDown={startPreviewResize}
          onKeyDown={(event) => {
            if (event.key === 'ArrowLeft' || event.key === 'ArrowRight') {
              event.preventDefault()
              setPreviewWidth((width) => clampPreviewWidth(width + (event.key === 'ArrowRight' ? 32 : -32)))
            }
          }}
        />
      </div>}
    >
      <div className="rich-text-preview">
        {previewHTML.trim()
          ? <div className="rich-text-surface" dangerouslySetInnerHTML={{ __html: previewHTML }} />
          : <Typography.Text type="secondary">暂无内容</Typography.Text>}
      </div>
    </Modal>

    <Modal title="插入链接" open={linkOpen} onOk={insertLink} onCancel={() => setLinkOpen(false)} okText="插入" okButtonProps={{ disabled: !link.trim() }}>
      <Space direction="vertical" style={{ width: '100%' }}>
        <Typography.Text type="secondary">请先在正文中选中要添加链接的文字。</Typography.Text>
        <Input autoFocus value={link} placeholder="https://example.com" onChange={(event) => setLink(event.target.value)} onPressEnter={insertLink} />
      </Space>
    </Modal>

    <Modal
      title={`插入${mediaLabel}`}
      open={mediaType !== null}
      onOk={insertMedia}
      onCancel={() => setMediaType(null)}
      okText={`插入${mediaLabel}`}
      okButtonProps={{ disabled: !mediaURL.trim() || (mediaSource === 'iframe' && !iframeURL(mediaURL)) }}
      width={620}
    >
      <Space direction="vertical" size="middle" style={{ width: '100%' }}>
        <Radio.Group value={mediaSource} onChange={(event) => { setMediaSource(event.target.value); setMediaURL('') }} optionType="button" buttonStyle="solid">
          <Radio.Button value="file">文件管理器</Radio.Button>
          <Radio.Button value="url">链接地址</Radio.Button>
          {mediaType === 'video' && <Radio.Button value="iframe">iframe 嵌入</Radio.Button>}
        </Radio.Group>
        <div style={{ width: '100%' }}>
          <Typography.Text strong>{mediaLabel}来源</Typography.Text>
          <div style={{ marginTop: 8 }}>
            {mediaSource === 'file' ? (
              <FilePicker
                value={mediaURL}
                onChange={setMediaURL}
                accept={mediaType === 'video' ? 'video/*' : 'image/*'}
                maxSize={mediaType === 'video' ? 200 : 10}
              />
            ) : mediaSource === 'iframe' ? (
              <Input.TextArea value={mediaURL} onChange={(event) => {
                const next = event.target.value
                setMediaURL(next)
                if (next.trim().startsWith('<')) {
                  const size = iframeDimensions(next)
                  setMediaWidth(size.width.value)
                  setMediaHeight(size.height.value)
                  setMediaWidthUnit(size.width.unit)
                  setMediaHeightUnit(size.height.unit)
                }
              }} autoSize={{ minRows: 3, maxRows: 6 }} placeholder={'<iframe src="https://www.youtube.com/embed/..."></iframe> 或 HTTPS 嵌入地址'} />
            ) : (
              <Input value={mediaURL} onChange={(event) => setMediaURL(event.target.value)} placeholder={mediaType === 'video' ? 'https://www.youtube.com/watch?v=… 或 https://example.com/video.mp4' : 'https://example.com/image.jpg'} />
            )}
          </div>
          {mediaSource === 'iframe' && <Typography.Text type="secondary">粘贴 iframe 代码或 HTTPS 嵌入地址；只保留视频地址，其他代码不会插入。</Typography.Text>}
          {mediaSource === 'url' && mediaType === 'video' && <Typography.Text type="secondary">YouTube、Vimeo、Dailymotion 视频链接会自动转为 iframe 嵌入；视频文件链接仍使用播放器。</Typography.Text>}
        </div>
        <div style={{ width: '100%' }}>
          <Typography.Text strong>{mediaType === 'video' ? '视频描述' : '替代文字（alt）'}</Typography.Text>
          <Input
            value={mediaAlt}
            onChange={(event) => setMediaAlt(event.target.value)}
            placeholder={mediaType === 'video' ? '用于无障碍访问和视频无法播放时的说明' : '图片无法显示时展示的文字'}
            style={{ marginTop: 8 }}
          />
        </div>
        {mediaType === 'video' && <div style={{ width: '100%' }}>
          <Typography.Text strong>视频尺寸</Typography.Text>
          <Space wrap style={{ display: 'flex', marginTop: 8 }}>
            <Button size="small" onClick={() => setVideoPreset(640, 360, 'px')}>横屏 640 × 360 px</Button>
            <Button size="small" onClick={() => setVideoPreset(360, 640, 'px')}>竖屏 360 × 640 px</Button>
            <Button size="small" onClick={() => setVideoPreset(100, 56.25, '%')}>横屏 100% × 56.25%</Button>
            <Button size="small" onClick={() => setVideoPreset(100, 177.78, '%')}>竖屏 100% × 177.78%</Button>
          </Space>
          <Space wrap style={{ display: 'flex', marginTop: 8 }}>
            <label className="rich-text-field-label">宽度 <InputNumber min={1} max={mediaWidthUnit === '%' ? 100 : 4096} precision={mediaWidthUnit === '%' ? 2 : 0} value={mediaWidth} onChange={setMediaWidth} placeholder="自适应" addonAfter={<Select value={mediaWidthUnit} onChange={(unit: SizeUnit) => { setMediaWidthUnit(unit); if (unit === '%' && mediaWidth && mediaWidth > 100) setMediaWidth(100) }} options={[{ value: 'px' }, { value: '%' }]} style={{ width: 64 }} />} /></label>
            <label className="rich-text-field-label">高度 <InputNumber min={1} max={mediaHeightUnit === '%' ? 400 : 4096} precision={mediaHeightUnit === '%' ? 2 : 0} value={mediaHeight} onChange={setMediaHeight} placeholder="自适应" addonAfter={<Select value={mediaHeightUnit} onChange={(unit: SizeUnit) => { setMediaHeightUnit(unit); if (unit === '%' && mediaHeight && mediaHeight > 400) setMediaHeight(400) }} options={[{ value: 'px' }, { value: '%' }]} style={{ width: 64 }} />} /></label>
          </Space>
          {mediaWidthUnit === 'px' && mediaWidth && <Space style={{ display: 'flex', marginTop: 8 }}><Switch checked={mediaResponsive} onChange={setMediaResponsive} /><Typography.Text>启用响应式支持</Typography.Text></Space>}
          <Typography.Text type="secondary">留空使用自适应尺寸；高度 % 按视频宽度计算。px 宽度可通过开关控制窄屏缩放。</Typography.Text>
        </div>}
        {mediaURL && (mediaSource !== 'iframe' || embedPreviewURL) && <div className="rich-text-media-preview">
          {mediaType === 'image'
            ? <img src={publicFileURL(mediaURL)} alt={mediaAlt || '图片预览'} />
            : embedPreviewURL
              ? <iframe src={embedPreviewURL} title={mediaAlt || '嵌入视频预览'} loading="lazy" allowFullScreen sandbox="allow-scripts allow-same-origin allow-presentation" style={previewSize} />
              : <video src={publicFileURL(mediaURL)} controls preload="metadata" aria-label={mediaAlt || '视频预览'} style={previewSize} />}
        </div>}
      </Space>
    </Modal>

    <Modal title="插入表格" open={tableOpen} onOk={insertTable} onCancel={() => setTableOpen(false)} okText="插入表格" width={560}>
      <Space direction="vertical" size="middle" style={{ width: '100%' }}>
        <Space wrap size="large">
          <label className="rich-text-field-label">数据行数<InputNumber min={1} max={20} value={tableRows} onChange={(next) => setTableRows(next || 1)} /></label>
          <label className="rich-text-field-label">列数<InputNumber min={1} max={12} value={tableColumns} onChange={(next) => setTableColumns(next || 1)} /></label>
          <label className="rich-text-field-label">首行表头<Switch checked={tableHeader} onChange={setTableHeader} /></label>
        </Space>
        <div style={{ width: '100%' }}>
          <Typography.Text strong>表格标题（可选）</Typography.Text>
          <Input value={tableCaption} onChange={(event) => setTableCaption(event.target.value)} placeholder="例如：产品规格对比" style={{ marginTop: 8 }} />
        </div>
        <Typography.Text type="secondary">最多插入 20 行 × 12 列；插入后可直接在单元格中编辑内容。</Typography.Text>
      </Space>
    </Modal>
  </div>
}
