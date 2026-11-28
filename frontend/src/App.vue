<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import NavIcon from './components/NavIcon.vue'
import { currentUser, signOut } from './auth'

const route = useRoute()
const router = useRouter()

const navItems = [
  { path: '/', label: 'Home', icon: 'home' },
  { path: '/reminders', label: 'Reminders', icon: 'reminders' },
  { path: '/customers', label: 'Customers', icon: 'customers' },
  { path: '/invoices', label: 'Invoices', icon: 'invoices' },
  { path: '/receive-payments', label: 'Receive Payments', icon: 'customers' },
  { path: '/sales-receipts', label: 'Sales Receipts', icon: 'sales-receipt' },
  { path: '/credit-memos', label: 'Credit Memos', icon: 'credit-memo' },
  { path: '/estimates', label: 'Estimates', icon: 'estimates' },
  { path: '/time-tracking', label: 'Time', icon: 'time' },
  { path: '/vendors', label: 'Vendors', icon: 'vendors' },
  { path: '/purchase-orders', label: 'Purchase Orders', icon: 'purchase-orders' },
  { path: '/bills', label: 'Bills', icon: 'bills' },
  { path: '/vendor-credits', label: 'Vendor Credits', icon: 'bills' },
  { path: '/expenses', label: 'Expenses', icon: 'expenses' },
  { path: '/banking', label: 'Banking', icon: 'banking' },
  { path: '/bank-feeds', label: 'Bank Feeds', icon: 'bank-feeds' },
  { path: '/reconciliation', label: 'Reconcile', icon: 'reconciliation' },
  { path: '/payroll', label: 'Payroll', icon: 'payroll' },
  { path: '/attachments', label: 'Documents', icon: 'attachments' },
  { path: '/items', label: 'Items', icon: 'items' },
  { path: '/inventory', label: 'Inventory', icon: 'inventory' },
  { path: '/tax-codes', label: 'Sales Tax', icon: 'tax' },
  { path: '/sales-tax-payments', label: 'Pay Sales Tax', icon: 'tax' },
  { path: '/budgets', label: 'Budgets', icon: 'budgets' },
  { path: '/recurring', label: 'Recurring', icon: 'recurring' },
  { path: '/accounts', label: 'Accounts', icon: 'accounts' },
  { path: '/journal-entries', label: 'Journal Entries', icon: 'journal' },
  { path: '/reports', label: 'Reports', icon: 'reports' },
  { path: '/company', label: 'Company', icon: 'company' },
]

