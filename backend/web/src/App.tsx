// App 根组件：路由 + AuthGate + 侧边栏
import { Activity, memo, useCallback, useEffect, useRef, useState } from 'react'
import {
  App as AntdApp,
  Avatar,
  Badge,
  Breadcrumb,
  Button,
  ConfigProvider,
  Dropdown,
  Drawer,
  Layout,
  Menu,
  Modal,
  Result,
  Select,
  Space,
  Spin,
  Tooltip,
  theme,
} from 'antd'
import enGB from 'antd/locale/en_GB'
import {
  AppstoreOutlined,
  DashboardOutlined,
  LineChartOutlined,
  LogoutOutlined,
  SafetyOutlined,
  UserOutlined,
  BuildOutlined,
  PlayCircleOutlined,
  ReadOutlined,
  FolderOpenOutlined,
  GlobalOutlined,
  MailOutlined,
  RobotOutlined,
  HomeOutlined,
  BellOutlined,
  CloseOutlined,
  LeftOutlined,
  RightOutlined,
  DownOutlined,
  SearchOutlined,
  MenuOutlined,
  SettingOutlined,
} from '@ant-design/icons'
import type { MenuProps } from 'antd'
import { Link, Navigate, Route, Routes, useLocation, useNavigate } from 'react-router-dom'
import { getToken, verifySession, getMenus, logout, type MenuPermission, type Profile } from './api/auth'
import { getPublicFileSettings } from './api/file'
import { configureFileURLs } from './lib/fileUrl'
import { bindAdminMessage } from './api/message'
import { listInquiries, type Inquiry } from './api/inquiries'
import Login from './pages/Login'
import Dashboard from './pages/Dashboard'
import CatalogCategories from './pages/product/CatalogCategories'
import CatalogAttributes from './pages/product/CatalogAttributes'
import { CatalogProducts, CatalogProductEditor } from './pages/product/CatalogProducts'
import ContentList from './pages/content/ContentList'
import ContentEditor from './pages/content/ContentEditor'
import LegalPages from './pages/content/LegalPages'
import PagePaths from './pages/content/PagePaths'
import UsersPage from './pages/system/Users'
import SalespeoplePage from './pages/system/Salespeople'
import RolesPage from './pages/system/Roles'
import PermissionsPage from './pages/system/Permissions'
import LogsPage from './pages/system/Logs'
import FileManagerPage from './pages/system/FileManager'
import InternationalizationPage from './pages/system/Internationalization'
import EmailSettingsPage from './pages/system/EmailSettings'
import SiteMailboxesPage from './pages/system/SiteMailboxes'
import EmailContactsPage from './pages/operations/EmailContacts'
import AISettingsPage from './pages/system/AISettings'
import SiteSettingsPage from './pages/system/SiteSettings'
import SecuritySettingsPage from './pages/system/SecuritySettings'
import NotificationSettingsPage from './pages/system/NotificationSettings'
import BuildPage from './pages/Build'
import BuildLogDrawer from './components/BuildLogDrawer'
import AccountSettingsModal from './components/AccountSettingsModal'
import { triggerBuild } from './api/build'
import OperationsPage from './pages/operations/Operations'
import CrawlerLogsPage from './pages/operations/CrawlerLogs'
import TrafficSourcesPage from './pages/operations/TrafficSources'
import ProvidersPage from './pages/operations/Providers'
import CitationMonitorPage from './pages/operations/CitationMonitor'
import PriceUpdatesPage from './pages/operations/PriceUpdates'
import InventoryPriceBroadcastPage from './pages/operations/InventoryPriceBroadcast'
import MarketingCampaignsPage from './pages/operations/MarketingCampaigns'
import MarketingCampaignEditorPage from './pages/operations/MarketingCampaignEditor'
import MarketingTemplatesPage from './pages/operations/MarketingTemplates'
import MarketingTemplateEditorPage from './pages/operations/MarketingTemplateEditor'
import MarketingSendLogsPage from './pages/operations/MarketingSendLogs'
import MarketingStatsPage from './pages/operations/MarketingStats'
import UnsubscribedSubscribersPage from './pages/operations/UnsubscribedSubscribers'
import EmailDraftsPage from './pages/operations/EmailDrafts'
import EmailComposerPage from './pages/operations/EmailComposer'
import EmailInboxPage from './pages/operations/EmailInbox'
import EmailDetailPage from './pages/operations/EmailDetail'
import EmailTrashPage from './pages/operations/EmailTrash'
import EmailSentPage from './pages/operations/EmailSent'
import EmailSentDetailPage from './pages/operations/EmailSentDetail'
import InquiriesPage from './pages/operations/Inquiries'
import InquiryDetailPage from './pages/operations/InquiryDetail'

const { Header, Sider, Content } = Layout

