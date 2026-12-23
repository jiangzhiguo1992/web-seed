<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import {
  Avatar,
  Badge,
  Breadcrumb,
  Button,
  Chart,
  CommandPalette,
  DataGrid,
  DatePicker,
  Dialog,
  Drawer,
  DropdownMenu,
  Popover,
  Progress,
  Select,
  Spinner,
  Switch,
  Table,
  Tabs,
  Tooltip,
} from '@webseed/ui-kit'
import type { ChartSeries, SelectOption, TabItem, TableColumn, TableRow } from '@webseed/ui-kit'
import CurrentAccount from './shared/CurrentAccountHost.vue'
import CommonToastHost from './shared/CommonToastHost.vue'
import CommonAlertHost from './shared/CommonAlertHost.vue'
import PageShell from './shared/PageShell.vue'
import WidgetHarness from './generated/WidgetHarness.vue'
import { openCommonToast } from './shared/common-toast'
import { useAccountActions } from './shared/useAccountActions'
import { createApiClient } from '@webseed/api-client'
import { pageFromPath, pageRouteFromPath } from './shared/page-route'

const routeMatch = pageRouteFromPath(window.location.pathname)
const isCurrentAccount = window.location.pathname === '/me'
const managedPage = isCurrentAccount ? '' : routeMatch?.page ?? pageFromPath(window.location.pathname) ?? ''
const routeParams = routeMatch?.params
const transport = createApiClient()
const pageApi = {
  call: (operation: string, params: Record<string, unknown>) => transport.call(operation as never, params as never),
  can: () => true,
}

const open = ref(false)
const role = ref('admin')
const tab = ref('overview')
const selected = ref<string[]>([])
const notify = ref(true)
const popoverOpen = ref(false)
const drawerOpen = ref(false)
const menuItems = [
  { label: '编辑', value: 'edit' },
  { label: '删除', value: 'delete' },
]
const onMenuSelect = (value: string) => openCommonToast(`已选择 ${value}`)
const commandOpen = ref(false)
const dateValue = ref('2026-11-27')
const { commands, onCommand } = useAccountActions()

function onKeydown(event: KeyboardEvent) {
  if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
    event.preventDefault()
    commandOpen.value = true
  }
}
onMounted(() => window.addEventListener('keydown', onKeydown))
onUnmounted(() => window.removeEventListener('keydown', onKeydown))

const roles: SelectOption[] = [
  { value: 'admin', label: '管理员' },
  { value: 'auditor', label: '审计员' },
  { value: 'viewer', label: '只读' },
]

const tabs: TabItem[] = [
  { value: 'overview', label: '概览' },
  { value: 'members', label: '成员' },
  { value: 'settings', label: '设置' },
]

const columns: TableColumn[] = [
  { key: 'account', label: '账号' },
  { key: 'role', label: '角色' },
  { key: 'status', label: '状态' },
  { key: 'updated', label: '更新时间', align: 'right' },
]

const rows: TableRow[] = [
  { id: '1', account: 'admin', role: '管理员', status: '启用', updated: '2026-11-27' },
  { id: '2', account: 'auditor', role: '审计员', status: '停用', updated: '2026-11-26' },
]

const chartLabels = ['7月', '8月', '9月', '10月', '11月']
const chartSeries: ChartSeries[] = [
  { label: '新增', values: [120, 168, 142, 210, 184] },
  { label: '停用', values: [12, 9, 18, 14, 11] },
]
</script>