const menus = [
  {
    label: 'File',
    items: [
      { label: 'New Company…', disabled: true },
      { label: 'Open Company…', disabled: true },
      { separator: true },
      { label: 'Print', action: () => window.print() },
      { separator: true },
      { label: 'Sign Out', action: signOut },
    ],
  },
  {
    label: 'Edit',
    items: [
      { label: 'Find…', disabled: true },
      { label: 'Preferences…', path: '/company' },
    ],
  },
  {
    label: 'View',
    items: navItems.map((item) => ({ label: item.label, path: item.path })),
  },
  {
    label: 'Lists',
    items: [
      { label: 'Chart of Accounts', path: '/accounts' },
      { label: 'Customers', path: '/customers' },
      { label: 'Vendors', path: '/vendors' },
      { label: 'Items', path: '/items' },
      { label: 'Invoices', path: '/invoices' },
      { label: 'Sales Receipts', path: '/sales-receipts' },
      { label: 'Credit Memos', path: '/credit-memos' },
      { label: 'Estimates', path: '/estimates' },
      { label: 'Bills', path: '/bills' },
      { label: 'Purchase Orders', path: '/purchase-orders' },
      { label: 'Expenses', path: '/expenses' },
      { label: 'Bank Accounts', path: '/banking' },
      { label: 'Bank Feeds', path: '/bank-feeds' },
      { label: 'Reconciliations', path: '/reconciliation' },
      { label: 'Employees', path: '/payroll' },
      { label: 'Attachments', path: '/attachments' },
      { label: 'Sales Tax Codes', path: '/tax-codes' },
      { label: 'Sales Tax Payments', path: '/sales-tax-payments' },
      { label: 'Vendor Credits', path: '/vendor-credits' },
      { label: 'Recurring Transactions', path: '/recurring' },
    ],
  },
  {
    label: 'Activities',
    items: [
      { label: 'Create Invoices', path: '/invoices/new' },
      { label: 'Create Sales Receipts', path: '/sales-receipts' },
      { label: 'Create Credit Memos', path: '/credit-memos' },
      { label: 'Create Estimates', path: '/estimates/new' },
      { label: 'Receive Payments', path: '/receive-payments' },
      { label: 'Enter Time', path: '/time-tracking' },
      { label: 'Enter Bills', path: '/bills/new' },
      { label: 'Pay Bills', path: '/bill-payments' },
      { label: 'Apply Vendor Credits', path: '/vendor-credits' },
      { label: 'Pay Sales Tax', path: '/sales-tax-payments' },
      { label: 'Create Purchase Orders', path: '/purchase-orders/new' },
      { label: 'Enter Expenses', path: '/expenses' },
      { label: 'Payroll', path: '/payroll' },
      { label: 'Download Bank Transactions', path: '/bank-feeds' },
      { label: 'Reconcile Bank Account', path: '/reconciliation' },
      { label: 'Write Checks', path: '/banking' },
      { label: 'Make Deposits', path: '/banking' },
      { label: 'Inventory Adjustments', path: '/inventory' },
      { label: 'Make Journal Entries', path: '/journal-entries' },
    ],
  },
  {
    label: 'Reports',
    items: [
      { label: 'Company Snapshot', path: '/reports?report=summary' },
      { label: 'Profit & Loss', path: '/reports?report=profit-and-loss' },
      { label: 'Balance Sheet', path: '/reports?report=balance-sheet' },
      { label: 'General Ledger', path: '/reports?report=general-ledger' },
      { label: 'Trial Balance', path: '/reports?report=trial-balance' },
      { label: 'A/R Aging', path: '/reports?report=ar-aging' },
      { label: 'A/P Aging', path: '/reports?report=ap-aging' },
      { label: 'Sales by Customer', path: '/reports?report=sales-by-customer' },
      { label: 'Sales by Item', path: '/reports?report=sales-by-item' },
      { label: 'Sales Receipts', path: '/reports?report=sales-receipts' },
      { label: 'Credit Memos', path: '/reports?report=credit-memos' },
      { label: 'General Journal', path: '/reports?report=general-journal' },
      { label: 'Purchases by Vendor', path: '/reports?report=purchases-by-vendor' },
      { label: 'Budget vs. Actual', path: '/reports?report=budget-vs-actual' },
      { label: 'Sales Tax Liability', path: '/reports?report=sales-tax-liability' },
      { label: 'Cash Flow', path: '/reports?report=cash-flow' },
      { label: 'Payroll Summary', path: '/reports?report=payroll-summary' },
      { label: 'Payroll Taxes', path: '/reports?report=payroll-taxes' },
      { label: 'Payroll Filings', path: '/payroll-filings' },
      { label: 'Employee Earnings', path: '/payroll-filings?report=employee-earnings' },
    ],
  },
  {
    label: 'Company',
    items: [
      { label: 'Reminders', path: '/reminders' },
      { label: 'Company Information', path: '/company' },
      { label: 'Preferences', path: '/company?tab=preferences' },
      { label: 'Users & Permissions', path: '/company?tab=users' },
      { label: 'Chart of Accounts', path: '/accounts' },
      { label: 'Journal Entries', path: '/journal-entries' },
      { label: 'Payroll', path: '/payroll' },
      { label: 'Bank Feeds', path: '/bank-feeds' },
      { label: 'Documents', path: '/attachments' },
      { label: 'Audit Log', path: '/audit-log' },
      { label: 'Budgets', path: '/budgets' },
      { label: 'Sales Tax Codes', path: '/tax-codes' },
      { label: 'Recurring Transactions', path: '/recurring' },
    ],
  },
  { label: 'Help', items: [{ label: 'About FOSSBoooks', disabled: true }] },
]

const openMenu = ref(-1)
const tabs = ref([])
const today = new Date().toLocaleDateString(undefined, { month: 'short', day: 'numeric', year: 'numeric' })

const currentLabel = computed(() => route.meta.title || 'Home')
const activeNav = computed(() => route.meta.nav || '/')
const isLogin = computed(() => route.path === '/login')
const user = computed(() => currentUser() || {})
const userLabel = computed(() => user.value.full_name || user.value.username || 'User')

function toggleMenu(index) {
  openMenu.value = openMenu.value === index ? -1 : index
}

function closeMenus() {
  openMenu.value = -1
}