const menuIcons: Record<string, React.ReactNode> = {
  dashboard: <DashboardOutlined />, appstore: <AppstoreOutlined />, safety: <SafetyOutlined />,
  build: <BuildOutlined />, 'line-chart': <LineChartOutlined />,
  read: <ReadOutlined />, 'folder-open': <FolderOpenOutlined />, global: <GlobalOutlined />,
  mail: <MailOutlined />,
  robot: <RobotOutlined />,
  home: <HomeOutlined />,
  bell: <BellOutlined />,
}

function toMenuItems(menus: MenuPermission[]): MenuProps['items'] {
  return menus.map((menu) => ({
    key: menu.path || menu.code,
    icon: menu.icon ? menuIcons[menu.icon] : undefined,
    label: menu.path ? <Link to={menu.path}>{menu.name}</Link> : menu.name,
    children: menu.children?.length ? toMenuItems(menu.children) : undefined,
  }))
}

function collectMenuPaths(menus: MenuPermission[]): Set<string> {
  const paths = new Set<string>()
  for (const menu of menus) {
    if (menu.path) paths.add(menu.path)
    for (const path of collectMenuPaths(menu.children || [])) paths.add(path)
  }
  return paths
}

// Detail and editor routes inherit the nearest configured menu permission.
function permissionPath(menus: MenuPermission[], pathname: string) {
  return [...collectMenuPaths(menus)]
    .filter((path) => pathname === path || pathname.startsWith(`${path}/`))
    .sort((left, right) => right.length - left.length)[0] || pathname
}

function defaultPagePath(menus: MenuPermission[]): string {
  const paths = collectMenuPaths(menus)
  if (paths.has('/dashboard')) return '/dashboard'
  return searchableMenus(menus)[0]?.value || '/dashboard'
}

function findMenuTrail(menus: MenuPermission[], pathname: string): MenuPermission[] {
  for (const menu of menus) {
    if (menu.path === pathname) return [menu]
    const childTrail = findMenuTrail(menu.children || [], pathname)
    if (childTrail.length) return [menu, ...childTrail]
  }
  return []
}

function searchableMenus(menus: MenuPermission[]): { value: string; label: string }[] {
  return menus.flatMap((menu) => [
    ...(menu.path ? [{ value: menu.path, label: menu.name }] : []),
    ...searchableMenus(menu.children || []),
  ])
}

function pageTitle(menus: MenuPermission[], pathname: string) {
  const exactTitle: Record<string, string> = {
    '/product/products/new': '新增商品',
    '/product/attributes': '产品参数',
    '/content/blog/new': '新增博客',
    '/content/knowledge/new': '新增知识文章',
    '/operations/marketing-campaigns/new': '新增营销活动',
    '/email/compose': '发邮件',
    '/email/templates/new': '新建邮件模板',
    '/operations/crawler-logs': 'AI 爬虫日志',
    '/operations/traffic-sources': '渠道来源统计',
    '/operations/providers': 'AI Provider 配置',
    '/operations/citation-monitor': 'AI 引用监测',
  }
  if (exactTitle[pathname]) return exactTitle[pathname]
  if (/^\/product\/products\/[^/]+$/.test(pathname)) return '编辑商品'
  if (/^\/content\/blog\/[^/]+\/edit$/.test(pathname)) return '编辑博客'
  if (/^\/content\/knowledge\/[^/]+\/edit$/.test(pathname)) return '编辑知识文章'
  if (/^\/operations\/marketing-campaigns\/[^/]+\/edit$/.test(pathname)) return '编辑营销活动'
  if (/^\/email\/templates\/[^/]+\/edit$/.test(pathname)) return '编辑邮件模板'
  if (/^\/email\/(inbox|sent)\/\d+$/.test(pathname)) return '邮件详情'
  if (/^\/operations\/inquiries\/\d+$/.test(pathname)) return '询盘详情'
  return findMenuTrail(menus, permissionPath(menus, pathname)).at(-1)?.name || '管理后台'
}

type PageTab = { path: string; title: string }

function currentOpenKeys(menus: MenuPermission[], pathname: string): string[] {
  const keys: string[] = []
  for (const menu of menus) {
    if (collectMenuPaths(menu.children || []).has(pathname)) keys.push(menu.path || menu.code)
    keys.push(...currentOpenKeys(menu.children || [], pathname))
  }
  return keys
}

