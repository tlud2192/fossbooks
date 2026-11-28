<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { api } from '../api'
import QbdWindow from '../components/QbdWindow.vue'
import NavIcon from '../components/NavIcon.vue'
import { downloadCsv } from '../utils/export'

const tabs = [
  { key: 'filings', label: 'Payroll Filings', icon: 'payroll' },
  { key: 'earnings', label: 'Employee Earnings', icon: 'users' },
]

const filingColumns = [
  { label: 'Month', key: 'month' },
  { label: 'Gross', key: 'gross', money: true },
  { label: 'Federal', key: 'federal', money: true },
  { label: 'State', key: 'state', money: true },
  { label: 'Social Security', key: 'social_security', money: true },
  { label: 'Medicare', key: 'medicare', money: true },
  { label: 'Additional', key: 'additional', money: true },
  { label: 'Employer Social Security', key: 'employer_social_security', money: true },
  { label: 'Employer Medicare', key: 'employer_medicare', money: true },
  { label: 'Net Pay', key: 'net_pay', money: true },
  { label: 'Checks', key: 'check_count', number: true },
]

const earningsColumns = [
  { label: 'Employee ID', key: 'employee_id' },
  { label: 'Employee', key: 'employee_name' },
  { label: 'Gross', key: 'gross', money: true },
  { label: 'Taxes', key: 'taxes', money: true },
  { label: 'Deductions', key: 'deductions', money: true },
  { label: 'Net Pay', key: 'net', money: true },
  { label: 'Checks', key: 'check_count', number: true },
]

const route = useRoute()
const today = () => new Date().toISOString().slice(0, 10)
const requestedTab = String(route.query.report || route.query.tab || '')
const activeTab = ref(requestedTab === 'employee-earnings' || requestedTab === 'earnings' ? 'earnings' : 'filings')
const from = ref(`${new Date().getFullYear()}-01-01`)
const to = ref(today())
const employeeId = ref('')
const employees = ref([])
const data = ref({ filings: null, earnings: null })
const errors = ref({ filings: '', earnings: '', employees: '' })
const notices = ref({ filings: '', earnings: '' })
const loading = ref({ filings: false, earnings: false })

const asArray = (value) => (Array.isArray(value) ? value : [])
const isObject = (value) => Boolean(value) && typeof value === 'object' && !Array.isArray(value)
const num = (value) => Number(value ?? 0) || 0
const money = (value) => `$${num(value).toFixed(2)}`
const text = (value) => (value === '' || value == null ? '—' : String(value))
const employeeName = (row) =>
  row?.full_name || row?.employee_name || row?.name ||
  (row?.id || row?.employee_id ? `Employee #${row?.id ?? row.employee_id}` : 'Unassigned')

function normalizeList(value, keys = []) {
  if (Array.isArray(value)) return value.filter(isObject)
  if (isObject(value)) {
    for (const key of [...keys, 'rows', 'data', 'items']) {
      if (Array.isArray(value[key])) return value[key].filter(isObject)
    }
  }
  return []
}

function normalizeReport(value) {
  if (Array.isArray(value)) return { rows: value.filter(isObject), totals: {}, from: '', to: '' }
  const source = isObject(value) ? value : {}
  let rows = []
  for (const key of ['rows', 'data', 'items']) {
    if (Array.isArray(source[key])) {
      rows = source[key].filter(isObject)
      break
    }
  }
  return {
    rows,
    totals: isObject(source.totals) ? source.totals : {},
    from: source.from || '',
    to: source.to || '',
  }
}

const activeColumns = computed(() => (activeTab.value === 'filings' ? filingColumns : earningsColumns))
const activeReport = computed(() => data.value[activeTab.value] || { rows: [], totals: {}, from: '', to: '' })
const activeRows = computed(() => activeReport.value.rows)
const activeError = computed(() => errors.value[activeTab.value])
const activeNotice = computed(() => notices.value[activeTab.value])
const activeLabel = computed(() => (activeTab.value === 'filings' ? 'Payroll Filings' : 'Employee Earnings'))
const periodLabel = computed(() => `${from.value || '—'} through ${to.value || '—'}`)
const selectedEmployeeName = computed(() => {
  if (!employeeId.value) return 'All employees'
  const match = employees.value.find((employee) => String(employee.id) === String(employeeId.value))
  const label = match ? employeeName(match) : ''
  return !label || label === 'Unassigned' ? `Employee #${employeeId.value}` : label
})

const computedTotals = computed(() => {
  const totals = {}
  for (const column of activeColumns.value) {
    if (column.money || column.number) {
      totals[column.key] = activeRows.value.reduce((sum, row) => sum + num(row?.[column.key]), 0)
    }
  }
  return totals
})

function totalFor(column) {
  const source = activeReport.value.totals || {}
  if (Object.prototype.hasOwnProperty.call(source, column.key)) return source[column.key]
  const prefixed = `total_${column.key}`
  if (Object.prototype.hasOwnProperty.call(source, prefixed)) return source[prefixed]
  if (column.key === 'net_pay' && Object.prototype.hasOwnProperty.call(source, 'net')) return source.net
  if (column.key === 'net' && Object.prototype.hasOwnProperty.call(source, 'net_pay')) return source.net_pay
  return computedTotals.value[column.key]
}

function cell(row, column) {
  if (column.money) return money(row[column.key])
  if (column.number) return row[column.key] == null ? '—' : String(row[column.key])
  return text(row[column.key])
}

