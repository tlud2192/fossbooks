<script setup>
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api'
import QbdWindow from '../components/QbdWindow.vue'
import NavIcon from '../components/NavIcon.vue'
import { downloadCsv } from '../utils/export'

const route = useRoute()
const router = useRouter()

const today = new Date().toISOString().slice(0, 10)
const from = ref(`${new Date().getFullYear()}-01-01`)
const to = ref(today)
const asOf = ref(today)
const year = ref(new Date().getFullYear())
const data = ref(null)
const error = ref('')
const loading = ref(false)

const reportKey = computed(() => String(route.query.report || 'summary'))

const reports = [
  { key: 'summary', label: 'Company Snapshot', group: 'Company', icon: 'reports' },
  { key: 'profit-and-loss', label: 'Profit & Loss', group: 'Reports', icon: 'reports' },
  { key: 'balance-sheet', label: 'Balance Sheet', group: 'Reports', icon: 'accounts' },
  { key: 'general-ledger', label: 'General Ledger', group: 'Reports', icon: 'accounts' },
  { key: 'trial-balance', label: 'Trial Balance', group: 'Reports', icon: 'reports' },
  { key: 'ar-aging', label: 'A/R Aging', group: 'Customers', icon: 'customers' },
  { key: 'ap-aging', label: 'A/P Aging', group: 'Vendors', icon: 'vendors' },
  { key: 'sales-by-customer', label: 'Sales by Customer', group: 'Sales', icon: 'customers' },
  { key: 'sales-by-item', label: 'Sales by Item', group: 'Sales', icon: 'items' },
  { key: 'sales-tax-liability', label: 'Sales Tax Liability', group: 'Sales', icon: 'tax' },
  { key: 'sales-receipts', label: 'Sales Receipts', group: 'Sales', icon: 'sales-receipt' },
  { key: 'credit-memos', label: 'Credit Memos', group: 'Sales', icon: 'credit-memo' },
  { key: 'general-journal', label: 'General Journal', group: 'Reports', icon: 'journal' },
  { key: 'purchases-by-vendor', label: 'Purchases by Vendor', group: 'Purchases', icon: 'vendors' },
  { key: 'budget-vs-actual', label: 'Budget vs. Actual', group: 'Company', icon: 'budgets' },
  { key: 'cash-flow', label: 'Cash Flow', group: 'Company', icon: 'banking' },
  { key: 'payroll-summary', label: 'Payroll Summary', group: 'Payroll', icon: 'payroll' },
  { key: 'payroll-taxes', label: 'Payroll Taxes', group: 'Payroll', icon: 'payroll' },
]

const rangeReports = ['profit-and-loss', 'general-ledger', 'sales-by-customer', 'sales-by-item', 'purchases-by-vendor', 'sales-tax-liability', 'sales-receipts', 'credit-memos', 'general-journal', 'cash-flow', 'payroll-summary', 'payroll-taxes']
const asOfReports = ['balance-sheet', 'trial-balance', 'ar-aging', 'ap-aging']
const yearReports = ['budget-vs-actual']

