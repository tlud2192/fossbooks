<script setup>
import { computed, onMounted, ref } from 'vue'
import { api } from '../api'
import QbdWindow from '../components/QbdWindow.vue'
import QbdDialog from '../components/QbdDialog.vue'
import NavIcon from '../components/NavIcon.vue'
import { downloadCsv } from '../utils/export'

const tabs = [
  { key: 'employees', label: 'Employees', icon: 'users' },
  { key: 'paychecks', label: 'Paychecks', icon: 'time' },
  { key: 'settings', label: 'Settings', icon: 'company' },
  { key: 'reports', label: 'Reports', icon: 'reports' },
]
const payTypes = [
  { value: 'hourly', label: 'Hourly' },
  { value: 'salary', label: 'Salary' },
]
const frequencies = [
  { value: 'weekly', label: 'Weekly' },
  { value: 'biweekly', label: 'Biweekly' },
  { value: 'semimonthly', label: 'Semimonthly' },
  { value: 'monthly', label: 'Monthly' },
]
const rateFields = ['federal_rate', 'state_rate', 'social_security_rate', 'medicare_rate']
const reportSections = [
  { key: 'summary', title: 'Payroll Summary', empty: 'No payroll summary data available.' },
  { key: 'taxes', title: 'Payroll Taxes', empty: 'No payroll tax data available.' },
]

const activeTab = ref('employees')
const employees = ref([])
const paychecks = ref([])
const accounts = ref([])
const employeeSearch = ref('')
const paycheckSearch = ref('')
const employeeError = ref('')
const paycheckError = ref('')
const settingsError = ref('')
const accountsError = ref('')
const reportErrors = ref({ summary: '', taxes: '' })
const formError = ref('')
const notice = ref('')
const busy = ref(false)

const employeeDialogOpen = ref(false)
const paycheckDialogOpen = ref(false)
const fromTimeDialogOpen = ref(false)
const paycheckReadonly = ref(false)
const fromTimeError = ref('')

const isObject = (value) => Boolean(value) && typeof value === 'object' && !Array.isArray(value)
const asArray = (value) => (Array.isArray(value) ? value : [])
const num = (value) => Number(value ?? 0) || 0
const money = (value) => `$${num(value).toFixed(2)}`
const percentText = (value) => `${(num(value) * 100).toFixed(2)}%`
const message = (error, fallback) => error?.message || fallback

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
  if (Array.isArray(value)) return { rows: value.filter(isObject), totals: {} }
  const source = isObject(value) ? value : {}
  let rows = []
  for (const key of ['rows', 'data', 'items', 'employees', 'paychecks']) {
    if (Array.isArray(source[key])) {
      rows = source[key].filter(isObject)
      break
    }
  }
  return { rows, totals: isObject(source.totals) ? source.totals : {} }
}

function isoDate(date) {
  const year = date.getFullYear()
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  return `${year}-${month}-${day}`
}
const today = () => isoDate(new Date())
function startOfWeek(value) {
  const date = value ? new Date(`${String(value).slice(0, 10)}T00:00:00`) : new Date()
  date.setHours(0, 0, 0, 0)
  date.setDate(date.getDate() - date.getDay())
  return isoDate(date)
}
const dateOnly = (value) => (value ? String(value).slice(0, 10) : '')

const accountLabel = (account) => {
  const code = String(account?.code ?? '').trim()
  const name = String(account?.name ?? account?.account ?? '').trim()
  if (code || name) return [code, name].filter(Boolean).join(' — ')
  return account?.id ? `Account #${account.id}` : 'Unassigned'
}
const employeeName = (row) =>
  row?.full_name || row?.employee_name || row?.name || (row?.employee_id ? `Employee #${row.employee_id}` : 'Unassigned')

const blankEmployee = () => ({
  id: null,
  employee_number: '',
  full_name: '',
  title: '',
  email: '',
  phone: '',
  address: '',
  pay_type: 'hourly',
  rate: 0,
  pay_frequency: 'biweekly',
  hire_date: '',
  active: true,
})
const employeeForm = ref(blankEmployee())

const blankLine = () => ({ id: null, kind: 'earning', name: '', hours: 0, rate: 0, amount: 0, liability_account_id: '' })
const blankPaycheck = () => ({
  id: null,
  employee_id: '',
  pay_period_start: '',
  pay_period_end: '',
  check_date: today(),
  number: '',
  gross: 0,
  taxes: 0,
  deductions: 0,
  net: 0,
  status: 'draft',
  memo: '',
  lines: [blankLine()],
})
const paycheckForm = ref(blankPaycheck())
const fromTimeForm = ref({ employee_id: '', from: startOfWeek(today()), to: today() })
const blankSettings = () => ({
  federal_rate: 0,
  state_rate: 0,
  social_security_rate: 0,
  medicare_rate: 0,
  additional_withholding: 0,
  liability_account_id: '',
})
const settingsForm = ref(blankSettings())
const payrollReports = ref({ summary: normalizeReport(null), taxes: normalizeReport(null) })

const employeeOptions = computed(() => {
  const ids = [employeeForm.value.employee_id, paycheckForm.value.employee_id]
  const options = [...employees.value]
  for (const id of ids) {
    const current = String(id ?? '')
    if (current && !options.some((row) => String(row.id) === current)) {
      options.push({ id: current, full_name: `Employee #${current}` })
    }
  }
  return options
})