function totalCell(column) {
  const value = totalFor(column)
  return column.money ? money(value) : text(value)
}

async function loadEmployees() {
  try {
    employees.value = normalizeList(await api.get('/employees'), ['employees'])
  } catch (e) {
    errors.value.employees = e.message || 'Could not load employees.'
  }
}

async function loadReport(key = activeTab.value) {
  const reportKey = key === 'earnings' ? 'earnings' : 'filings'
  loading.value[reportKey] = true
  errors.value[reportKey] = ''
  notices.value[reportKey] = ''

  const params = [
    `from=${encodeURIComponent(from.value)}`,
    `to=${encodeURIComponent(to.value)}`,
  ]
  if (reportKey === 'earnings' && employeeId.value !== '') {
    params.push(`employee_id=${encodeURIComponent(employeeId.value)}`)
  }
  const endpoint = reportKey === 'filings' ? '/reports/payroll-filings' : '/reports/employee-earnings'

  try {
    data.value[reportKey] = normalizeReport(await api.get(`${endpoint}?${params.join('&')}`))
    if (!data.value[reportKey].rows.length) {
      notices.value[reportKey] = reportKey === 'filings'
        ? `No payroll filings found for ${periodLabel.value}.`
        : `No employee earnings found for ${periodLabel.value}.`
    }
  } catch (e) {
    data.value[reportKey] = { rows: [], totals: {}, from: '', to: '' }
    const label = reportKey === 'filings' ? 'payroll filings' : 'employee earnings'
    errors.value[reportKey] = e.message || `Could not load ${label}.`
  } finally {
    loading.value[reportKey] = false
  }
}

function exportActive() {
  const columns = activeColumns.value.map((column) => ({ label: column.label, key: column.key }))
  const rows = activeRows.value.map((row) => Object.fromEntries(
    activeColumns.value.map((column) => [column.key, row[column.key] ?? '']),
  ))
  if (rows.length) {
    rows.push(Object.fromEntries(activeColumns.value.map((column) => [column.key, totalFor(column)])))
  }
  downloadCsv(`${activeTab.value}.csv`, columns, rows)
}

watch(activeTab, (key) => {
  if (!data.value[key]) loadReport(key)
})

onMounted(() => {
  loadEmployees()
  loadReport()
})
</script>

<template>
  <QbdWindow title="Payroll Filings" subtitle="Payroll Compliance Reports" icon="payroll">
    <template #toolbar>
      <button class="btn" type="button" :disabled="loading[activeTab]" @click="loadReport()"><span class="btn-icon">↻</span> Refresh</button>
      <button class="btn" type="button" :disabled="!activeRows.length" @click="exportActive"><span class="btn-icon">⇩</span> Export CSV</button>
      <span class="toolbar-sep"></span>
      <span class="hint">{{ activeRows.length }} row{{ activeRows.length === 1 ? '' : 's' }}</span>
    </template>

    <div class="local-tabs">
      <button
        v-for="tab in tabs"
        :key="tab.key"
        class="local-tab"
        :class="{ active: activeTab === tab.key }"
        type="button"
        @click="activeTab = tab.key"
      ><NavIcon :name="tab.icon" :size="12" /> {{ tab.label }}</button>
    </div>

    <div class="local-panel">
      <div class="report-toolbar">
        <label for="filing-from">From:</label>
        <input id="filing-from" v-model="from" type="date" />
        <label for="filing-to">To:</label>
        <input id="filing-to" v-model="to" type="date" />
        <template v-if="activeTab === 'earnings'">
          <label for="filing-employee">Employee:</label>
          <select id="filing-employee" v-model="employeeId">
            <option value="">All employees</option>
            <option v-for="employee in employees" :key="employee.id" :value="String(employee.id)">
              {{ employeeName(employee) }}
            </option>
          </select>
        </template>
        <button class="btn" type="button" :disabled="loading[activeTab]" @click="loadReport()">Run Report</button>
      </div>

      <p v-if="activeError" class="error-bar">{{ activeError }}</p>
      <p v-if="activeTab === 'earnings' && errors.employees" class="error-bar">{{ errors.employees }}</p>
      <p v-if="activeNotice" class="notice">{{ activeNotice }}</p>
      <p v-if="loading[activeTab]" class="hint">Preparing report…</p>

      <template v-else>
        <div class="report-header">
          <div class="company">Sample Company, Inc.</div>
          <div class="report-name">{{ activeLabel }}</div>
          <div class="period">
            {{ periodLabel }}
            <template v-if="activeTab === 'earnings'"> &nbsp;·&nbsp; {{ selectedEmployeeName }}</template>
          </div>
        </div>
        <div class="table-wrap">
          <table class="report-table">
            <thead>
              <tr>
                <th v-for="column in activeColumns" :key="column.key" :class="{ amount: column.money || column.number }">{{ column.label }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(row, index) in activeRows" :key="row.month || row.employee_id || index">
                <td v-for="column in activeColumns" :key="column.key" :class="{ amount: column.money || column.number }">{{ cell(row, column) }}</td>
              </tr>
              <tr v-if="!activeRows.length"><td class="center" :colspan="activeColumns.length">No data to display.</td></tr>
              <tr v-if="activeRows.length" class="grand">
                <td v-for="(column, index) in activeColumns" :key="column.key" :class="{ amount: column.money || column.number }">
                  {{ index === 0 ? 'Totals' : totalCell(column) }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </template>
    </div>
  </QbdWindow>
</template>