const simpleTables = {
  'sales-by-customer': {
    columns: [{ label: 'Customer', key: 'customer' }, { label: 'Amount', key: 'amount', money: true }],
    total: 'total', totalLabel: 'Total Sales',
  },
  'sales-by-item': {
    columns: [{ label: 'Item', key: 'item' }, { label: 'Quantity', key: 'quantity' }, { label: 'Amount', key: 'amount', money: true }],
    total: 'total', totalLabel: 'Total Sales',
  },
  'sales-receipts': {
    columns: [
      { label: 'Customer', key: 'customer_name' }, { label: 'Receipts', key: 'receipt_count' },
      { label: 'Subtotal', key: 'subtotal', money: true }, { label: 'Tax', key: 'tax_amount', money: true },
      { label: 'Total', key: 'total', money: true },
    ],
    totals: { label: 'Totals', receipt_count: 'receipt_count', subtotal: 'subtotal', tax_amount: 'tax_amount', total: 'total' },
  },
  'credit-memos': {
    columns: [
      { label: 'Customer', key: 'customer_name' }, { label: 'Memos', key: 'memo_count' },
      { label: 'Subtotal', key: 'subtotal', money: true }, { label: 'Tax', key: 'tax_amount', money: true },
      { label: 'Total', key: 'total', money: true }, { label: 'Applied', key: 'applied_amount', money: true },
    ],
    totals: { label: 'Totals', memo_count: 'memo_count', subtotal: 'subtotal', tax_amount: 'tax_amount', total: 'total', applied_amount: 'applied_amount' },
  },
  'general-journal': {
    columns: [
      { label: 'Date', key: 'txn_date' }, { label: 'Number', key: 'number' }, { label: 'Memo', key: 'memo' },
      { label: 'Account', key: 'account_name' }, { label: 'Debit', key: 'debit', money: true },
      { label: 'Credit', key: 'credit', money: true },
    ],
    totals: { label: 'Totals', debit: 'debit', credit: 'credit' },
  },
  'purchases-by-vendor': {
    columns: [{ label: 'Vendor', key: 'vendor' }, { label: 'Amount', key: 'amount', money: true }],
    total: 'total', totalLabel: 'Total Purchases',
  },
  'budget-vs-actual': {
    columns: [
      { label: 'Code', key: 'code' }, { label: 'Account', key: 'account' },
      { label: 'Budget', key: 'budget', money: true }, { label: 'Actual', key: 'actual', money: true },
      { label: 'Variance', key: 'variance', money: true },
    ],
    totals: { label: 'Totals', budget: 'total_budget', actual: 'total_actual', variance: 'total_variance' },
  },
  'sales-tax-liability': {
    columns: [
      { label: 'Tax Code', key: 'tax_code' }, { label: 'Rate', key: 'rate' },
      { label: 'Taxable Amount', key: 'taxable_amount', money: true }, { label: 'Tax Amount', key: 'tax_amount', money: true },
      { label: 'Payments', key: 'payments_amount', money: true }, { label: 'Net Liability', key: 'net_tax', money: true },
    ],
    totals: { label: 'Totals', taxable_amount: 'total_taxable', tax_amount: 'total_tax', payments_amount: 'total_payments', net_tax: 'total_net_tax' },
  },
  'payroll-summary': {
    columns: [
      { label: 'Employee', key: 'employee_name' }, { label: 'Checks', key: 'check_count' },
      { label: 'Gross', key: 'gross', money: true }, { label: 'Taxes', key: 'taxes', money: true },
      { label: 'Deductions', key: 'deductions', money: true }, { label: 'Net', key: 'net', money: true },
    ],
    totals: { label: 'Totals', gross: 'total_gross', taxes: 'total_taxes', deductions: 'total_deductions', net: 'total_net' },
  },
  'payroll-taxes': {
    columns: [
      { label: 'Tax', key: 'name' }, { label: 'Amount', key: 'amount', money: true },
    ],
    totals: { label: 'Totals', amount: 'total_amount' },
  },
}

const activeReport = computed(() => reports.find((item) => item.key === reportKey.value) || reports[0])
const activeTable = computed(() => simpleTables[reportKey.value] || null)
const money = (value) => `$${Number(value ?? 0).toFixed(2)}`
const isMoneyLabel = (label) => /total|balance|receivable|payable|cash|income|expense|net/i.test(label)
const cell = (row, column) => (column.money ? money(row[column.key]) : (row[column.key] ?? ''))

function totalCell(table, column, value) {
  const totals = table?.totals
  if (!totals) return ''
  if (table.columns[0].key === column.key) return totals.label || 'Totals'
  const key = totals[column.key]
  if (!key) return ''
  const nested = value?.totals
  if (nested && Object.prototype.hasOwnProperty.call(nested, key)) {
    return column.money ? money(nested[key]) : nested[key]
  }
  if (Object.prototype.hasOwnProperty.call(value || {}, key)) {
    return column.money ? money(value[key]) : value[key]
  }
  return ''
}

function query() {
  if (reportKey.value === 'summary') return ''
  if (yearReports.includes(reportKey.value)) return `?year=${year.value}`
  if (asOfReports.includes(reportKey.value)) return `?as_of=${asOf.value}`
  return `?from=${from.value}&to=${to.value}`
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    data.value = await api.get(`/reports/${reportKey.value}${query()}`)
  } catch (e) {
    error.value = e.message
    data.value = null
  } finally {
    loading.value = false
  }
}

function selectReport(key) {
  router.push({ path: '/reports', query: { report: key } })
}

function printReport() {
  window.print()
}