function Shell({ initialProfile }: { initialProfile: Profile }) {
  const { message, modal, notification } = AntdApp.useApp()
  const [collapsed, setCollapsed] = useState(false)
  const [profile, setProfile] = useState<Profile | null>(initialProfile)
  const [menus, setMenus] = useState<MenuPermission[] | null>(null)
  const [refreshingPermissionPath, setRefreshingPermissionPath] = useState<string | null>(null)
  const lastPermissionRefreshPath = useRef<string | null>(null)
  const [quickBuilding, setQuickBuilding] = useState(false)
  const [quickLogVersion, setQuickLogVersion] = useState('')
  const [quickLogOpen, setQuickLogOpen] = useState(false)
  const [mobileMenuOpen, setMobileMenuOpen] = useState(false)
  const [mobileSearchOpen, setMobileSearchOpen] = useState(false)
  const [accountSettingsOpen, setAccountSettingsOpen] = useState(false)
  const [pendingInquiries, setPendingInquiries] = useState<Inquiry[]>([])
  const [pendingInquiryTotal, setPendingInquiryTotal] = useState(0)
  const latestInquiryID = useRef<number | null>(null)
  const tabsViewportRef = useRef<HTMLDivElement>(null)
  const tabsListRef = useRef<HTMLDivElement>(null)
  const [tabScroll, setTabScroll] = useState({ overflow: false, canScrollLeft: false, canScrollRight: false })
  const [tabs, setTabs] = useState<PageTab[]>(() => {
    try {
      const saved = (JSON.parse(sessionStorage.getItem('admin-page-tabs') || '[]') as PageTab[])
        .filter((tab) => tab.path !== '/')
      return saved.length ? saved : [{ path: location.pathname, title: '管理后台' }]
    } catch {
      return [{ path: location.pathname, title: '管理后台' }]
    }
  })
  // A tab is mounted on its first visit and stays mounted until it is closed.
  const [visitedPaths, setVisitedPaths] = useState<string[]>(() => [window.location.pathname])
  const [tabVersions, setTabVersions] = useState<Record<string, number>>({})
  const tabLocations = useRef<Record<string, string>>({})
  const nav = useNavigate()
  const loc = useLocation()
  tabLocations.current[loc.pathname] = `${loc.pathname}${loc.search}${loc.hash}`

  useEffect(() => {
    setVisitedPaths((current) => current.includes(loc.pathname) ? current : [...current, loc.pathname])
  }, [loc.pathname])

  const loadInquiryNotifications = useCallback(async (announceNew: boolean) => {
    try {
      const result = await listInquiries({ page: 1, size: 5, status: 'pending' })
      const newest = result.list[0]
      if (announceNew && newest && latestInquiryID.current !== null && newest.id > latestInquiryID.current) {
        const added = result.list.filter((item) => item.id > (latestInquiryID.current || 0)).length
        notification.info({
          key: 'new-inquiry',
          message: added > 1 ? `${added} 条新增询盘` : '收到一条新增询盘',
          description: `${newest.name} · ${newest.email}`,
          placement: 'topRight',
          onClick: () => nav(`/operations/inquiries/${newest.id}`),
        })
      }
      if (newest) latestInquiryID.current = Math.max(latestInquiryID.current || 0, newest.id)
      setPendingInquiries(result.list)
      setPendingInquiryTotal(result.total)
    } catch {
      // 无询盘权限的账号不展示站内询盘通知。
    }
  }, [nav, notification])

  useEffect(() => {
    let active = true
    Promise.all([getMenus(), getPublicFileSettings()])
      .then(([nextMenus, fileSettings]) => {
        if (!active) return
        configureFileURLs(fileSettings)
        setMenus(nextMenus)
      })
      .catch(() => { if (active) nav('/login', { replace: true }) })
    return () => { active = false }
  }, [nav])

  useEffect(() => {
    if (!menus) return
    const allowedPaths = collectMenuPaths(menus)
    if (allowedPaths.has(permissionPath(menus, loc.pathname))) {
      lastPermissionRefreshPath.current = null
      return
    }
    if (lastPermissionRefreshPath.current === loc.pathname) return
    lastPermissionRefreshPath.current = loc.pathname
    setRefreshingPermissionPath(loc.pathname)
    void getMenus()
      .then(setMenus)
      .catch((error) => message.error((error as Error).message))
      .finally(() => setRefreshingPermissionPath((current) => current === loc.pathname ? null : current))
  }, [loc.pathname, menus, message])

  useEffect(() => {
    void loadInquiryNotifications(false)
    const timer = window.setInterval(() => void loadInquiryNotifications(true), 20_000)
    const refreshVisible = () => {
      if (document.visibilityState === 'visible') void loadInquiryNotifications(true)
    }
    document.addEventListener('visibilitychange', refreshVisible)
    return () => {
      window.clearInterval(timer)
      document.removeEventListener('visibilitychange', refreshVisible)
    }
  }, [loadInquiryNotifications])

  useEffect(() => {
    if (!menus) return
    if (loc.pathname === '/dashboard') {
      const fallbackPath = defaultPagePath(menus)
      if (fallbackPath !== '/dashboard') {
        nav(fallbackPath, { replace: true })
        return
      }
    }
    const title = pageTitle(menus, loc.pathname)
    setTabs((current) => {
      const existing = current.find((tab) => tab.path === loc.pathname)
      if (existing) return existing.title === title ? current
        : current.map((tab) => tab.path === loc.pathname ? { ...tab, title } : tab)
      return [...current, { path: loc.pathname, title }]
    })
  }, [loc.pathname, menus, nav])

  useEffect(() => {
    sessionStorage.setItem('admin-page-tabs', JSON.stringify(tabs))
  }, [tabs])

  useEffect(() => {
    const viewport = tabsViewportRef.current
    const list = tabsListRef.current
    if (!viewport || !list) return
    const updateScroll = () => {
      const maxScroll = Math.max(0, viewport.scrollWidth - viewport.clientWidth)
      const next = {
        overflow: maxScroll > 1,
        canScrollLeft: viewport.scrollLeft > 1,
        canScrollRight: viewport.scrollLeft < maxScroll - 1,
      }
      setTabScroll((current) => current.overflow === next.overflow &&
        current.canScrollLeft === next.canScrollLeft &&
        current.canScrollRight === next.canScrollRight ? current : next)
    }
    const observer = new ResizeObserver(updateScroll)
    observer.observe(viewport)
    observer.observe(list)
    viewport.addEventListener('scroll', updateScroll, { passive: true })
    const scrollWithWheel = (event: WheelEvent) => {
      if (viewport.scrollWidth <= viewport.clientWidth || Math.abs(event.deltaY) <= Math.abs(event.deltaX)) return
      event.preventDefault()
      const unit = event.deltaMode === 1 ? 16 : event.deltaMode === 2 ? viewport.clientWidth : 1
      viewport.scrollLeft += event.deltaY * unit
    }
    viewport.addEventListener('wheel', scrollWithWheel, { passive: false })
    updateScroll()
    return () => {
      observer.disconnect()
      viewport.removeEventListener('scroll', updateScroll)
      viewport.removeEventListener('wheel', scrollWithWheel)
    }
  }, [menus, tabs])

  useEffect(() => {
    const viewport = tabsViewportRef.current
    const list = tabsListRef.current
    const activeTab = Array.from(list?.querySelectorAll<HTMLElement>('[role="tab"]') || [])
      .find((tab) => tab.dataset.path === loc.pathname)
    if (!viewport || !activeTab) return
    const inset = 12
    const left = activeTab.offsetLeft
    const right = left + activeTab.offsetWidth
    if (left < viewport.scrollLeft + inset) {
      viewport.scrollTo({ left: Math.max(0, left - inset) })
    } else if (right > viewport.scrollLeft + viewport.clientWidth - inset) {
      viewport.scrollTo({ left: right - viewport.clientWidth + inset })
    }
  }, [loc.pathname, tabs, tabScroll.overflow])

  function scrollTabs(direction: -1 | 1) {
    const viewport = tabsViewportRef.current
    if (!viewport) return
    viewport.scrollBy({
      left: direction * Math.max(180, Math.round(viewport.clientWidth * .7)),
      behavior: window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'instant' : 'smooth',
    })
  }

  async function onLogout() {
    await logout()
    nav('/login', { replace: true })
  }

  async function quickBuild() {
    setQuickBuilding(true)
    try {
      const record = await triggerBuild('frontend')
      setQuickLogVersion(record.version)
      setQuickLogOpen(true)
      message.success(record.status === 'triggered' ? '已触发 Pages 云构建，配置部署通知后自动更新结果' : `已开始构建对外站点：${record.version}`)
    } catch (error) {
      message.error((error as Error).message)
    } finally {
      setQuickBuilding(false)
    }
  }

  function confirmQuickBuild() {
    modal.confirm({
      title: '确认构建并发布对外站点？',
      content: '系统将立即创建构建任务，完成后发布最新的对外站点静态产物。',
      okText: '开始构建',
      cancelText: '取消',
      onOk: quickBuild,
    })
  }

  const userMenu: MenuProps['items'] = [
    {
      key: 'profile',
      label: `${profile?.nickname || profile?.username || ''} (${profile?.email || ''})`,
      disabled: true,
    },
    { type: 'divider' },
    { key: 'account-settings', label: '账户设置', icon: <SettingOutlined />, onClick: () => setAccountSettingsOpen(true) },
    { key: 'logout', label: '退出登录', icon: <LogoutOutlined />, onClick: onLogout },
  ]

  if (!menus) {
    return <Spin size="large" fullscreen tip="正在加载菜单权限" />
  }
  const allowedPaths = collectMenuPaths(menus)
  const activePermissionPath = permissionPath(menus, loc.pathname)
  const canOpenCurrentPage = allowedPaths.has(activePermissionPath)
  const checkingCurrentPagePermission = !canOpenCurrentPage &&
    (refreshingPermissionPath === loc.pathname || lastPermissionRefreshPath.current !== loc.pathname)
  const menuTrail = findMenuTrail(menus, activePermissionPath)
  const currentTitle = pageTitle(menus, loc.pathname)
  const homePath = defaultPagePath(menus)
  const breadcrumbs = [
    { title: <Link to={homePath}><HomeOutlined /></Link> },
    ...menuTrail.map((menu, index) => ({
      title: index === menuTrail.length - 1 && menu.path === activePermissionPath
        ? <span>{currentTitle}</span>
        : menu.path ? <Link to={menu.path}>{menu.name}</Link> : <span>{menu.name}</span>,
    })),
  ]

  function closeTab(path: string) {
    const index = tabs.findIndex((tab) => tab.path === path)
    const remainingTabs = tabs.filter((tab) => tab.path !== path)
    const nextTabs = remainingTabs.length
      ? remainingTabs
      : [{ path: homePath, title: pageTitle(menus || [], homePath) }]
    setTabs(nextTabs)
    setVisitedPaths((current) => current.filter((visitedPath) => visitedPath !== path))
    setTabVersions((current) => ({ ...current, [path]: (current[path] || 0) + 1 }))
    delete tabLocations.current[path]
    if (path === loc.pathname) {
      const nextPath = nextTabs[Math.min(index, nextTabs.length - 1)].path
      nav(tabLocations.current[nextPath] || nextPath)
    }
  }

  function closeOtherTabs(path: string) {
    const target = tabs.find((tab) => tab.path === path)
    if (!target) return
    setTabs([target])
    setVisitedPaths((current) => current.filter((visitedPath) => visitedPath === path))
    for (const openPath of Object.keys(tabLocations.current)) {
      if (openPath !== path) delete tabLocations.current[openPath]
    }
    if (loc.pathname !== path) nav(tabLocations.current[path] || path)
  }

  function closeAllTabs() {
    const homeTab = { path: homePath, title: pageTitle(menus || [], homePath) }
    setTabs([homeTab])
    setVisitedPaths((current) => current.filter((visitedPath) => visitedPath === homePath))
    setTabVersions((current) => ({ ...current, [homePath]: (current[homePath] || 0) + 1 }))
    for (const openPath of Object.keys(tabLocations.current)) {
      if (openPath !== homePath) delete tabLocations.current[openPath]
    }
    if (loc.pathname !== homeTab.path) nav(tabLocations.current[homeTab.path] || homeTab.path)
  }

  function tabContextMenu(tab: PageTab): MenuProps {
    return {
      items: [
        { key: 'close', label: '关闭当前页签', onClick: () => closeTab(tab.path) },
        { key: 'close-others', label: '关闭其他页签', disabled: tabs.length <= 1, onClick: () => closeOtherTabs(tab.path) },
        { type: 'divider' },
        { key: 'close-all', label: '关闭全部页签', onClick: closeAllTabs },
      ],
    }
  }

  const allTabsMenu: MenuProps = {
    selectedKeys: [loc.pathname],
    items: tabs.map((tab) => ({ key: tab.path, label: tab.title, onClick: () => nav(tabLocations.current[tab.path] || tab.path) })),
  }

  const messageMenu: MenuProps['items'] = pendingInquiries.length
    ? [
        ...pendingInquiries.map((inquiry) => ({
          key: `inquiry-${inquiry.id}`,
          label: <div className="admin-inquiry-notice"><strong>{inquiry.name}</strong><span>{inquiry.email}</span><small>{new Date(inquiry.created_at).toLocaleString()}</small></div>,
          onClick: () => nav(`/operations/inquiries/${inquiry.id}`),
        })),
        { type: 'divider' as const },
        { key: 'all-inquiries', label: `查看全部待处理询盘（${pendingInquiryTotal}）`, onClick: () => nav('/operations/inquiries') },
      ]
    : [{ key: 'empty', label: '暂无待处理询盘', disabled: true }]

  return (
    <Layout className="admin-shell">
      <Sider className="admin-sider" collapsible collapsed={collapsed} onCollapse={setCollapsed} theme="light">
        <div
          style={{
            height: 56,
            margin: 8,
            display: 'flex',
            alignItems: 'center',
            justifyContent: collapsed ? 'center' : 'flex-start',
            gap: 10,
            overflow: 'hidden',
          }}
        >
          <img className={collapsed ? 'admin-brand-mark' : 'admin-brand-logo'} src={collapsed ? '/brand/starpleats-mark.png' : '/brand/starpleats-horizontal.png'} width={collapsed ? 444 : 1156} height={collapsed ? 438 : 208} alt="STARPLEATS" />
        </div>
        <Menu
          className="admin-menu"
          theme="light"
          mode="inline"
          selectedKeys={[activePermissionPath]}
          defaultOpenKeys={currentOpenKeys(menus, activePermissionPath)}
          items={toMenuItems(menus)}
        />
      </Sider>
      <Drawer
        rootClassName="admin-mobile-drawer"
        placement="left"
        width={280}
        open={mobileMenuOpen}
        onClose={() => setMobileMenuOpen(false)}
        title={
          <div className="admin-mobile-brand">
            <img className="admin-brand-logo" src="/brand/starpleats-horizontal.png" width={1156} height={208} alt="STARPLEATS" />
          </div>
        }
        styles={{ body: { padding: 0 } }}
      >
        <Menu
          className="admin-menu admin-mobile-menu"
          theme="light"
          mode="inline"
          selectedKeys={[activePermissionPath]}
          defaultOpenKeys={currentOpenKeys(menus, activePermissionPath)}
          items={toMenuItems(menus)}
          onClick={() => setMobileMenuOpen(false)}
        />
      </Drawer>
      <Layout className="admin-main">
        <div className="admin-topbar">
          <Header className="admin-header">
            <div className="admin-header-leading">
              <Button
                className="admin-icon-button admin-mobile-menu-trigger"
                type="text"
                icon={<MenuOutlined />}
                aria-label="打开后台菜单"
                aria-expanded={mobileMenuOpen}
                onClick={() => setMobileMenuOpen(true)}
              />
              <Breadcrumb className="admin-breadcrumb" items={breadcrumbs} />
            </div>
            <Space className="admin-header-actions" size={8}>
              <Select
                key={loc.pathname}
                className="admin-menu-search"
                showSearch
                allowClear
                suffixIcon={<SearchOutlined />}
                placeholder="搜索菜单"
                optionFilterProp="label"
                options={searchableMenus(menus)}
                onSelect={(path) => nav(path)}
              />
              <Button
                className="admin-icon-button admin-mobile-search-trigger"
                type="text"
                icon={<SearchOutlined />}
                aria-label="搜索菜单"
                onClick={() => setMobileSearchOpen(true)}
              />
              {profile?.roles.includes('admin') && (
                <Tooltip title="立即构建并发布对外站点">
                  <Button
                    className="admin-icon-button admin-build-button"
                    type="text"
                    icon={<PlayCircleOutlined />}
                    loading={quickBuilding}
                    onClick={confirmQuickBuild}
                    aria-label="构建发布"
                  />
                </Tooltip>
              )}
              <Dropdown menu={{ items: messageMenu }} placement="bottomRight" trigger={['click']} onOpenChange={(open) => { if (open) void loadInquiryNotifications(false) }}>
                <Tooltip title={pendingInquiryTotal ? `${pendingInquiryTotal} 条待处理询盘` : '询盘通知'}>
                  <Badge size="small" count={pendingInquiryTotal} overflowCount={99}>
                    <Button className="admin-icon-button" type="text" icon={<BellOutlined />} aria-label={pendingInquiryTotal ? `询盘通知，${pendingInquiryTotal} 条待处理` : '询盘通知'} />
                  </Badge>
                </Tooltip>
              </Dropdown>
              <Dropdown menu={{ items: userMenu }} placement="bottomRight">
                <Button className="admin-user-button" type="text">
                  <Space>
                    <Avatar size="small" icon={<UserOutlined />} />
                    <span>{profile?.nickname || profile?.username || '...'}</span>
                  </Space>
                </Button>
              </Dropdown>
            </Space>
          </Header>
          <div className="admin-tabs-shell">
            {tabScroll.overflow && <Tooltip title="向左滚动页签"><Button className="admin-tabs-nav" type="text" icon={<LeftOutlined />} aria-label="向左滚动页签" disabled={!tabScroll.canScrollLeft} onClick={() => scrollTabs(-1)} /></Tooltip>}
            <div
              className="admin-tabs"
              ref={tabsViewportRef}
              role="tablist"
              aria-label="已打开页面"
            >
            <div className="admin-tabs-list" ref={tabsListRef}>
              {tabs.map((tab) => (
                <Dropdown key={tab.path} menu={tabContextMenu(tab)} trigger={['contextMenu']}>
                  <div
                    className={`admin-tab${tab.path === loc.pathname ? ' is-active' : ''}`}
                    data-path={tab.path}
                    role="tab"
                    tabIndex={0}
                    aria-selected={tab.path === loc.pathname}
                    onClick={() => nav(tabLocations.current[tab.path] || tab.path)}
                    onMouseDown={(event) => { if (event.button === 1) event.preventDefault() }}
                    onAuxClick={(event) => {
                      if (event.button !== 1) return
                      event.preventDefault()
                      event.stopPropagation()
                      closeTab(tab.path)
                    }}
                    onKeyDown={(event) => {
                      if (event.key === 'Enter' || event.key === ' ') nav(tabLocations.current[tab.path] || tab.path)
                    }}
                  >
                    <span className="admin-tab-title">{tab.title}</span>
                    <button
                      className="admin-tab-close"
                      type="button"
                      aria-label={`关闭${tab.title}`}
                      onClick={(event) => { event.stopPropagation(); closeTab(tab.path) }}
                    >
                      <CloseOutlined />
                    </button>
                  </div>
                </Dropdown>
              ))}
            </div>
            </div>
            {tabScroll.overflow && <div className="admin-tabs-controls">
              <Tooltip title="向右滚动页签"><Button className="admin-tabs-nav" type="text" icon={<RightOutlined />} aria-label="向右滚动页签" disabled={!tabScroll.canScrollRight} onClick={() => scrollTabs(1)} /></Tooltip>
              <Dropdown menu={allTabsMenu} trigger={['click']} placement="bottomRight" overlayClassName="admin-tabs-dropdown">
                <Tooltip title="全部页签"><Button className="admin-tabs-nav" type="text" icon={<DownOutlined />} aria-label="全部页签" /></Tooltip>
              </Dropdown>
            </div>}
          </div>
        </div>
        {tabs.filter((tab) => (visitedPaths.includes(tab.path) || tab.path === loc.pathname) &&
          allowedPaths.has(permissionPath(menus, tab.path))).map((tab) => (
          <Activity
            key={`${tab.path}:${tabVersions[tab.path] || 0}`}
            mode={tab.path === loc.pathname ? 'visible' : 'hidden'}
          >
            <Content
              className={`admin-content${tab.path === '/dashboard' ? ' admin-content--flush' : ''}`}
              style={{ display: tab.path === loc.pathname ? undefined : 'none' }}
              aria-hidden={tab.path !== loc.pathname}
              inert={tab.path !== loc.pathname}
            >
              <AdminPageRoutes location={tab.path === loc.pathname
                ? `${loc.pathname}${loc.search}${loc.hash}`
                : tabLocations.current[tab.path] || tab.path} />
            </Content>
          </Activity>
        ))}
        {!canOpenCurrentPage && <Content className="admin-content">
          {checkingCurrentPagePermission
            ? <Spin size="large" style={{ display: 'block', margin: '80px auto' }} />
            : <Result status="403" title="403" subTitle="当前账号没有该页面权限" />}
        </Content>}
        <BuildLogDrawer
          open={quickLogOpen}
          version={quickLogVersion}
          onClose={() => setQuickLogOpen(false)}
        />
        {profile && <AccountSettingsModal
          open={accountSettingsOpen}
          profile={profile}
          onClose={() => setAccountSettingsOpen(false)}
          onProfileSaved={setProfile}
        />}
      </Layout>
      <Modal
        className="admin-mobile-search-modal"
        title="搜索菜单"
        open={mobileSearchOpen}
        footer={null}
        width={520}
        onCancel={() => setMobileSearchOpen(false)}
      >
        <Select
          className="admin-mobile-search-select"
          showSearch
          autoFocus
          placeholder="输入菜单名称"
          optionFilterProp="label"
          options={searchableMenus(menus)}
          onSelect={(path) => {
            nav(path)
            setMobileSearchOpen(false)
          }}
        />
      </Modal>
    </Layout>
  )
}

