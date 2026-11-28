<script setup>
import { computed, onMounted, ref } from 'vue'
import { api } from '../api'
import QbdWindow from '../components/QbdWindow.vue'
import QbdDialog from '../components/QbdDialog.vue'
import { downloadCsv } from '../utils/export'

const months = [
  { value: 1, label: 'January' }, { value: 2, label: 'February' }, { value: 3, label: 'March' },
  { value: 4, label: 'April' }, { value: 5, label: 'May' }, { value: 6, label: 'June' },
  { value: 7, label: 'July' }, { value: 8, label: 'August' }, { value: 9, label: 'September' },
  { value: 10, label: 'October' }, { value: 11, label: 'November' }, { value: 12, label: 'December' },
]

const asArray = (value) => (Array.isArray(value) ? value : [])
const num = (value) => Number(value ?? 0) || 0
const money = (value) => `$${num(value).toFixed(2)}`
const monthLabel = (month) => months.find((entry) => entry.value === Number(month))?.label || (month ? `Month ${month}` : '—')

const budgets = ref([])
const accounts = ref([])
const variance = ref([])
const year = ref(new Date().getFullYear())
const error = ref('')
const varianceError = ref('')
const formError = ref('')
const notice = ref('')
const search = ref('')
const dialogOpen = ref(false)
const busy = ref(false)

const blank = () => ({
  id: null,
  year: year.value,
  month: 1,
  account_id: '',
  amount: 0,
})
const form = ref(blank())

const accountOptions = computed(() => {
  const options = [...accounts.value]
  const current = String(form.value.account_id ?? '')
  if (current && !options.some((row) => String(row.id) === current)) {
    options.push({ id: current, code: '', name: `Account #${current}` })
  }
  return options
})
const accountLabel = (row) => {
  const code = String(row?.code ?? '').trim()
  const name = String(row?.account ?? '').trim()
  if (code || name) return [code, name].filter(Boolean).join(' — ')
  const match = accounts.value.find((account) => String(account.id) === String(row?.account_id))
  if (match) return [match.code, match.name].filter(Boolean).join(' — ') || `Account #${match.id}`
  return row?.account_id ? `Account #${row.account_id}` : 'Unassigned'
}
const visible = computed(() => {
  const query = search.value.trim().toLowerCase()
  const rows = budgets.value.filter((row) => {
    if (!query) return true
    return [monthLabel(row?.month), accountLabel(row), row?.code, row?.amount]
      .some((value) => String(value ?? '').toLowerCase().includes(query))
  })
  return rows.sort((a, b) => {
    const byMonth = num(a?.month) - num(b?.month)
    if (byMonth) return byMonth
    const byCode = String(a?.code ?? '').localeCompare(String(b?.code ?? ''))
    if (byCode) return byCode
    return accountLabel(a).localeCompare(accountLabel(b))
  })
})
const total = computed(() => visible.value.reduce((sum, row) => sum + num(row?.amount), 0))
const varianceTotals = computed(() => variance.value.reduce((acc, row) => ({
  budget: acc.budget + num(row.budget),
  actual: acc.actual + num(row.actual),
  variance: acc.variance + num(row.variance),
}), { budget: 0, actual: 0, variance: 0 }))

function normalizeVariance(data) {
  const rows = asArray(data)
  if (!rows.length && data && typeof data === 'object') {
    rows.push(...asArray(data.rows), ...asArray(data.data))
  }
  return rows
    .filter((row) => row && typeof row === 'object')
    .map((row) => {
      const budget = num(row.budget ?? row.budget_amount)
      const actual = num(row.actual ?? row.actual_amount)
      return {
        account: row.account || row.account_name || row.name || '—',
        budget,
        actual,
        variance: num(row.variance ?? (actual - budget)),
      }
    })
}

async function load() {
  error.value = ''
  const selectedYear = Number(year.value) || new Date().getFullYear()
  try {
    const [budgetList, accountList] = await Promise.all([
      api.get(`/budgets?year=${selectedYear}`),
      api.get('/accounts'),
    ])
    budgets.value = asArray(budgetList)
    accounts.value = asArray(accountList)
  } catch (e) {
    error.value = e.message
  }
  await loadVariance()
}