function exportReport() {
  const value = data.value
  if (!value) return
  let columns = []
  let rows = []
  const filename = `${reportKey.value}.csv`

  if (reportKey.value === 'summary') {
    columns = [{ label: 'Metric', key: 'label' }, { label: 'Value', key: 'value' }]
    rows = Object.entries(value).map(([label, v]) => ({ label, value: v }))
  } else if (activeTable.value) {
    columns = activeTable.value.columns
    rows = value.rows || []
  } else if (reportKey.value === 'profit-and-loss' || reportKey.value === 'balance-sheet') {
    columns = [{ label: 'Section', key: 'section' }, { label: 'Account', key: 'account_name' }, { label: 'Amount', key: 'amount' }]
    rows = [
      ...(value.income || []).map((r) => ({ ...r, section: 'Income' })),
      ...(value.expenses || []).map((r) => ({ ...r, section: 'Expenses' })),
      ...(value.assets || []).map((r) => ({ ...r, section: 'Assets' })),
      ...(value.liabilities || []).map((r) => ({ ...r, section: 'Liabilities' })),
      ...(value.equity || []).map((r) => ({ ...r, section: 'Equity' })),
    ]
  } else if (reportKey.value === 'general-ledger') {
    columns = [
      { label: 'Date', key: 'date' }, { label: 'Account', key: 'account' }, { label: 'Type', key: 'type' },
      { label: 'Description', key: 'description' }, { label: 'Debit', key: 'debit' }, { label: 'Credit', key: 'credit' },
    ]
    rows = value.rows || []
  } else if (reportKey.value === 'trial-balance') {
    columns = [
      { label: 'Code', key: 'code' }, { label: 'Account', key: 'account' }, { label: 'Type', key: 'type' },
      { label: 'Debit', key: 'debit' }, { label: 'Credit', key: 'credit' },
    ]
    rows = value.rows || []
  } else if (reportKey.value === 'ar-aging' || reportKey.value === 'ap-aging') {
    columns = [
      { label: 'Name', key: reportKey.value === 'ar-aging' ? 'customer' : 'vendor' },
      { label: 'Current', key: 'current' }, { label: '30 Days', key: 'days_30' }, { label: '60 Days', key: 'days_60' },
      { label: '90 Days', key: 'days_90' }, { label: 'Over 90', key: 'over_90' }, { label: 'Total', key: 'total' },
    ]
    rows = value.rows || []
  } else if (reportKey.value === 'cash-flow') {
    columns = [{ label: 'Activity', key: 'label' }, { label: 'Amount', key: 'value' }]
    rows = cashFlowRows(value)
  }
  downloadCsv(filename, columns, rows)
}

function cashFlowRows(value) {
  return [
    { label: 'Operating inflow', value: value?.operating_inflow },
    { label: 'Operating outflow', value: value?.operating_outflow },
    { label: 'Net operating', value: value?.net_operating },
    { label: 'Investing', value: value?.investing },
    { label: 'Financing', value: value?.financing },
    { label: 'Net change', value: value?.net_change },
    { label: 'Beginning cash', value: value?.beginning_cash },
    { label: 'Ending cash', value: value?.ending_cash },
  ]
}

watch([reportKey, year, from, to, asOf], load, { immediate: true })
</script>