function onKeydown(e) {
  if (e.key === 'Escape') {
    closeMenus()
    return
  }
  if (!(e.ctrlKey || e.metaKey) || !e.shiftKey) return
  const shortcuts = {
    i: '/invoices/new',
    e: '/estimates/new',
    b: '/bills/new',
    p: '/purchase-orders/new',
    r: '/reports',
  }
  const path = shortcuts[e.key.toLowerCase()]
  if (path) {
    e.preventDefault()
    router.push(path)
  }
}

function runMenuItem(item) {
  closeMenus()
  if (item.path) router.push(item.path)
  else if (item.action) item.action()
}

function addTab() {
  if (!route.meta.title) return
  const tab = {
    path: route.fullPath,
    label: route.meta.title,
    icon: route.meta.icon || 'reports',
  }
  const existing = tabs.value.find((item) => item.path === tab.path)
  if (existing) {
    existing.label = tab.label
    existing.icon = tab.icon
    return
  }
  tabs.value.push(tab)
}

function closeTab(tab) {
  const index = tabs.value.findIndex((item) => item.path === tab.path)
  if (index === -1) return
  tabs.value.splice(index, 1)
  if (route.fullPath === tab.path) {
    const next = tabs.value[index] || tabs.value[index - 1]
    router.push(next ? next.path : '/')
  }
}

watch(() => [route.fullPath, route.meta.title], addTab, { immediate: true })

onMounted(() => {
  addTab()
  document.addEventListener('click', closeMenus)
  window.addEventListener('keydown', onKeydown)
})
onBeforeUnmount(() => {
  document.removeEventListener('click', closeMenus)
  window.removeEventListener('keydown', onKeydown)
})
</script>

<template>
  <div v-if="isLogin" class="login-view"><RouterView /></div>
  <div v-else class="app-shell">
    <header class="company-bar">
      <span class="company-mark">FB</span>
      <span class="app-name">FOSSBoooks</span>
      <span class="app-tag">Desktop</span>
      <span class="divider">|</span>
      <span class="company-name">Sample Company, Inc.</span>
      <span class="spacer"></span>
      <span class="company-meta">{{ today }}</span>
      <span class="user-chip" :title="`Signed in as ${userLabel}`">
        <NavIcon name="users" :size="12" />
        <strong>{{ userLabel }}</strong>
        <span v-if="user.role" class="role-tag">({{ user.role }})</span>
      </span>
      <button class="signout-btn" type="button" @click="signOut">Sign Out</button>
    </header>

    <nav class="menu-bar" aria-label="Main menu">
      <div v-for="(menu, index) in menus" :key="menu.label" class="menu">
        <button type="button" :class="{ open: openMenu === index }" @click.stop="toggleMenu(index)">{{ menu.label }}</button>
        <div v-if="openMenu === index" class="menu-popup" @click.stop>
          <template v-for="(item, itemIndex) in menu.items" :key="itemIndex">
            <div v-if="item.separator" class="menu-sep"></div>
            <button v-else type="button" :disabled="item.disabled" @click="runMenuItem(item)">{{ item.label }}</button>
          </template>
        </div>
      </div>
    </nav>

    <div class="app-main">
      <aside class="icon-rail" aria-label="Navigation">
        <RouterLink
          v-for="item in navItems"
          :key="item.path"
          :to="item.path"
          class="rail-item"
          :class="{ active: activeNav === item.path }"
          :title="item.label"
        >
          <span class="rail-icon"><NavIcon :name="item.icon" :size="25" /></span>
          <span class="rail-label" :class="{ 'is-long': item.label.length > 10 }">{{ item.label }}</span>
        </RouterLink>
      </aside>

      <div class="workspace">
        <div class="tab-strip" role="tablist" aria-label="Open windows">
          <div
            v-for="tab in tabs"
            :key="tab.path"
            class="workspace-tab"
            :class="{ active: route.fullPath === tab.path }"
            role="tab"
            :aria-selected="route.fullPath === tab.path"
            @click="router.push(tab.path)"
          >
            <NavIcon :name="tab.icon" :size="13" />
            <span>{{ tab.label }}</span>
            <button class="tab-close" type="button" :aria-label="`Close ${tab.label}`" @click.stop="closeTab(tab)">×</button>
          </div>
        </div>

        <main class="workspace-view"><RouterView /></main>
      </div>
    </div>

    <footer class="status-bar">
      <span><strong>{{ currentLabel }}</strong></span>
      <span>Ready</span>
      <span class="status-spacer"></span>
      <span>FOSSBoooks Desktop</span>
      <span>Sample Company, Inc.</span>
    </footer>
  </div>
</template>