async function loadVariance() {
  varianceError.value = ''
  const selectedYear = Number(year.value) || new Date().getFullYear()
  try {
    variance.value = normalizeVariance(await api.get(`/reports/budget-vs-actual?year=${selectedYear}`))
  } catch (e) {
    variance.value = []
    varianceError.value = e.message
  }
}

function loadAll() {
  notice.value = ''
  load()
}

function openNew() {
  form.value = blank()
  formError.value = ''
  dialogOpen.value = true
}

function openEdit(row) {
  if (!row?.id) return
  form.value = {
    id: row.id,
    year: Number(row.year ?? year.value),
    month: Number(row.month ?? 1),
    account_id: row.account_id ?? '',
    amount: num(row.amount),
  }
  formError.value = ''
  dialogOpen.value = true
}

async function save() {
  formError.value = ''
  const targetYear = Number(form.value.year)
  if (!Number.isFinite(targetYear) || targetYear < 1900 || targetYear > 2100) {
    formError.value = 'Enter a valid year between 1900 and 2100.'
    return
  }
  if (!form.value.month) {
    formError.value = 'Select a month.'
    return
  }
  if (!form.value.account_id) {
    formError.value = 'Select an account.'
    return
  }
  if (num(form.value.amount) < 0) {
    formError.value = 'Amount cannot be negative.'
    return
  }
  const payload = {
    year: targetYear,
    month: Number(form.value.month),
    account_id: Number(form.value.account_id),
    amount: Number(form.value.amount),
  }
  busy.value = true
  try {
    if (form.value.id) await api.put(`/budgets/${form.value.id}`, payload)
    else await api.post('/budgets', payload)
    dialogOpen.value = false
    year.value = targetYear
    notice.value = form.value.id ? 'Budget amount updated.' : 'Budget amount added.'
    await load()
  } catch (e) {
    formError.value = e.message
  } finally {
    busy.value = false
  }
}