function AuthGate() {
  const loc = useLocation()
  const [, setAuthRevision] = useState(0)
  const [session, setSession] = useState<{ token: string; profile: Profile } | null>(null)
  const [error, setError] = useState('')
  const [retry, setRetry] = useState(0)
  const token = getToken()

  useEffect(() => {
    const refresh = () => setAuthRevision((value) => value + 1)
    window.addEventListener('iw-auth-changed', refresh)
    return () => window.removeEventListener('iw-auth-changed', refresh)
  }, [])

  useEffect(() => {
    if (!token) return
    let active = true
    setSession(null)
    setError('')
    void verifySession().then((profile) => {
      if (active && getToken() === token) setSession({ token, profile })
    }).catch((failure: unknown) => {
      if (active && getToken() === token) {
        setError(failure instanceof Error ? failure.message : '无法验证登录状态，请重试')
      }
    })
    return () => { active = false }
  }, [token, retry])

  if (!token) {
    return <Navigate to="/login" replace state={{ from: `${loc.pathname}${loc.search}${loc.hash}` }} />
  }
  if (error) {
    return <Result status="error" title="无法验证登录状态" subTitle={error}
      extra={<Button type="primary" onClick={() => { setError(''); setRetry((value) => value + 1) }}>重试</Button>} />
  }
  if (!session || session.token !== token) {
    return <Spin size="large" fullscreen tip="正在验证登录状态" />
  }
  if (loc.pathname === '/') {
    return <Navigate to={`/dashboard${loc.search}${loc.hash}`} replace />
  }
  return <Shell key={token} initialProfile={session.profile} />
}

