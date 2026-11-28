<script setup>
import { computed, onMounted, ref } from 'vue'
import { api } from '../api'
import QbdWindow from '../components/QbdWindow.vue'
import QbdDialog from '../components/QbdDialog.vue'
import { downloadCsv } from '../utils/export'

const entries = ref([])
const customers = ref([])
const items = ref([])
const error = ref('')
const formError = ref('')
const notice = ref('')
const search = ref('')
const customerFilter = ref('')
const dialogOpen = ref(false)
const busy = ref(false)

const asArray = (value) => (Array.isArray(value) ? value : [])
const num = (value) => Number(value ?? 0) || 0
const money = (value) => `$${num(value).toFixed(2)}`
const hours = (value) => num(value).toFixed(2)
const asFlag = (value) => value === true || value === 1 || value === '1' || value === 'true'
const isBillable = (row) => asFlag(row?.billable)
const isInvoiced = (row) => asFlag(row?.invoiced)
const canInvoice = (row) => Boolean(row?.id) && isBillable(row) && !isInvoiced(row)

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
function addDays(value, days) {
  const date = new Date(`${String(value).slice(0, 10)}T00:00:00`)
  date.setDate(date.getDate() + days)
  return isoDate(date)
}
const weekStart = ref(startOfWeek(today()))
const weekEnd = computed(() => addDays(weekStart.value, 6))

const blank = () => ({
  id: null,
  customer_id: '',
  item_id: '',
  employee: '',
  date: today(),
  hours: 1,
  rate: 0,
  billable: true,
  description: '',
})
const form = ref(blank())

const customerOptions = computed(() => {
  const options = [...customers.value]
  const current = String(form.value.customer_id ?? '')
  if (current && !options.some((row) => String(row.id) === current)) {
    options.push({ id: current, name: `Customer #${current}` })
  }
  return options
})
const visible = computed(() => {
  const query = search.value.trim().toLowerCase()
  return entries.value.filter((entry) => {
    if (customerFilter.value && String(entry?.customer_id ?? '') !== String(customerFilter.value)) return false
    if (!query) return true
    return [entry?.id, customerName(entry), itemName(entry), entry?.employee, entry?.date,
      entry?.description, entry?.hours, entry?.rate]
      .some((value) => String(value ?? '').toLowerCase().includes(query))
  })
})
const summary = computed(() => visible.value.reduce((acc, entry) => {
  const value = num(entry?.hours)
  acc.hours += value
  if (isBillable(entry)) acc.billableHours += value
  if (canInvoice(entry)) acc.unbilled += value * num(entry?.rate)
  return acc
}, { hours: 0, billableHours: 0, unbilled: 0 }))

const customerName = (entry) =>
  entry?.customer_name
  || customers.value.find((customer) => String(customer.id) === String(entry?.customer_id))?.name
  || (entry?.customer_id ? `Customer #${entry.customer_id}` : 'Unassigned')
const itemName = (entry) =>
  items.value.find((item) => String(item.id) === String(entry?.item_id))?.name
  || (entry?.item_id ? `Item #${entry.item_id}` : '—')
const rowAmount = (entry) => num(entry?.hours) * num(entry?.rate)

async function load() {
  error.value = ''
  try {
    const params = new URLSearchParams({ from: weekStart.value, to: weekEnd.value })
    if (customerFilter.value) params.set('customer_id', String(customerFilter.value))
    entries.value = asArray(await api.get(`/time-entries?${params.toString()}`))
  } catch (e) {
    error.value = e.message
  }
}

async function loadCatalog() {
  try {
    const [customerList, itemList] = await Promise.all([
      api.get('/customers'),
      api.get('/items'),
    ])
    customers.value = asArray(customerList)
    items.value = asArray(itemList)
  } catch (e) {
    error.value = e.message
  }
}

function shiftWeek(days) {
  weekStart.value = addDays(weekStart.value, days)
  notice.value = ''
  load()
}
function thisWeek() {
  weekStart.value = startOfWeek(today())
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
    customer_id: row.customer_id ?? '',
    item_id: row.item_id ?? '',
    employee: row.employee ?? '',
    date: String(row.date || today()).slice(0, 10),
    hours: num(row.hours),
    rate: num(row.rate),
    billable: isBillable(row),
    description: row.description ?? '',
  }
  formError.value = ''
  dialogOpen.value = true
}