const accountOptions = computed(() => {
  const ids = [
    settingsForm.value.liability_account_id,
    ...asArray(paycheckForm.value.lines).map((line) => line.liability_account_id),
  ]
  const options = [...accounts.value]
  for (const id of ids) {
    if (id !== '' && id != null && !options.some((row) => String(row.id) === String(id))) {
      options.push({ id, code: '', name: `Account #${id}` })
    }
  }
  return options
})

const visibleEmployees = computed(() => {
  const query = employeeSearch.value.trim().toLowerCase()
  if (!query) return employees.value
  return employees.value.filter((row) => [
    row?.employee_number, row?.full_name, row?.title, row?.email, row?.phone,
    row?.address, row?.pay_type, row?.rate, row?.pay_frequency, row?.hire_date,
  ].some((value) => String(value ?? '').toLowerCase().includes(query)))
})

const visiblePaychecks = computed(() => {
  const query = paycheckSearch.value.trim().toLowerCase()
  if (!query) return paychecks.value
  return paychecks.value.filter((row) => [
    row?.number, employeeName(row), row?.pay_period_start, row?.pay_period_end,
    row?.check_date, row?.status, row?.memo, row?.gross, row?.net,
  ].some((value) => String(value ?? '').toLowerCase().includes(query)))
})

const paycheckTotals = computed(() => visiblePaychecks.value.reduce((sum, row) => ({
  gross: sum.gross + num(row?.gross),
  taxes: sum.taxes + num(row?.taxes),
  deductions: sum.deductions + num(row?.deductions),
  net: sum.net + num(row?.net),
}), { gross: 0, taxes: 0, deductions: 0, net: 0 }))

function lineAmount(line) {
  const explicit = Number(line?.amount)
  if (Number.isFinite(explicit) && explicit !== 0) return explicit
  return num(line?.hours) * num(line?.rate)
}

const paycheckPreview = computed(() => {
  const preview = { gross: 0, taxes: 0, deductions: 0, net: 0 }
  for (const line of asArray(paycheckForm.value.lines)) {
    const amount = lineAmount(line)
    if (line?.kind === 'tax') preview.taxes += amount
    else if (line?.kind === 'deduction') preview.deductions += amount
    else preview.gross += amount
  }
  preview.net = preview.gross - preview.taxes - preview.deductions
  return preview
})

const paycheckDialogTitle = computed(() => {
  const label = paycheckForm.value.number || (paycheckForm.value.id ? `#${paycheckForm.value.id}` : '')
  if (paycheckReadonly.value) return `View Paycheck ${label}`.trim()
  return paycheckForm.value.id ? `Edit Paycheck ${label}`.trim() : 'New Paycheck'
})

const humanize = (key) => String(key ?? '')
  .replace(/_/g, ' ')
  .replace(/\b\w/g, (letter) => letter.toUpperCase())

const reportColumns = (report) => {
  const keys = []
  for (const row of asArray(report?.rows)) {
    for (const key of Object.keys(row)) if (!keys.includes(key)) keys.push(key)
  }
  for (const key of Object.keys(report?.totals || {})) {
    if (!keys.includes(key)) keys.push(key)
  }
  return keys.map((key) => ({ key, label: humanize(key) }))
}
const reportColspan = (report) => Math.max(1, reportColumns(report).length)
const isNumericCell = (value) => typeof value === 'number' && Number.isFinite(value)
function reportCell(value, key) {
  if (value === null || value === undefined || value === '') return '—'
  if (typeof value === 'number') {
    if (/rate|percent/i.test(key)) return percentText(value)
    if (/hours|count|employees|number|year|id/i.test(key)) return String(value)
    return money(value)
  }
  return String(value)
}
const isLabelKey = (key) => /name|employee|description|account|label|code|period|date|type|item|category/i.test(String(key))
function reportTotalCell(report, key, index) {
  if (index === 0 && isLabelKey(key)) return 'Totals'
  const totals = report?.totals || {}
  const raw = totals[key] ?? totals[`total_${key}`] ?? totals[String(key).replace(/^total_/, '')]
  if (raw === undefined || raw === null) return ''
  return reportCell(raw, key)
}

async function loadEmployees() {
  employeeError.value = ''
  try {
    employees.value = normalizeList(await api.get('/employees'), ['employees'])
  } catch (e) {
    employeeError.value = message(e, 'Unable to load employees.')
  }
}

async function loadPaychecks() {
  paycheckError.value = ''
  try {
    paychecks.value = normalizeList(await api.get('/payroll/paychecks'), ['paychecks'])
  } catch (e) {
    paycheckError.value = message(e, 'Unable to load paychecks.')
  }
}

async function loadAccounts() {
  accountsError.value = ''
  try {
    accounts.value = normalizeList(await api.get('/accounts'), ['accounts'])
  } catch (e) {
    accountsError.value = message(e, 'Unable to load the chart of accounts.')
  }
}

async function loadSettings() {
  settingsError.value = ''
  try {
    const data = await api.get('/payroll/settings')
    const source = isObject(data) ? data : {}
    settingsForm.value = {
      federal_rate: num(source.federal_rate) * 100,
      state_rate: num(source.state_rate) * 100,
      social_security_rate: num(source.social_security_rate) * 100,
      medicare_rate: num(source.medicare_rate) * 100,
      additional_withholding: num(source.additional_withholding),
      liability_account_id: source.liability_account_id ?? '',
    }
  } catch (e) {
    settingsError.value = message(e, 'Unable to load payroll settings.')
  }
}

