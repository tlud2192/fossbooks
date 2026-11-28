<script setup>
import { computed, onMounted, ref } from 'vue'
import { api } from '../api'
import NavIcon from '../components/NavIcon.vue'

const summary = ref(null)
const recent = ref([])
const error = ref('')
const recentError = ref('')
const refreshing = ref(false)

const sections = [
  {
    title: 'Customers',
    icon: 'customers',
    items: [
      { label: 'Create Invoices', icon: 'invoices', path: '/invoices/new' },
      { label: 'Invoices', icon: 'invoices', path: '/invoices' },
      { label: 'Sales Receipts', icon: 'sales-receipt', path: '/sales-receipts' },
      { label: 'Credit Memos', icon: 'credit-memo', path: '/credit-memos' },
      { label: 'Estimates', icon: 'estimates', path: '/estimates' },
      { label: 'Customers', icon: 'customers', path: '/customers' },
      { label: 'Receive Payments', icon: 'customers', path: '/receive-payments' },
      { label: 'Time Tracking', icon: 'time', path: '/time-tracking' },
    ],
  },
  {
    title: 'Vendors',
    icon: 'vendors',
    items: [
      { label: 'Vendors', icon: 'vendors', path: '/vendors' },
      { label: 'Purchase Orders', icon: 'purchase-orders', path: '/purchase-orders' },
      { label: 'Bills', icon: 'bills', path: '/bills' },
      { label: 'Pay Bills', icon: 'bills', path: '/bill-payments' },
      { label: 'Vendor Credits', icon: 'bills', path: '/vendor-credits' },
      { label: 'Enter Expenses', icon: 'expenses', path: '/expenses' },
      { label: 'Write Checks', icon: 'banking', path: '/banking' },
      { label: 'Items', icon: 'items', path: '/items' },
      { label: 'Inventory', icon: 'inventory', path: '/inventory' },
    ],
  },
  {
    title: 'Banking',
    icon: 'banking',
    items: [
      { label: 'Bank Accounts', icon: 'banking', path: '/banking' },
      { label: 'Bank Feeds', icon: 'bank-feeds', path: '/bank-feeds' },
      { label: 'Bank Reconciliation', icon: 'reconciliation', path: '/reconciliation' },
      { label: 'Chart of Accounts', icon: 'accounts', path: '/accounts' },
      { label: 'Recurring', icon: 'recurring', path: '/recurring' },
    ],
  },
  {
    title: 'Reports',
    icon: 'reports',
    items: [
      { label: 'Reports', icon: 'reports', path: '/reports?report=summary' },
      { label: 'Company Snapshot', icon: 'reports', path: '/reports?report=summary' },
      { label: 'Profit & Loss', icon: 'reports', path: '/reports?report=profit-and-loss' },
      { label: 'Balance Sheet', icon: 'reports', path: '/reports?report=balance-sheet' },
      { label: 'A/R Aging', icon: 'customers', path: '/reports?report=ar-aging' },
      { label: 'A/P Aging', icon: 'vendors', path: '/reports?report=ap-aging' },
      { label: 'Sales by Customer', icon: 'customers', path: '/reports?report=sales-by-customer' },
      { label: 'General Journal', icon: 'journal', path: '/reports?report=general-journal' },
      { label: 'Budget vs. Actual', icon: 'budgets', path: '/reports?report=budget-vs-actual' },
      { label: 'Payroll Summary', icon: 'payroll', path: '/reports?report=payroll-summary' },
      { label: 'Payroll Filings', icon: 'payroll', path: '/payroll-filings' },
    ],
  },
  {
    title: 'Company',
    icon: 'company',
    items: [
      { label: 'Reminders', icon: 'reminders', path: '/reminders' },
      { label: 'Payroll', icon: 'payroll', path: '/payroll' },
      { label: 'Company Info', icon: 'company', path: '/company' },
      { label: 'Users & Permissions', icon: 'users', path: '/company?tab=users' },
      { label: 'Documents', icon: 'attachments', path: '/attachments' },
      { label: 'Audit Log', icon: 'audit', path: '/audit-log' },
      { label: 'Sales Tax Codes', icon: 'tax', path: '/tax-codes' },
      { label: 'Pay Sales Tax', icon: 'tax', path: '/sales-tax-payments' },
      { label: 'Budgets', icon: 'budgets', path: '/budgets' },
      { label: 'Chart of Accounts', icon: 'accounts', path: '/accounts' },
    ],
  },
]

const today = computed(() => new Date().toLocaleDateString())
const money = (value) => `$${Number(value ?? 0).toFixed(2)}`

function dateOf(row, field) {
  return String(row?.[field] ?? row?.created_at ?? '')
}

async function loadSummary() {
  error.value = ''
  try {
    summary.value = await api.get('/reports/summary')
  } catch (e) {
    summary.value = null
    error.value = e.message
  }
}