async function save() {
  formError.value = ''
  if (!form.value.customer_id) {
    formError.value = 'Select a customer before saving.'
    return
  }
  if (!form.value.date) {
    formError.value = 'Date is required.'
    return
  }
  if (!(Number(form.value.hours) > 0)) {
    formError.value = 'Enter hours greater than zero.'
    return
  }
  if (Number(form.value.rate) < 0) {
    formError.value = 'Rate cannot be negative.'
    return
  }
  const payload = {
    customer_id: Number(form.value.customer_id),
    employee: String(form.value.employee ?? '').trim(),
    date: form.value.date,
    hours: Number(form.value.hours),
    rate: Number(form.value.rate),
    billable: Boolean(form.value.billable),
    description: String(form.value.description ?? '').trim(),
  }
  if (form.value.item_id !== '' && form.value.item_id != null) payload.item_id = Number(form.value.item_id)

  busy.value = true
  try {
    if (form.value.id) await api.put(`/time-entries/${form.value.id}`, payload)
    else await api.post('/time-entries', payload)
    dialogOpen.value = false
    notice.value = form.value.id ? 'Time entry updated.' : 'Time entry added.'
    if (startOfWeek(form.value.date) !== weekStart.value) weekStart.value = startOfWeek(form.value.date)
    await load()
  } catch (e) {
    formError.value = e.message
  } finally {
    busy.value = false
  }
}