async function loadReport(key) {
  reportErrors.value[key] = ''
  try {
    payrollReports.value[key] = normalizeReport(await api.get(`/reports/payroll-${key}`))
  } catch (e) {
    payrollReports.value[key] = normalizeReport(null)
    reportErrors.value[key] = message(e, `Unable to load the ${key} report.`)
  }
}

async function loadReports() {
  await Promise.all([loadReport('summary'), loadReport('taxes')])
}

function refreshVisible() {
  notice.value = ''
  if (activeTab.value === 'employees') return loadEmployees()
  if (activeTab.value === 'paychecks') return loadPaychecks()
  if (activeTab.value === 'settings') return Promise.all([loadSettings(), loadAccounts()])
  return loadReports()
}

function openEmployeeNew() {
  employeeForm.value = blankEmployee()
  formError.value = ''
  employeeDialogOpen.value = true
}

function openEmployeeEdit(row) {
  if (!row?.id) return
  employeeForm.value = {
    id: row.id,
    employee_number: row.employee_number ?? '',
    full_name: row.full_name ?? '',
    title: row.title ?? '',
    email: row.email ?? '',
    phone: row.phone ?? '',
    address: row.address ?? '',
    pay_type: payTypes.some((type) => type.value === row.pay_type) ? row.pay_type : 'hourly',
    rate: num(row.rate),
    pay_frequency: frequencies.some((item) => item.value === row.pay_frequency) ? row.pay_frequency : 'biweekly',
    hire_date: dateOnly(row.hire_date),
    active: row.active !== false,
  }
  formError.value = ''
  employeeDialogOpen.value = true
}

async function saveEmployee() {
  formError.value = ''
  const name = String(employeeForm.value.full_name ?? '').trim()
  if (!name) {
    formError.value = 'Employee name is required.'
    return
  }
  if (num(employeeForm.value.rate) < 0) {
    formError.value = 'Rate cannot be negative.'
    return
  }
  const payload = {
    employee_number: String(employeeForm.value.employee_number ?? '').trim(),
    full_name: name,
    title: String(employeeForm.value.title ?? '').trim(),
    email: String(employeeForm.value.email ?? '').trim(),
    phone: String(employeeForm.value.phone ?? '').trim(),
    address: String(employeeForm.value.address ?? '').trim(),
    pay_type: employeeForm.value.pay_type,
    rate: num(employeeForm.value.rate),
    pay_frequency: employeeForm.value.pay_frequency,
    hire_date: employeeForm.value.hire_date,
    active: Boolean(employeeForm.value.active),
  }
  busy.value = true
  try {
    if (employeeForm.value.id) await api.put(`/employees/${employeeForm.value.id}`, payload)
    else await api.post('/employees', payload)
    employeeDialogOpen.value = false
    notice.value = employeeForm.value.id ? 'Employee updated.' : 'Employee added.'
    await loadEmployees()
  } catch (e) {
    formError.value = message(e, 'Unable to save this employee.')
  } finally {
    busy.value = false
  }
}

async function removeEmployee(row) {
  if (!row?.id || busy.value) return
  if (!window.confirm(`Delete employee ${employeeName(row)}?`)) return
  busy.value = true
  employeeError.value = ''
  try {
    await api.del(`/employees/${row.id}`)
    notice.value = `Employee ${employeeName(row)} deleted.`
    await loadEmployees()
  } catch (e) {
    employeeError.value = message(e, 'Unable to delete this employee.')
  } finally {
    busy.value = false
  }
}

function exportEmployees() {
  downloadCsv('payroll-employees.csv', [
    { label: 'Employee #', key: 'employee_number' },
    { label: 'Name', key: 'full_name' },
    { label: 'Title', key: 'title' },
    { label: 'Pay Type', value: (row) => (row.pay_type === 'salary' ? 'Salary' : 'Hourly') },
    { label: 'Rate', value: (row) => num(row.rate).toFixed(2) },
    { label: 'Frequency', key: 'pay_frequency' },
    { label: 'Hire Date', value: (row) => dateOnly(row.hire_date) },
    { label: 'Active', value: (row) => (row.active === false ? 'No' : 'Yes') },
  ], visibleEmployees.value)
}

function openPaycheckNew() {
  paycheckForm.value = blankPaycheck()
  paycheckReadonly.value = false
  formError.value = ''
  paycheckDialogOpen.value = true
}

function openPaycheckEdit(row, readOnly = false) {
  if (!row?.id) return
  const lines = normalizeList(row.lines).map((line) => ({
    id: line.id ?? null,
    kind: ['earning', 'tax', 'deduction'].includes(line.kind) ? line.kind : 'earning',
    name: line.name ?? '',
    hours: num(line.hours),
    rate: num(line.rate),
    amount: num(line.amount),
    liability_account_id: line.liability_account_id ?? '',
  }))
  paycheckForm.value = {
    id: row.id,
    employee_id: row.employee_id ?? '',
    pay_period_start: dateOnly(row.pay_period_start),
    pay_period_end: dateOnly(row.pay_period_end),
    check_date: dateOnly(row.check_date) || today(),
    number: row.number ?? '',
    gross: num(row.gross),
    taxes: num(row.taxes),
    deductions: num(row.deductions),
    net: num(row.net),
    status: row.status === 'paid' ? 'paid' : 'draft',
    memo: row.memo ?? '',
    lines: lines.length ? lines : [blankLine()],
  }
  paycheckReadonly.value = readOnly
  formError.value = ''
  paycheckDialogOpen.value = true
}