async function loadRecent() {
  recentError.value = ''
  try {
    const sources = [
      { path: '/invoices', kind: 'Invoice', pathTo: '/invoices', dateField: 'issue_date', name: (r) => r.customer_name || `Customer #${r.customer_id ?? ''}`, amount: (r) => r.total },
      { path: '/estimates', kind: 'Estimate', pathTo: '/estimates', dateField: 'estimate_date', name: (r) => r.customer_name || `Customer #${r.customer_id ?? ''}`, amount: (r) => r.total },
      { path: '/bills', kind: 'Bill', pathTo: '/bills', dateField: 'bill_date', name: (r) => r.vendor_name || `Vendor #${r.vendor_id ?? ''}`, amount: (r) => r.total },
      { path: '/expenses', kind: 'Expense', pathTo: '/expenses', dateField: 'expense_date', name: (r) => r.vendor || r.description || 'Expense', amount: (r) => r.amount },
    ]
    const results = await Promise.allSettled(sources.map((source) => api.get(source.path)))
    const rows = results.flatMap((result, index) => {
      if (result.status !== 'fulfilled') return []
      const source = sources[index]
      const list = Array.isArray(result.value) ? result.value : []
      return list.map((row) => ({
        id: `${source.kind.toLowerCase()}-${row.id}`,
        number: `#${row.id ?? ''}`,
        type: source.kind,
        name: source.name(row),
        date: dateOf(row, source.dateField),
        amount: source.amount(row),
        path: source.pathTo,
      }))
    })
    rows.sort((a, b) => String(b.date).localeCompare(String(a.date)))
    recent.value = rows.slice(0, 5)
  } catch (e) {
    recent.value = []
    recentError.value = e.message
  }
}

async function refresh() {
  if (refreshing.value) return
  refreshing.value = true
  try {
    await Promise.all([loadSummary(), loadRecent()])
  } finally {
    refreshing.value = false
  }
}

onMounted(refresh)
</script>

<template>
  <div class="home-page">
    <div class="home-flow">
      <p v-if="error" class="error-bar">{{ error }}</p>
      <section v-for="section in sections" :key="section.title" class="flow-section">
        <h3><NavIcon :name="section.icon" :size="14" /> {{ section.title }}</h3>
        <div class="flow-items">
          <RouterLink v-for="item in section.items" :key="`${section.title}-${item.label}`" :to="item.path" class="flow-item">
            <NavIcon :name="item.icon" :size="20" />
            <span class="flow-label">{{ item.label }}</span>
          </RouterLink>
        </div>
      </section>

      <section class="flow-section">
        <h3><NavIcon name="invoices" :size="14" /> Recent Transactions</h3>
        <p v-if="recentError" class="error-bar">{{ recentError }}</p>
        <div class="table-wrap">
          <table class="data-table">
            <thead>
              <tr><th>Type</th><th>#</th><th>Name</th><th>Date</th><th class="num">Amount</th></tr>
            </thead>
            <tbody>
              <tr v-for="row in recent" :key="row.id">
                <td><span class="tag">{{ row.type }}</span></td>
                <td><RouterLink :to="row.path">{{ row.number }}</RouterLink></td>
                <td>{{ row.name }}</td>
                <td>{{ row.date || '—' }}</td>
                <td class="num">{{ money(row.amount) }}</td>
              </tr>
              <tr v-if="!recent.length && !recentError"><td class="center" colspan="5">No recent transactions.</td></tr>
            </tbody>
          </table>
        </div>
      </section>
    </div>

    <aside class="snapshot">
      <h3>
        <NavIcon name="reports" :size="14" /> Company Snapshot
        <span class="spacer"></span>
        <button type="button" class="btn snapshot-refresh" title="Refresh" :disabled="refreshing" @click="refresh">↻</button>
      </h3>
      <template v-if="summary">
        <div class="snapshot-row"><span>Invoices</span><strong>{{ summary.invoice_count ?? 0 }}</strong></div>
        <div class="snapshot-row"><span>Invoice Total</span><strong>{{ money(summary.invoice_total) }}</strong></div>
        <div class="snapshot-row"><span>Expenses</span><strong>{{ summary.expense_count ?? 0 }}</strong></div>
        <div class="snapshot-row"><span>Expense Total</span><strong>{{ money(summary.expense_total) }}</strong></div>
        <div class="snapshot-row"><span>Net</span><strong>{{ money(summary.net) }}</strong></div>
        <div class="snapshot-row"><span>Cash Balance</span><strong>{{ money(summary.cash_balance) }}</strong></div>
        <div class="snapshot-row"><span>Accounts Receivable</span><strong>{{ money(summary.accounts_receivable) }}</strong></div>
        <div class="snapshot-row"><span>Accounts Payable</span><strong>{{ money(summary.accounts_payable) }}</strong></div>
      </template>
      <p v-else-if="!error" class="snapshot-footer">Loading summary…</p>
      <p class="snapshot-footer">As of {{ today }}</p>
      <div class="detail-actions">
        <RouterLink class="btn" to="/reports?report=summary">Full Reports</RouterLink>
      </div>
    </aside>
  </div>
</template>