async function remove(row) {
  if (!row?.id || busy.value) return
  if (!window.confirm(`Delete time entry #${row.id}?`)) return
  busy.value = true
  error.value = ''
  try {
    await api.del(`/time-entries/${row.id}`)
    notice.value = `Time entry #${row.id} deleted.`
    await load()
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}

async function invoice(row) {
  if (!canInvoice(row) || busy.value) return
  if (!window.confirm(`Create an invoice for ${hours(row.hours)} billable hour(s) on ${row.date || 'this entry'}?`)) return
  busy.value = true
  error.value = ''
  try {
    const result = await api.post(`/time-entries/${row.id}/invoice`)
    const invoiceId = result?.invoice?.id ?? result?.id
    notice.value = invoiceId ? `Invoice #${invoiceId} created from time entry #${row.id}.` : `Invoice created from time entry #${row.id}.`
    await load()
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}

function exportList() {
  downloadCsv('time-tracking.csv', [
    { label: 'Date', key: 'date' },
    { label: 'Customer', value: (row) => customerName(row) },
    { label: 'Item', value: (row) => itemName(row) },
    { label: 'Employee', key: 'employee' },
    { label: 'Hours', value: (row) => hours(row.hours) },
    { label: 'Rate', value: (row) => num(row.rate).toFixed(2) },
    { label: 'Amount', value: (row) => rowAmount(row).toFixed(2) },
    { label: 'Billable', value: (row) => (isBillable(row) ? 'Yes' : 'No') },
    { label: 'Invoiced', value: (row) => (isInvoiced(row) ? 'Yes' : 'No') },
    { label: 'Description', key: 'description' },
  ], visible.value)
}

onMounted(() => {
  loadCatalog()
  load()
})
</script>

<template>
  <QbdWindow title="Time Tracking" subtitle="Weekly Timesheet" icon="time">
    <template #toolbar>
      <button class="btn primary" type="button" @click="openNew"><span class="btn-icon">✚</span> New Time Entry</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" :disabled="busy" @click="load"><span class="btn-icon">↻</span> Refresh</button>
      <button class="btn" type="button" @click="exportList"><span class="btn-icon">⇩</span> Export CSV</button>
      <span class="toolbar-sep"></span>
      <label for="time-customer-filter">Customer:</label>
      <select id="time-customer-filter" v-model="customerFilter" @change="load">
        <option value="">All customers</option>
        <option v-for="customer in customers" :key="customer.id" :value="customer.id">{{ customer.name }}</option>
      </select>
      <span class="toolbar-search"><label for="time-search">Search:</label><input id="time-search" v-model="search" type="text" placeholder="Find entry…" /></span>
    </template>

    <p v-if="error" class="error-bar">{{ error }}</p>
    <p v-if="notice" class="notice">{{ notice }}</p>

    <div class="report-toolbar">
      <button class="btn" type="button" :disabled="busy" @click="shiftWeek(-7)">◀ Previous Week</button>
      <strong>{{ weekStart }} – {{ weekEnd }}</strong>
      <button class="btn" type="button" :disabled="busy" @click="shiftWeek(7)">Next Week ▶</button>
      <button class="btn" type="button" :disabled="busy" @click="thisWeek">This Week</button>
      <span class="toolbar-sep"></span>
      <span>Total hours: <strong>{{ hours(summary.hours) }}</strong></span>
      <span>Billable hours: <strong>{{ hours(summary.billableHours) }}</strong></span>
      <span>Unbilled: <strong class="amount">{{ money(summary.unbilled) }}</strong></span>
    </div>

    <div class="table-caption">
      <strong>{{ visible.length }}</strong> time entr{{ visible.length === 1 ? 'y' : 'ies' }} for this week
      <span v-if="!entries.length && !error" class="hint">Use New Time Entry to track your first hours.</span>
    </div>
    <div class="table-wrap">
      <table class="data-table">
        <thead>
          <tr>
            <th>Date</th><th>Customer</th><th>Item</th><th>Employee</th><th class="num">Hours</th>
            <th class="num">Rate</th><th class="num">Amount</th><th class="center">Billable</th>
            <th class="center">Invoiced</th><th class="center">Invoice</th><th class="center">Edit</th><th class="center">Delete</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="(entry, index) in visible" :key="entry.id ?? index">
            <td>{{ entry.date || '—' }}</td>
            <td class="bold">{{ customerName(entry) }}</td>
            <td>{{ itemName(entry) }}</td>
            <td>{{ entry.employee || '—' }}</td>
            <td class="num">{{ hours(entry.hours) }}</td>
            <td class="num">{{ money(entry.rate) }}</td>
            <td class="num">{{ money(rowAmount(entry)) }}</td>
            <td class="center"><span class="tag" :class="isBillable(entry) ? 'positive' : 'muted'">{{ isBillable(entry) ? 'Yes' : 'No' }}</span></td>
            <td class="center"><span class="tag" :class="isInvoiced(entry) ? 'positive' : 'muted'">{{ isInvoiced(entry) ? 'Yes' : 'No' }}</span></td>
            <td class="center"><button class="btn" type="button" :disabled="!canInvoice(entry) || busy" title="Create an invoice from this entry" @click="invoice(entry)">Invoice</button></td>
            <td class="center"><button class="btn" type="button" :disabled="busy" @click="openEdit(entry)">Edit</button></td>
            <td class="center"><button class="btn" type="button" :disabled="busy" @click="remove(entry)">✕</button></td>
          </tr>
          <tr v-if="!visible.length"><td class="center" colspan="12">No time entries for this week.</td></tr>
        </tbody>
        <tfoot v-if="visible.length">
          <tr>
            <th colspan="4" class="num">Total</th>
            <th class="num">{{ hours(summary.hours) }}</th>
            <th></th>
            <th class="num">{{ money(visible.reduce((sum, entry) => sum + rowAmount(entry), 0)) }}</th>
            <th colspan="5"></th>
          </tr>
        </tfoot>
      </table>
    </div>

    <QbdDialog
      :title="form.id ? 'Edit Time Entry' : 'New Time Entry'"
      icon="time"
      :open="dialogOpen"
      @close="dialogOpen = false"
    >
      <form id="time-entry-form" class="field-grid" @submit.prevent="save">
        <div class="field full">
          <label class="required" for="time-customer">Customer:</label>
          <div class="control">
            <select id="time-customer" v-model="form.customer_id" required>
              <option value="" disabled>Select customer…</option>
              <option v-for="customer in customerOptions" :key="customer.id" :value="customer.id">{{ customer.name }}</option>
            </select>
          </div>
        </div>
        <div class="field full">
          <label for="time-item">Item:</label>
          <div class="control">
            <select id="time-item" v-model="form.item_id">
              <option value="">— No item —</option>
              <option v-for="item in items" :key="item.id" :value="item.id">{{ item.name }}</option>
            </select>
          </div>
        </div>
        <div class="field">
          <label for="time-employee">Employee:</label>
          <div class="control"><input id="time-employee" v-model="form.employee" type="text" /></div>
        </div>
        <div class="field">
          <label class="required" for="time-date">Date:</label>
          <div class="control"><input id="time-date" v-model="form.date" type="date" required /></div>
        </div>
        <div class="field">
          <label class="required" for="time-hours">Hours:</label>
          <div class="control"><input id="time-hours" v-model.number="form.hours" type="number" min="0.01" step="0.01" required /></div>
        </div>
        <div class="field">
          <label for="time-rate">Rate:</label>
          <div class="control"><input id="time-rate" v-model.number="form.rate" type="number" min="0" step="0.01" /></div>
        </div>
        <div class="field">
          <label for="time-billable">Billable:</label>
          <div class="control"><input id="time-billable" v-model="form.billable" type="checkbox" /></div>
        </div>
        <div class="field full">
          <label for="time-description">Description:</label>
          <div class="control"><input id="time-description" v-model="form.description" type="text" /></div>
        </div>
      </form>
      <p v-if="formError && dialogOpen" class="error-bar">{{ formError }}</p>
      <template #footer>
        <button class="btn primary" type="submit" form="time-entry-form" :disabled="busy">Save &amp; Close</button>
        <button class="btn" type="button" @click="dialogOpen = false">Cancel</button>
      </template>
    </QbdDialog>
  </QbdWindow>
</template>