function addLine() {
  paycheckForm.value.lines.push(blankLine())
}
function removeLine(index) {
  paycheckForm.value.lines.splice(index, 1)
  if (!paycheckForm.value.lines.length) paycheckForm.value.lines.push(blankLine())
}

async function savePaycheck() {
  formError.value = ''
  if (!paycheckForm.value.employee_id) {
    formError.value = 'Select an employee before saving.'
    return
  }
  if (!paycheckForm.value.pay_period_start || !paycheckForm.value.pay_period_end) {
    formError.value = 'Enter both pay period dates.'
    return
  }
  const lines = asArray(paycheckForm.value.lines).map((line) => ({
    ...(line.id ? { id: line.id } : {}),
    kind: line.kind,
    name: String(line.name ?? '').trim(),
    hours: num(line.hours),
    rate: num(line.rate),
    amount: lineAmount(line),
    liability_account_id: line.liability_account_id === '' || line.liability_account_id == null
      ? null
      : Number(line.liability_account_id),
  }))
  const payload = {
    employee_id: Number(paycheckForm.value.employee_id),
    pay_period_start: paycheckForm.value.pay_period_start,
    pay_period_end: paycheckForm.value.pay_period_end,
    check_date: paycheckForm.value.check_date,
    number: String(paycheckForm.value.number ?? '').trim(),
    gross: paycheckPreview.value.gross,
    taxes: paycheckPreview.value.taxes,
    deductions: paycheckPreview.value.deductions,
    net: paycheckPreview.value.net,
    status: paycheckForm.value.status,
    memo: String(paycheckForm.value.memo ?? '').trim(),
    lines,
  }
  busy.value = true
  try {
    if (paycheckForm.value.id) await api.put(`/payroll/paychecks/${paycheckForm.value.id}`, payload)
    else await api.post('/payroll/paychecks', payload)
    paycheckDialogOpen.value = false
    notice.value = paycheckForm.value.id ? 'Paycheck updated.' : 'Paycheck created.'
    await loadPaychecks()
  } catch (e) {
    formError.value = message(e, 'Unable to save this paycheck.')
  } finally {
    busy.value = false
  }
}