async function remove(row) {
  if (!row?.id || busy.value) return
  if (!window.confirm(`Delete budget for ${monthLabel(row.month)} — ${accountLabel(row)}?`)) return
  busy.value = true
  error.value = ''
  try {
    await api.del(`/budgets/${row.id}`)
    notice.value = 'Budget amount deleted.'
    await load()
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}

function exportList() {
  downloadCsv(`budgets-${year.value}.csv`, [
    { label: 'Year', key: 'year' },
    { label: 'Month', value: (row) => monthLabel(row.month) },
    { label: 'Account', value: (row) => accountLabel(row) },
    { label: 'Code', key: 'code' },
    { label: 'Amount', value: (row) => num(row.amount).toFixed(2) },
  ], visible.value)
}

onMounted(load)
</script>

<template>
  <QbdWindow title="Budgets" subtitle="Budget Entry &amp; Variance" icon="budgets">
    <template #toolbar>
      <button class="btn primary" type="button" @click="openNew"><span class="btn-icon">✚</span> New Budget</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" :disabled="busy" @click="loadAll"><span class="btn-icon">↻</span> Refresh</button>
      <button class="btn" type="button" @click="exportList"><span class="btn-icon">⇩</span> Export CSV</button>
      <span class="toolbar-sep"></span>
      <label for="budget-year">Year:</label>
      <input id="budget-year" v-model.number="year" type="number" min="1900" max="2100" style="width: 62px" @change="loadAll" />
      <span class="toolbar-search"><label for="budget-search">Search:</label><input id="budget-search" v-model="search" type="text" placeholder="Find budget…" /></span>
    </template>

    <p v-if="error" class="error-bar">{{ error }}</p>
    <p v-if="notice" class="notice">{{ notice }}</p>

    <div class="table-caption">
      <strong>{{ visible.length }}</strong> budget amount(s) for {{ year }} &nbsp;·&nbsp; Total: <strong>{{ money(total) }}</strong>
      <span v-if="!budgets.length && !error" class="hint">Use New Budget to enter the first monthly amount.</span>
    </div>
    <div class="table-wrap">
      <table class="data-table">
        <thead>
          <tr><th>Month</th><th>Account</th><th class="num">Amount</th><th class="center">Actions</th></tr>
        </thead>
        <tbody>
          <tr v-for="(row, index) in visible" :key="row.id ?? index">
            <td>{{ monthLabel(row.month) }}</td>
            <td class="bold">{{ accountLabel(row) }}</td>
            <td class="num">{{ money(row.amount) }}</td>
            <td class="center">
              <button class="btn" type="button" :disabled="busy" @click="openEdit(row)">Edit</button>
              <button class="btn" type="button" :disabled="busy" @click="remove(row)">✕</button>
            </td>
          </tr>
          <tr v-if="!visible.length"><td class="center" colspan="4">No budget amounts found for {{ year }}.</td></tr>
        </tbody>
        <tfoot v-if="visible.length">
          <tr><th colspan="2" class="num">Total</th><th class="num">{{ money(total) }}</th><th></th></tr>
        </tfoot>
      </table>
    </div>

    <div class="table-caption">
      <strong>Budget vs Actual — {{ year }}</strong>
      <span v-if="varianceError" class="hint">{{ varianceError }}</span>
    </div>
    <div class="table-wrap">
      <table class="report-table">
        <thead>
          <tr><th>Account</th><th class="num">Budget</th><th class="num">Actual</th><th class="num">Variance</th></tr>
        </thead>
        <tbody>
          <tr v-for="(row, index) in variance" :key="`${row.account}-${index}`">
            <td>{{ row.account }}</td>
            <td class="num">{{ money(row.budget) }}</td>
            <td class="num">{{ money(row.actual) }}</td>
            <td class="num" :class="{ negative: num(row.variance) < 0, positive: num(row.variance) > 0 }">{{ money(row.variance) }}</td>
          </tr>
          <tr v-if="!variance.length"><td class="center" colspan="4">No variance data available for {{ year }}.</td></tr>
        </tbody>
        <tfoot v-if="variance.length">
          <tr class="total">
            <td>Total</td>
            <td class="num">{{ money(varianceTotals.budget) }}</td>
            <td class="num">{{ money(varianceTotals.actual) }}</td>
            <td class="num">{{ money(varianceTotals.variance) }}</td>
          </tr>
        </tfoot>
      </table>
    </div>

    <QbdDialog
      :title="form.id ? 'Edit Budget Amount' : 'New Budget Amount'"
      icon="budgets"
      :open="dialogOpen"
      @close="dialogOpen = false"
    >
      <form id="budget-form" class="field-grid" @submit.prevent="save">
        <div class="field">
          <label class="required" for="budget-form-year">Year:</label>
          <div class="control"><input id="budget-form-year" v-model.number="form.year" type="number" min="1900" max="2100" required /></div>
        </div>
        <div class="field">
          <label class="required" for="budget-form-month">Month:</label>
          <div class="control">
            <select id="budget-form-month" v-model.number="form.month" required>
              <option value="" disabled>Select month…</option>
              <option v-for="month in months" :key="month.value" :value="month.value">{{ month.label }}</option>
            </select>
          </div>
        </div>
        <div class="field full">
          <label class="required" for="budget-form-account">Account:</label>
          <div class="control">
            <select id="budget-form-account" v-model="form.account_id" required>
              <option value="" disabled>Select account…</option>
              <option v-for="account in accountOptions" :key="account.id" :value="account.id">
                {{ [account.code, account.name].filter(Boolean).join(' — ') }}
              </option>
            </select>
          </div>
        </div>
        <div class="field full">
          <label class="required" for="budget-form-amount">Amount:</label>
          <div class="control"><input id="budget-form-amount" v-model.number="form.amount" type="number" min="0" step="0.01" required /></div>
        </div>
      </form>
      <p v-if="!accounts.length" class="notice">No accounts yet. Add accounts in the Chart of Accounts before creating a budget.</p>
      <p v-if="formError && dialogOpen" class="error-bar">{{ formError }}</p>
      <template #footer>
        <button class="btn primary" type="submit" form="budget-form" :disabled="busy">Save &amp; Close</button>
        <button class="btn" type="button" @click="dialogOpen = false">Cancel</button>
      </template>
    </QbdDialog>
  </QbdWindow>
</template>