<template>
  <PageShell v-if="managedPage" :page="managedPage" :api="pageApi" :route-params="routeParams" />
  <CurrentAccount v-else-if="isCurrentAccount" />
  <main v-else class="ui-page p-8">
    <header class="flex flex-wrap items-center justify-between gap-4">
      <div>
        <h1 class="ui-text-heading-1">web-seed admin</h1>
        <p class="ui-text-body-sm text-text-muted mt-2">
          管理端骨架：组件行为来自 Reka UI，视觉来自样式契约。
        </p>
      </div>
      <div class="flex flex-wrap gap-2">
        <Button intent="primary">Primary</Button>
        <Button intent="secondary">Secondary</Button>
        <Button intent="ghost">Ghost</Button>
        <Button intent="danger" disabled>Disabled</Button>
      </div>
    </header>

    <section class="ui-section ui-section--card mt-6">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <h2 class="ui-text-heading-2">账号列表</h2>
        <Dialog v-model:open="open" title="确认操作" description="此操作会立即生效，请确认。">
          <template #trigger>
            <Button intent="primary">打开对话框</Button>
          </template>
          <p class="ui-text-body-sm">对话框内容由 Reka UI 管理焦点与关闭行为。</p>
          <template #footer>
            <Button intent="secondary" @click="open = false">取消</Button>
            <Button intent="danger" @click="open = false">确认</Button>
          </template>
        </Dialog>
      </div>
      <Table
        class="mt-4"
        :columns="columns"
        :rows="rows"
        row-key="id"
        caption="账号列表"
      >
        <template #cell-status="{ value }">
          <span class="ui-badge">{{ value }}</span>
        </template>
      </Table>
    </section>

    <section class="ui-section ui-section--card mt-6">
      <h2 class="ui-text-heading-2">数据选择</h2>
      <p class="ui-text-body-sm text-text-muted mt-2">DataGrid 使用 grid 语义和 aria-selected；Table 保持只读。</p>
      <DataGrid
        v-model:selectedKeys="selected"
        class="mt-4"
        :columns="columns"
        :rows="rows"
        row-key="id"
        label="可选账号"
        caption="可选账号"
      >
        <template #cell-status="{ value }">
          <span class="ui-badge">{{ value }}</span>
        </template>
      </DataGrid>
      <p class="ui-text-body-sm text-text-muted mt-2">已选择 {{ selected.length }} 项</p>
    </section>

    <section class="ui-section ui-section--card mt-6">
      <h2 class="ui-text-heading-2">交互组件</h2>
      <div class="mt-4 flex flex-wrap items-end gap-4">
        <div class="min-w-48">
          <span class="ui-text-label">角色</span>
          <Select v-model="role" :options="roles" label="角色" class="mt-2" />
        </div>
        <Button intent="secondary" @click="openCommonToast('已保存', 'success')">显示提示</Button>
      </div>
      <Tabs v-model="tab" :tabs="tabs" label="账号视图" class="mt-6">
        <template #panel-overview>
          <p class="ui-text-body-sm text-text-muted">当前视图：overview</p>
        </template>
        <template #panel-members>
          <p class="ui-text-body-sm text-text-muted">当前视图：members</p>
        </template>
        <template #panel-settings>
          <p class="ui-text-body-sm text-text-muted">当前视图：settings</p>
        </template>
      </Tabs>
      <div class="mt-4 flex flex-wrap items-center gap-4">
        <Tooltip content="工具提示内容">
          <Button intent="secondary">悬停提示</Button>
        </Tooltip>
        <Popover v-model:open="popoverOpen">
          <template #trigger>
            <Button intent="secondary">打开浮层</Button>
          </template>
          <p class="ui-text-body-sm">浮层内容由 Reka UI 管理焦点。</p>
        </Popover>
        <Drawer v-model:open="drawerOpen" title="抽屉" description="从右侧滑入" side="right">
          <template #trigger>
            <Button intent="secondary">打开抽屉</Button>
          </template>
          <p class="ui-text-body-sm">抽屉内容。</p>
        </Drawer>
        <Switch v-model="notify" label="通知" />
        <Progress :value="64" />
        <Spinner />
        <Avatar alt="管理员" size="md" />
        <Badge variant="success">启用</Badge>
        <Breadcrumb :items="[{ label: '首页', href: '#' }, { label: '账号' }]" />
        <DropdownMenu :items="menuItems" @select="onMenuSelect" />
        <DatePicker v-model="dateValue" label="日期" />
        <Button intent="secondary" @click="commandOpen = true">命令面板</Button>
        <CommandPalette v-model:open="commandOpen" :items="commands" @select="onCommand" />
      </div>
    </section>

    <section class="ui-section ui-section--card mt-6">
      <h2 class="ui-text-heading-2">生成式结构组件</h2>
      <p class="ui-text-body-sm text-text-muted mt-2">FlexRow/FlexColumn、Icon/BlockButton、TableList/TableTree、Drawer 侧向由契约生成，页面不再选择结构 variant。</p>
      <WidgetHarness />
    </section>

    <section class="ui-section ui-section--card mt-6">
      <h2 class="ui-text-heading-2">图表</h2>
      <p class="ui-text-body-sm text-text-muted mt-2">Chart 使用 Chart.js 渲染，数据表回退由组件内置。</p>
      <Chart class="mt-4" type="line" title="账号趋势" :labels="chartLabels" :series="chartSeries" />
    </section>

  </main>
  <CommonToastHost />
  <CommonAlertHost />
</template>