<template>
  <QbdWindow title="Report Center" subtitle="Sample Company, Inc." icon="reports">
    <template #toolbar>
      <button class="btn" type="button" @click="load"><span class="btn-icon">↻</span> Refresh</button>
      <button class="btn" type="button" @click="exportReport"><span class="btn-icon">⇩</span> Export</button>
      <button class="btn" type="button" @click="printReport"><span class="btn-icon">🖨</span> Print</button>
      <span class="toolbar-sep"></span>
      <span class="toolbar-search"><label for="report-as-of">As of:</label><input id="report-as-of" v-model="asOf" type="date" /></span>
    </template>

    <div class="report-toolbar">
      <template v-if="rangeReports.includes(reportKey)">
        <label for="report-from">From:</label><input id="report-from" v-model="from" type="date" />
        <label for="report-to">To:</label><input id="report-to" v-model="to" type="date" />
      </template>
      <template v-else-if="yearReports.includes(reportKey)">
        <label for="report-year">Year:</label><input id="report-year" v-model.number="year" type="number" min="2000" max="2100" />
      </template>
      <span class="muted">{{ activeReport.group }} &nbsp;·&nbsp; {{ activeReport.label }}</span>
    </div>

    <div class="report-cards">
      <button
        v-for="report in reports"
        :key="report.key"
        type="button"
        class="report-card"
        :class="{ active: report.key === reportKey }"
        @click="selectReport(report.key)"
      >
        <NavIcon :name="report.icon" :size="22" />
        <span><strong>{{ report.label }}</strong><span class="group">{{ report.group }}</span></span>
      </button>
    </div>

    <p v-if="error" class="error-bar">{{ error }}</p>
    <p v-else-if="loading" class="hint">Preparing report…</p>

    <div v-else-if="data" class="qbd-window" style="margin-top: 10px">
      <div class="window-body">
        <div class="report-header">
          <div class="company">Sample Company, Inc.</div>
          <div class="report-name">{{ activeReport.label }}</div>
          <div class="period">
            <template v-if="rangeReports.includes(reportKey)">{{ from }} through {{ to }}</template>
            <template v-else-if="yearReports.includes(reportKey)">Fiscal year {{ year }}</template>
            <template v-else-if="reportKey !== 'summary'">As of {{ data.as_of || asOf }}</template>
            <template v-else>{{ today }}</template>
          </div>
        </div>

        <table v-if="reportKey === 'summary'" class="report-table">
          <tbody>
            <tr v-for="(value, label) in data" :key="label">
              <td>{{ label.replaceAll('_', ' ') }}</td>
              <td class="amount">{{ typeof value === 'number' && isMoneyLabel(label) ? money(value) : value }}</td>
            </tr>
          </tbody>
        </table>

        <template v-else-if="reportKey === 'profit-and-loss'">
          <table class="report-table">
            <tbody>
              <tr class="section"><td colspan="2">Income</td></tr>
              <tr v-for="row in data.income || []" :key="`i-${row.account_id}`" class="indent"><td>{{ row.account_name }}</td><td class="amount">{{ money(row.amount) }}</td></tr>
              <tr class="total"><td>Total Income</td><td class="amount">{{ money(data.total_income) }}</td></tr>
              <tr class="section"><td colspan="2">Expenses</td></tr>
              <tr v-for="row in data.expenses || []" :key="`e-${row.account_id}`" class="indent"><td>{{ row.account_name }}</td><td class="amount">{{ money(row.amount) }}</td></tr>
              <tr class="total"><td>Total Expenses</td><td class="amount">{{ money(data.total_expenses) }}</td></tr>
              <tr class="grand"><td>Net Income</td><td class="amount">{{ money(data.net_income) }}</td></tr>
            </tbody>
          </table>
        </template>

        <template v-else-if="reportKey === 'balance-sheet'">
          <table class="report-table">
            <tbody>
              <tr class="section"><td colspan="2">Assets</td></tr>
              <tr v-for="row in data.assets || []" :key="`a-${row.account_id}`" class="indent"><td>{{ row.account_name }}</td><td class="amount">{{ money(row.amount) }}</td></tr>
              <tr class="total"><td>Total Assets</td><td class="amount">{{ money(data.total_assets) }}</td></tr>
              <tr class="section"><td colspan="2">Liabilities</td></tr>
              <tr v-for="row in data.liabilities || []" :key="`l-${row.account_id}`" class="indent"><td>{{ row.account_name }}</td><td class="amount">{{ money(row.amount) }}</td></tr>
              <tr class="total"><td>Total Liabilities</td><td class="amount">{{ money(data.total_liabilities) }}</td></tr>
              <tr class="section"><td colspan="2">Equity</td></tr>
              <tr v-for="row in data.equity || []" :key="`q-${row.account_id}`" class="indent"><td>{{ row.account_name }}</td><td class="amount">{{ money(row.amount) }}</td></tr>
              <tr class="total"><td>Total Equity</td><td class="amount">{{ money(data.total_equity) }}</td></tr>
              <tr class="grand"><td>Total Liabilities &amp; Equity</td><td class="amount">{{ money(data.total_liabilities_and_equity) }}</td></tr>
            </tbody>
          </table>
        </template>

        <table v-else-if="reportKey === 'general-ledger'" class="report-table">
          <thead><tr><th>Date</th><th>Account</th><th>Type</th><th>Description</th><th class="amount">Debit</th><th class="amount">Credit</th><th class="amount">Balance</th></tr></thead>
          <tbody>
            <tr v-for="(row, index) in data.rows || []" :key="index">
              <td>{{ row.date }}</td><td>{{ row.account }}</td><td>{{ row.type }}</td><td>{{ row.description }}</td>
              <td class="amount">{{ row.debit ? money(row.debit) : '' }}</td>
              <td class="amount">{{ row.credit ? money(row.credit) : '' }}</td>
              <td class="amount">{{ money(row.balance) }}</td>
            </tr>
            <tr v-if="!(data.rows || []).length"><td class="center" colspan="7">No transactions in this period.</td></tr>
          </tbody>
        </table>

        <table v-else-if="reportKey === 'trial-balance'" class="report-table">
          <thead><tr><th>Code</th><th>Account</th><th>Type</th><th class="amount">Debit</th><th class="amount">Credit</th></tr></thead>
          <tbody>
            <tr v-for="row in data.rows || []" :key="row.account_id"><td>{{ row.code }}</td><td>{{ row.account }}</td><td>{{ row.type }}</td><td class="amount">{{ row.debit ? money(row.debit) : '' }}</td><td class="amount">{{ row.credit ? money(row.credit) : '' }}</td></tr>
            <tr v-if="!(data.rows || []).length"><td class="center" colspan="5">No balances to report.</td></tr>
            <tr class="grand"><td colspan="3">Totals</td><td class="amount">{{ money(data.total_debit) }}</td><td class="amount">{{ money(data.total_credit) }}</td></tr>
          </tbody>
        </table>

        <table v-else-if="reportKey === 'ar-aging' || reportKey === 'ap-aging'" class="report-table">
          <thead><tr><th>{{ reportKey === 'ar-aging' ? 'Customer' : 'Vendor' }}</th><th class="amount">Current</th><th class="amount">30 Days</th><th class="amount">60 Days</th><th class="amount">90 Days</th><th class="amount">Over 90</th><th class="amount">Total</th></tr></thead>
          <tbody>
            <tr v-for="row in data.rows || []" :key="row.customer_id || row.vendor_id"><td>{{ row.customer || row.vendor }}</td><td class="amount">{{ money(row.current) }}</td><td class="amount">{{ money(row.days_30) }}</td><td class="amount">{{ money(row.days_60) }}</td><td class="amount">{{ money(row.days_90) }}</td><td class="amount">{{ money(row.over_90) }}</td><td class="amount">{{ money(row.total) }}</td></tr>
            <tr v-if="!(data.rows || []).length"><td class="center" colspan="7">No outstanding balances.</td></tr>
            <tr v-if="data.totals" class="grand"><td>Totals</td><td class="amount">{{ money(data.totals.current) }}</td><td class="amount">{{ money(data.totals.days_30) }}</td><td class="amount">{{ money(data.totals.days_60) }}</td><td class="amount">{{ money(data.totals.days_90) }}</td><td class="amount">{{ money(data.totals.over_90) }}</td><td class="amount">{{ money(data.totals.total) }}</td></tr>
          </tbody>
        </table>

        <table v-else-if="activeTable" class="report-table">
          <thead><tr><th v-for="column in activeTable.columns" :key="column.key">{{ column.label }}</th></tr></thead>
          <tbody>
            <tr v-for="(row, index) in data.rows || []" :key="index">
              <td v-for="column in activeTable.columns" :key="column.key" :class="{ amount: column.money }">{{ cell(row, column) }}</td>
            </tr>
            <tr v-if="!(data.rows || []).length"><td class="center" colspan="6">No activity in this period.</td></tr>
            <tr v-if="activeTable.total" class="grand"><td :colspan="activeTable.columns.length - 1">{{ activeTable.totalLabel }}</td><td class="amount">{{ money(data[activeTable.total]) }}</td></tr>
            <tr v-else-if="activeTable.totals" class="grand">
              <td v-for="column in activeTable.columns" :key="column.key" :class="{ amount: column.money && column.key !== activeTable.columns[0].key }">{{ totalCell(activeTable, column, data) }}</td>
            </tr>
          </tbody>
        </table>

        <table v-else-if="reportKey === 'cash-flow'" class="report-table">
          <tbody>
            <template v-for="item in cashFlowRows(data)" :key="item.label">
              <tr v-if="item.label.startsWith('Net') || item.label === 'Ending cash'" class="total"><td>{{ item.label }}</td><td class="amount">{{ money(item.value) }}</td></tr>
              <tr v-else><td class="indent">{{ item.label }}</td><td class="amount">{{ money(item.value) }}</td></tr>
            </template>
          </tbody>
        </table>
      </div>
    </div>
  </QbdWindow>
</template>