async function payPaycheck(row) {
  if (!row?.id || row.status === 'paid' || busy.value) return
  if (!window.confirm(`Mark paycheck ${row.number || `#${row.id}`} for ${employeeName(row)} as paid?`)) return
  busy.value = true
  paycheckError.value = ''
  try {
    await api.post(`/payroll/paychecks/${row.id}/pay`)
    notice.value = `Paycheck ${row.number || `#${row.id}`} marked as paid.`
    await loadPaychecks()
  } catch (e) {
    paycheckError.value = message(e, 'Unable to mark this paycheck as paid.')
  } finally {
    busy.value = false
  }
}

async function removePaycheck(row) {
  if (!row?.id || busy.value) return
  if (!window.confirm(`Delete paycheck ${row.number || `#${row.id}`}?`)) return
  busy.value = true
  paycheckError.value = ''
  try {
    await api.del(`/payroll/paychecks/${row.id}`)
    notice.value = `Paycheck ${row.number || `#${row.id}`} deleted.`
    await loadPaychecks()
  } catch (e) {
    paycheckError.value = message(e, 'Unable to delete this paycheck.')
  } finally {
    busy.value = false
  }
}

function openFromTime() {
  fromTimeForm.value = { employee_id: '', from: startOfWeek(today()), to: today() }
  fromTimeError.value = ''
  fromTimeDialogOpen.value = true
}

async function createFromTime() {
  fromTimeError.value = ''
  if (!fromTimeForm.value.employee_id) {
    fromTimeError.value = 'Select an employee.'
    return
  }
  if (!fromTimeForm.value.from || !fromTimeForm.value.to) {
    fromTimeError.value = 'Enter both a start and end date.'
    return
  }
  busy.value = true
  try {
    const result = await api.post('/payroll/paychecks/from-time', {
      employee_id: Number(fromTimeForm.value.employee_id),
      from: fromTimeForm.value.from,
      to: fromTimeForm.value.to,
    })
    fromTimeDialogOpen.value = false
    const created = isObject(result) ? (isObject(result.paycheck) ? result.paycheck : result) : null
    notice.value = created?.number
      ? `Paycheck ${created.number} created from time entries.`
      : 'Paycheck created from time entries.'
    await loadPaychecks()
  } catch (e) {
    fromTimeError.value = message(e, 'Unable to create a paycheck from time entries.')
  } finally {
    busy.value = false
  }
}

function exportPaychecks() {
  downloadCsv('payroll-paychecks.csv', [
    { label: 'Number', key: 'number' },
    { label: 'Employee', value: (row) => employeeName(row) },
    { label: 'Period Start', value: (row) => dateOnly(row.pay_period_start) },
    { label: 'Period End', value: (row) => dateOnly(row.pay_period_end) },
    { label: 'Check Date', value: (row) => dateOnly(row.check_date) },
    { label: 'Gross', value: (row) => num(row.gross).toFixed(2) },
    { label: 'Taxes', value: (row) => num(row.taxes).toFixed(2) },
    { label: 'Deductions', value: (row) => num(row.deductions).toFixed(2) },
    { label: 'Net', value: (row) => num(row.net).toFixed(2) },
    { label: 'Status', key: 'status' },
    { label: 'Memo', key: 'memo' },
  ], visiblePaychecks.value)
}

async function saveSettings() {
  formError.value = ''
  settingsError.value = ''
  for (const field of rateFields) {
    if (num(settingsForm.value[field]) < 0) {
      formError.value = 'Tax rates cannot be negative.'
      return
    }
  }
  const payload = {
    additional_withholding: num(settingsForm.value.additional_withholding),
    liability_account_id: settingsForm.value.liability_account_id === '' || settingsForm.value.liability_account_id == null
      ? null
      : Number(settingsForm.value.liability_account_id),
  }
  for (const field of rateFields) payload[field] = num(settingsForm.value[field]) / 100
  busy.value = true
  try {
    await api.put('/payroll/settings', payload)
    notice.value = 'Payroll settings saved.'
  } catch (e) {
    settingsError.value = message(e, 'Unable to save payroll settings.')
  } finally {
    busy.value = false
  }
}

onMounted(() => {
  loadAccounts()
  loadEmployees()
  loadPaychecks()
  loadSettings()
  loadReports()
})
</script>

<template>
  <QbdWindow title="Payroll Center" subtitle="Employees, Paychecks &amp; Taxes" icon="users">
    <template #toolbar>
      <template v-if="activeTab === 'employees'">
        <button class="btn primary" type="button" @click="openEmployeeNew"><span class="btn-icon">✚</span> New Employee</button>
        <span class="toolbar-sep"></span>
        <button class="btn" type="button" :disabled="busy" @click="refreshVisible"><span class="btn-icon">↻</span> Refresh</button>
        <button class="btn" type="button" @click="exportEmployees"><span class="btn-icon">⇩</span> Export CSV</button>
      </template>
      <template v-else-if="activeTab === 'paychecks'">
        <button class="btn primary" type="button" @click="openPaycheckNew"><span class="btn-icon">✚</span> New Paycheck</button>
        <button class="btn" type="button" :disabled="busy" @click="openFromTime"><span class="btn-icon">⏱</span> From Time Entries</button>
        <span class="toolbar-sep"></span>
        <button class="btn" type="button" :disabled="busy" @click="refreshVisible"><span class="btn-icon">↻</span> Refresh</button>
        <button class="btn" type="button" @click="exportPaychecks"><span class="btn-icon">⇩</span> Export CSV</button>
      </template>
      <template v-else>
        <button class="btn" type="button" :disabled="busy" @click="refreshVisible"><span class="btn-icon">↻</span> Refresh</button>
      </template>
      <span v-if="activeTab === 'employees'" class="toolbar-search">
        <label for="payroll-employee-search">Search:</label>
        <input id="payroll-employee-search" v-model="employeeSearch" type="text" placeholder="Find employee…" />
      </span>
      <span v-if="activeTab === 'paychecks'" class="toolbar-search">
        <label for="payroll-check-search">Search:</label>
        <input id="payroll-check-search" v-model="paycheckSearch" type="text" placeholder="Find paycheck…" />
      </span>
    </template>

    <div class="local-tabs">
      <button
        v-for="tab in tabs"
        :key="tab.key"
        class="local-tab"
        :class="{ active: activeTab === tab.key }"
        type="button"
        @click="activeTab = tab.key"
      >
        <NavIcon :name="tab.icon" :size="12" /> {{ tab.label }}
      </button>
    </div>

    <p v-if="notice" class="notice">{{ notice }}</p>

    <section v-if="activeTab === 'employees'" class="local-panel">
      <p v-if="employeeError" class="error-bar">{{ employeeError }}</p>
      <div class="table-caption">
        <strong>{{ visibleEmployees.length }}</strong> employee(s)
        <span v-if="!employees.length && !employeeError" class="hint">Use New Employee to add the first employee.</span>
      </div>
      <div class="table-wrap">
        <table class="data-table">
          <thead>
            <tr>
              <th>Emp #</th><th>Name</th><th>Title</th><th>Pay Type</th><th class="num">Rate</th>
              <th>Frequency</th><th>Hire Date</th><th class="center">Active</th><th class="center">Actions</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(row, index) in visibleEmployees" :key="row.id ?? index">
              <td>{{ row.employee_number || '—' }}</td>
              <td class="bold">{{ employeeName(row) }}</td>
              <td>{{ row.title || '—' }}</td>
              <td>{{ row.pay_type === 'salary' ? 'Salary' : 'Hourly' }}</td>
              <td class="num">{{ row.pay_type === 'salary' ? money(row.rate) : `${money(row.rate)}/hr` }}</td>
              <td>{{ humanize(row.pay_frequency) || '—' }}</td>
              <td>{{ dateOnly(row.hire_date) || '—' }}</td>
              <td class="center"><span class="tag" :class="row.active === false ? 'muted' : 'positive'">{{ row.active === false ? 'No' : 'Yes' }}</span></td>
              <td class="center">
                <button class="btn" type="button" :disabled="busy" @click="openEmployeeEdit(row)">Edit</button>
                <button class="btn" type="button" :disabled="busy" @click="removeEmployee(row)">✕</button>
              </td>
            </tr>
            <tr v-if="!visibleEmployees.length"><td class="center" colspan="9">No employees found.</td></tr>
          </tbody>
        </table>
      </div>
    </section>

    <section v-if="activeTab === 'paychecks'" class="local-panel">
      <p v-if="paycheckError" class="error-bar">{{ paycheckError }}</p>
      <div class="table-caption">
        <strong>{{ visiblePaychecks.length }}</strong> paycheck(s) &nbsp;·&nbsp; Net: <strong>{{ money(paycheckTotals.net) }}</strong>
        <span v-if="!paychecks.length && !paycheckError" class="hint">Create a paycheck or generate one from time entries.</span>
      </div>
      <div class="table-wrap">
        <table class="data-table">
          <thead>
            <tr>
              <th>Number</th><th>Employee</th><th>Pay Period</th><th>Check Date</th><th class="num">Gross</th>
              <th class="num">Taxes</th><th class="num">Deductions</th><th class="num">Net</th>
              <th class="center">Status</th><th class="center">Actions</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(row, index) in visiblePaychecks" :key="row.id ?? index">
              <td class="bold">{{ row.number || `#${row.id ?? '—'}` }}</td>
              <td>{{ employeeName(row) }}</td>
              <td>{{ dateOnly(row.pay_period_start) || '—' }} – {{ dateOnly(row.pay_period_end) || '—' }}</td>
              <td>{{ dateOnly(row.check_date) || '—' }}</td>
              <td class="num">{{ money(row.gross) }}</td>
              <td class="num">{{ money(row.taxes) }}</td>
              <td class="num">{{ money(row.deductions) }}</td>
              <td class="num">{{ money(row.net) }}</td>
              <td class="center"><span class="status" :class="`status--${row.status === 'paid' ? 'paid' : 'draft'}`">{{ row.status === 'paid' ? 'Paid' : 'Draft' }}</span></td>
              <td class="center">
                <button class="btn" type="button" @click="openPaycheckEdit(row, true)">View</button>
                <button class="btn" type="button" :disabled="busy" @click="openPaycheckEdit(row)">Edit</button>
                <button class="btn" type="button" :disabled="busy || row.status === 'paid'" @click="payPaycheck(row)">Pay</button>
                <button class="btn" type="button" :disabled="busy" @click="removePaycheck(row)">✕</button>
              </td>
            </tr>
            <tr v-if="!visiblePaychecks.length"><td class="center" colspan="10">No paychecks found.</td></tr>
          </tbody>
          <tfoot v-if="visiblePaychecks.length">
            <tr>
              <th colspan="4" class="num">Total</th>
              <th class="num">{{ money(paycheckTotals.gross) }}</th>
              <th class="num">{{ money(paycheckTotals.taxes) }}</th>
              <th class="num">{{ money(paycheckTotals.deductions) }}</th>
              <th class="num">{{ money(paycheckTotals.net) }}</th>
              <th colspan="2"></th>
            </tr>
          </tfoot>
        </table>
      </div>
    </section>

    <section v-if="activeTab === 'settings'" class="local-panel">
      <p v-if="settingsError" class="error-bar">{{ settingsError }}</p>
      <p v-if="accountsError" class="error-bar">{{ accountsError }}</p>
      <p class="notice">Enter tax rates as percentages (for example 6.2 for 6.2%). They are saved to the API as decimal rates.</p>
      <form id="payroll-settings-form" class="field-grid" @submit.prevent="saveSettings">
        <div class="field">
          <label for="settings-federal">Federal Rate (%):</label>
          <div class="control"><input id="settings-federal" v-model.number="settingsForm.federal_rate" type="number" min="0" step="0.01" /></div>
        </div>
        <div class="field">
          <label for="settings-state">State Rate (%):</label>
          <div class="control"><input id="settings-state" v-model.number="settingsForm.state_rate" type="number" min="0" step="0.01" /></div>
        </div>
        <div class="field">
          <label for="settings-ss">Social Security (%):</label>
          <div class="control"><input id="settings-ss" v-model.number="settingsForm.social_security_rate" type="number" min="0" step="0.01" /></div>
        </div>
        <div class="field">
          <label for="settings-medicare">Medicare (%):</label>
          <div class="control"><input id="settings-medicare" v-model.number="settingsForm.medicare_rate" type="number" min="0" step="0.01" /></div>
        </div>
        <div class="field">
          <label for="settings-withholding">Additional Withholding:</label>
          <div class="control"><input id="settings-withholding" v-model.number="settingsForm.additional_withholding" type="number" min="0" step="0.01" /></div>
        </div>
        <div class="field">
          <label for="settings-liability">Liability Account:</label>
          <div class="control">
            <select id="settings-liability" v-model="settingsForm.liability_account_id">
              <option value="">— None —</option>
              <option v-for="account in accountOptions" :key="account.id" :value="account.id">{{ accountLabel(account) }}</option>
            </select>
          </div>
        </div>
      </form>
      <p v-if="formError && activeTab === 'settings'" class="error-bar">{{ formError }}</p>
      <div class="report-toolbar">
        <button class="btn primary" type="submit" form="payroll-settings-form" :disabled="busy">Save Settings</button>
        <span class="hint">Stored rates: {{ percentText(settingsForm.federal_rate) }} federal, {{ percentText(settingsForm.state_rate) }} state.</span>
      </div>
    </section>

    <section v-if="activeTab === 'reports'" class="local-panel">
      <div class="report-toolbar">
        <button class="btn" type="button" :disabled="busy" @click="loadReports"><span class="btn-icon">↻</span> Refresh Reports</button>
        <span class="muted">Payroll summary and withheld taxes</span>
      </div>
      <div v-for="report in reportSections" :key="report.key">
        <div class="table-caption">
          <strong>{{ report.title }}</strong>
          <span v-if="reportErrors[report.key]" class="hint">{{ reportErrors[report.key] }}</span>
        </div>
        <div class="table-wrap">
          <table class="report-table">
            <thead>
              <tr>
                <th v-for="column in reportColumns(payrollReports[report.key])" :key="column.key">{{ column.label }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(row, index) in payrollReports[report.key].rows" :key="index">
                <td
                  v-for="column in reportColumns(payrollReports[report.key])"
                  :key="column.key"
                  :class="{ amount: isNumericCell(row[column.key]) }"
                >{{ reportCell(row[column.key], column.key) }}</td>
              </tr>
              <tr v-if="!payrollReports[report.key].rows.length">
                <td class="center" :colspan="reportColspan(payrollReports[report.key])">{{ report.empty }}</td>
              </tr>
              <tr v-if="Object.keys(payrollReports[report.key].totals).length" class="grand">
                <td
                  v-for="(column, columnIndex) in reportColumns(payrollReports[report.key])"
                  :key="column.key"
                  :class="{ amount: columnIndex > 0 }"
                >{{ reportTotalCell(payrollReports[report.key], column.key, columnIndex) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </section>

    <QbdDialog
      :title="employeeForm.id ? 'Edit Employee' : 'New Employee'"
      icon="users"
      :open="employeeDialogOpen"
      @close="employeeDialogOpen = false"
    >
      <form id="employee-form" class="field-grid" @submit.prevent="saveEmployee">
        <div class="field">
          <label for="employee-number">Employee #:</label>
          <div class="control"><input id="employee-number" v-model="employeeForm.employee_number" type="text" /></div>
        </div>
        <div class="field">
          <label class="required" for="employee-name">Name:</label>
          <div class="control"><input id="employee-name" v-model="employeeForm.full_name" type="text" required /></div>
        </div>
        <div class="field">
          <label for="employee-title">Title:</label>
          <div class="control"><input id="employee-title" v-model="employeeForm.title" type="text" /></div>
        </div>
        <div class="field">
          <label for="employee-email">Email:</label>
          <div class="control"><input id="employee-email" v-model="employeeForm.email" type="email" /></div>
        </div>
        <div class="field">
          <label for="employee-phone">Phone:</label>
          <div class="control"><input id="employee-phone" v-model="employeeForm.phone" type="text" /></div>
        </div>
        <div class="field">
          <label for="employee-hire">Hire Date:</label>
          <div class="control"><input id="employee-hire" v-model="employeeForm.hire_date" type="date" /></div>
        </div>
        <div class="field full">
          <label for="employee-address">Address:</label>
          <div class="control"><input id="employee-address" v-model="employeeForm.address" type="text" /></div>
        </div>
        <div class="field">
          <label for="employee-pay-type">Pay Type:</label>
          <div class="control">
            <select id="employee-pay-type" v-model="employeeForm.pay_type">
              <option v-for="type in payTypes" :key="type.value" :value="type.value">{{ type.label }}</option>
            </select>
          </div>
        </div>
        <div class="field">
          <label for="employee-rate">Rate:</label>
          <div class="control"><input id="employee-rate" v-model.number="employeeForm.rate" type="number" min="0" step="0.01" /></div>
        </div>
        <div class="field">
          <label for="employee-frequency">Pay Frequency:</label>
          <div class="control">
            <select id="employee-frequency" v-model="employeeForm.pay_frequency">
              <option v-for="item in frequencies" :key="item.value" :value="item.value">{{ item.label }}</option>
            </select>
          </div>
        </div>
        <div class="field check">
          <label for="employee-active">Active:</label>
          <div class="control"><input id="employee-active" v-model="employeeForm.active" type="checkbox" /></div>
        </div>
      </form>
      <p v-if="formError && employeeDialogOpen" class="error-bar">{{ formError }}</p>
      <template #footer>
        <button class="btn primary" type="submit" form="employee-form" :disabled="busy">Save &amp; Close</button>
        <button class="btn" type="button" @click="employeeDialogOpen = false">Cancel</button>
      </template>
    </QbdDialog>

    <QbdDialog
      :title="paycheckDialogTitle"
      icon="time"
      :open="paycheckDialogOpen"
      :wide="true"
      @close="paycheckDialogOpen = false"
    >
      <form id="paycheck-form" class="field-grid" @submit.prevent="savePaycheck">
        <div class="field">
          <label class="required" for="paycheck-employee">Employee:</label>
          <div class="control">
            <select id="paycheck-employee" v-model="paycheckForm.employee_id" required :disabled="paycheckReadonly">
              <option value="" disabled>Select employee…</option>
              <option v-for="employee in employeeOptions" :key="employee.id" :value="employee.id">{{ employeeName(employee) }}</option>
            </select>
          </div>
        </div>
        <div class="field">
          <label for="paycheck-number">Check Number:</label>
          <div class="control"><input id="paycheck-number" v-model="paycheckForm.number" type="text" :disabled="paycheckReadonly" /></div>
        </div>
        <div class="field">
          <label class="required" for="paycheck-start">Period Start:</label>
          <div class="control"><input id="paycheck-start" v-model="paycheckForm.pay_period_start" type="date" required :disabled="paycheckReadonly" /></div>
        </div>
        <div class="field">
          <label class="required" for="paycheck-end">Period End:</label>
          <div class="control"><input id="paycheck-end" v-model="paycheckForm.pay_period_end" type="date" required :disabled="paycheckReadonly" /></div>
        </div>
        <div class="field">
          <label for="paycheck-date">Check Date:</label>
          <div class="control"><input id="paycheck-date" v-model="paycheckForm.check_date" type="date" :disabled="paycheckReadonly" /></div>
        </div>
        <div class="field">
          <label for="paycheck-status">Status:</label>
          <div class="control">
            <select id="paycheck-status" v-model="paycheckForm.status" :disabled="paycheckReadonly">
              <option value="draft">Draft</option>
              <option value="paid">Paid</option>
            </select>
          </div>
        </div>
        <div class="field full">
          <label for="paycheck-memo">Memo:</label>
          <div class="control"><input id="paycheck-memo" v-model="paycheckForm.memo" type="text" :disabled="paycheckReadonly" /></div>
        </div>
      </form>

      <div class="table-caption"><strong>Earnings, Taxes &amp; Deductions</strong></div>
      <div class="table-wrap">
        <table class="line-items">
          <thead>
            <tr>
              <th>Kind</th><th>Name</th><th class="num">Hours</th><th class="num">Rate</th><th class="num">Amount</th>
              <th>Liability Account</th><th v-if="!paycheckReadonly" class="center">Remove</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(line, index) in paycheckForm.lines" :key="line.id ?? index">
              <td>
                <select v-model="line.kind" :disabled="paycheckReadonly">
                  <option value="earning">Earning</option>
                  <option value="tax">Tax</option>
                  <option value="deduction">Deduction</option>
                </select>
              </td>
              <td><input v-model="line.name" type="text" :disabled="paycheckReadonly" /></td>
              <td class="num"><input v-model.number="line.hours" type="number" min="0" step="0.01" :disabled="paycheckReadonly" /></td>
              <td class="num"><input v-model.number="line.rate" type="number" min="0" step="0.01" :disabled="paycheckReadonly" /></td>
              <td class="num"><input v-model.number="line.amount" type="number" step="0.01" :disabled="paycheckReadonly" /></td>
              <td>
                <select v-model="line.liability_account_id" :disabled="paycheckReadonly">
                  <option value="">— None —</option>
                  <option v-for="account in accountOptions" :key="account.id" :value="account.id">{{ accountLabel(account) }}</option>
                </select>
              </td>
              <td v-if="!paycheckReadonly" class="center">
                <button class="btn row-remove" type="button" title="Remove line" @click="removeLine(index)">✕</button>
              </td>
            </tr>
            <tr v-if="!paycheckForm.lines.length"><td class="center" colspan="7">No lines. Add one below.</td></tr>
          </tbody>
          <tfoot>
            <tr>
              <th colspan="4">Preview totals</th>
              <th class="num">Net</th>
              <th colspan="2">{{ money(paycheckPreview.net) }}</th>
            </tr>
          </tfoot>
        </table>
      </div>

      <div class="report-toolbar">
        <button v-if="!paycheckReadonly" class="btn" type="button" @click="addLine"><span class="btn-icon">✚</span> Add Line</button>
        <span>Gross: <strong class="amount">{{ money(paycheckPreview.gross) }}</strong></span>
        <span>Taxes: <strong class="amount">{{ money(paycheckPreview.taxes) }}</strong></span>
        <span>Deductions: <strong class="amount">{{ money(paycheckPreview.deductions) }}</strong></span>
        <span>Net: <strong class="amount">{{ money(paycheckPreview.net) }}</strong></span>
      </div>
      <p v-if="!employees.length && !paycheckReadonly" class="notice">Add employees first, or enter an employee number to create a paycheck.</p>
      <p v-if="formError && paycheckDialogOpen" class="error-bar">{{ formError }}</p>
      <template #footer>
        <button v-if="!paycheckReadonly" class="btn primary" type="submit" form="paycheck-form" :disabled="busy">Save &amp; Close</button>
        <button class="btn" type="button" @click="paycheckDialogOpen = false">{{ paycheckReadonly ? 'Close' : 'Cancel' }}</button>
      </template>
    </QbdDialog>

    <QbdDialog
      title="Create Paycheck from Time Entries"
      icon="time"
      :open="fromTimeDialogOpen"
      @close="fromTimeDialogOpen = false"
    >
      <form id="from-time-form" class="field-grid" @submit.prevent="createFromTime">
        <div class="field full">
          <label class="required" for="from-time-employee">Employee:</label>
          <div class="control">
            <select id="from-time-employee" v-model="fromTimeForm.employee_id" required>
              <option value="" disabled>Select employee…</option>
              <option v-for="employee in employees" :key="employee.id" :value="employee.id">{{ employeeName(employee) }}</option>
            </select>
          </div>
        </div>
        <div class="field">
          <label class="required" for="from-time-from">From:</label>
          <div class="control"><input id="from-time-from" v-model="fromTimeForm.from" type="date" required /></div>
        </div>
        <div class="field">
          <label class="required" for="from-time-to">To:</label>
          <div class="control"><input id="from-time-to" v-model="fromTimeForm.to" type="date" required /></div>
        </div>
      </form>
      <p v-if="!employees.length" class="notice">No employees are available. Add an employee before generating a paycheck.</p>
      <p v-if="fromTimeError && fromTimeDialogOpen" class="error-bar">{{ fromTimeError }}</p>
      <template #footer>
        <button class="btn primary" type="submit" form="from-time-form" :disabled="busy">Create Paycheck</button>
        <button class="btn" type="button" @click="fromTimeDialogOpen = false">Cancel</button>
      </template>
    </QbdDialog>
  </QbdWindow>
</template>