function AntdAppShell({ children }: { children: React.ReactNode }) {
  // 后台英语组件统一采用英国地区格式，避免回退到美国语义。
  return (
    <ConfigProvider
      locale={enGB}
      theme={{
        token: { colorPrimary: '#409eff', borderRadius: 8 },
        algorithm: theme.defaultAlgorithm,
      }}
    >
      <AntdApp>
        <AdminMessageBridge />
        {children}
      </AntdApp>
    </ConfigProvider>
  )
}

function AdminMessageBridge() {
  const { message } = AntdApp.useApp()

  useEffect(() => {
    bindAdminMessage(message)
    return () => bindAdminMessage(null)
  }, [message])

  return null
}

const AdminPageRoutes = memo(function AdminPageRoutes({ location }: { location: string }) {
  return (
    <Routes location={location}>
          <Route path="/dashboard" element={<Dashboard />} />
          <Route path="/product/categories" element={<CatalogCategories />} />
          <Route path="/product/products" element={<CatalogProducts />} />
          <Route path="/product/attributes" element={<CatalogAttributes />} />
          <Route path="/product/products/new" element={<CatalogProductEditor mode="create" />} />
          <Route path="/product/products/:id" element={<CatalogProductEditor mode="edit" />} />
          <Route path="/content/blog" element={<ContentList type="blog" />} />
          <Route path="/content/blog/new" element={<ContentEditor type="blog" />} />
          <Route path="/content/blog/:id/edit" element={<ContentEditor type="blog" />} />
          <Route path="/content/knowledge" element={<ContentList type="knowledge" />} />
          <Route path="/content/knowledge/new" element={<ContentEditor type="knowledge" />} />
          <Route path="/content/knowledge/:id/edit" element={<ContentEditor type="knowledge" />} />
          <Route path="/content/page" element={<ContentList type="page" />} />
          <Route path="/content/page/new" element={<ContentEditor type="page" />} />
          <Route path="/content/page/:id/edit" element={<ContentEditor type="page" />} />
          <Route path="/content/legal" element={<LegalPages />} />
          <Route path="/content/page-paths" element={<PagePaths />} />
          <Route path="/system/users" element={<UsersPage />} />
          <Route path="/system/salespeople" element={<SalespeoplePage />} />
          <Route path="/system/roles" element={<RolesPage />} />
          <Route path="/system/permissions" element={<PermissionsPage />} />
          <Route path="/system/logs" element={<LogsPage />} />
          <Route path="/system/files" element={<FileManagerPage />} />
          <Route path="/system/i18n" element={<InternationalizationPage />} />
          <Route path="/system/email" element={<EmailSettingsPage />} />
          <Route path="/system/site-mailboxes" element={<SiteMailboxesPage />} />
          <Route path="/system/ai" element={<AISettingsPage />} />
          <Route path="/system/site" element={<SiteSettingsPage />} />
          <Route path="/system/security" element={<SecuritySettingsPage />} />
          <Route path="/system/notifications" element={<NotificationSettingsPage />} />
          <Route path="/build" element={<BuildPage />} />
          <Route path="/operations" element={<OperationsPage />} />
          <Route path="/operations/crawler-logs" element={<CrawlerLogsPage />} />
          <Route path="/operations/traffic-sources" element={<TrafficSourcesPage />} />
          <Route path="/operations/providers" element={<ProvidersPage />} />
          <Route path="/operations/citation-monitor" element={<CitationMonitorPage />} />
          <Route path="/email/inbox" element={<EmailInboxPage />} />
          <Route path="/email/contacts" element={<EmailContactsPage />} />
          <Route path="/email/inbox/:id" element={<EmailDetailPage />} />
          <Route path="/operations/inventory-price-broadcast" element={<InventoryPriceBroadcastPage />} />
          <Route path="/operations/marketing-campaigns" element={<MarketingCampaignsPage />} />
          <Route path="/operations/marketing-campaigns/new" element={<MarketingCampaignEditorPage />} />
          <Route path="/operations/marketing-campaigns/:id/edit" element={<MarketingCampaignEditorPage />} />
          <Route path="/email/drafts" element={<EmailDraftsPage />} />
          <Route path="/email/compose" element={<EmailComposerPage />} />
          <Route path="/email/compose/:id" element={<EmailComposerPage />} />
          <Route path="/email/templates" element={<MarketingTemplatesPage />} />
          <Route path="/email/templates/new" element={<MarketingTemplateEditorPage />} />
          <Route path="/email/templates/:id/edit" element={<MarketingTemplateEditorPage />} />
          <Route path="/email/send-logs" element={<MarketingSendLogsPage />} />
          <Route path="/email/stats" element={<MarketingStatsPage />} />
          <Route path="/email/unsubscribed" element={<UnsubscribedSubscribersPage />} />
          <Route path="/email/trash" element={<EmailTrashPage />} />
          <Route path="/email/sent" element={<EmailSentPage />} />
          <Route path="/email/sent/:id" element={<EmailSentDetailPage />} />
          <Route path="/operations/price-updates" element={<PriceUpdatesPage />} />
          <Route path="/operations/email-drafts" element={<Navigate to="/email/drafts" replace />} />
          <Route path="/operations/email-compose/*" element={<Navigate to="/email/compose" replace />} />
          <Route path="/operations/marketing-templates/*" element={<Navigate to="/email/templates" replace />} />
          <Route path="/operations/marketing-send-logs" element={<Navigate to="/email/send-logs" replace />} />
          <Route path="/operations/marketing-stats" element={<Navigate to="/email/stats" replace />} />
          <Route path="/operations/unsubscribed-subscribers" element={<Navigate to="/email/unsubscribed" replace />} />
          <Route path="/operations/inquiries" element={<InquiriesPage />} />
          <Route path="/operations/inquiries/:id" element={<InquiryDetailPage />} />
          <Route path="*" element={<Navigate to="/dashboard" replace />} />
    </Routes>
  )
})

export default function App() {
  return (
    <AntdAppShell>
      <Routes>
        <Route path="/login" element={<Login />} />
        <Route path="/*" element={<AuthGate />} />
      </Routes>
    </AntdAppShell>
  )
}
