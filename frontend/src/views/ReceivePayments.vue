<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { api } from '../api'
import QbdWindow from '../components/QbdWindow.vue'
import QbdDialog from '../components/QbdDialog.vue'
import NavIcon from '../components/NavIcon.vue'
import { downloadCsv } from '../utils/export'

const route = useRoute()

const payments = ref([])
const customers = ref([])
const invoices = ref([])
const error = ref('')
const notice = ref('')
const search = ref('')
const selectedId = ref(null)
const busy = ref(false)
const saving = ref(false)
const loading = ref(true)

const formOpen = ref(false)
const viewOpen = ref(false)
const viewRecord = ref(null)
const formError = ref('')
const presetCustomerId = ref('')
const presetInvoiceId = ref('')

const num = (value) => Number(value ?? 0) || 0
const round = (value) => Math.round(num(value) * 100) / 100
const money = (value) => `$${num(value).toFixed(2)}`
const text = (value) => (value === '' || value == null ? '—' : String(value))
const today = () => new Date().toISOString().slice(0, 10)
const idValue = (value) => (value !== '' && Number.isFinite(Number(value)) ? Number(value) : value)

const asArray = (value) => {
  if (Array.isArray(value)) return value
  if (!value || typeof value !== 'object') return []
  for (const key of ['rows', 'items', 'records', 'results', 'data']) {
    if (Array.isArray(value[key])) return value[key]
  }
  return []
}

const detailOf = (value, keys) => {
  if (!value || typeof value !== 'object' || Array.isArray(value)) return null
  for (const key of keys) {
    const candidate = value[key]
    if (candidate && typeof candidate === 'object' && !Array.isArray(candidate)) return candidate
  }
  if (value.data && typeof value.data === 'object' && !Array.isArray(value.data)) {
    return detailOf(value.data, keys)
  }
  return value
}

const first = (row, keys) => {
  for (const key of keys) {
    const value = row?.[key]
    if (value !== undefined && value !== null && value !== '') return value
  }
  return ''
}

const applicationsOf = (row) => asArray(first(row ?? {}, ['applications', 'applied_to', 'payment_applications']))
const dateOf = (row) => first(row ?? {}, ['txn_date', 'date', 'payment_date', 'transaction_date'])
const methodOf = (row) => first(row ?? {}, ['method', 'payment_method'])
const amountOf = (row) => num(first(row ?? {}, ['amount', 'total']))
const customerIdOf = (row) => first(row ?? {}, ['customer_id'])
const voidedOf = (row) => row?.voided === true
  || ['void', 'voided', 'cancelled', 'canceled'].includes(String(first(row ?? {}, ['status'])).toLowerCase())

const numberOf = (row) => {
  const value = first(row ?? {}, ['number', 'payment_number', 'doc_number'])
  return value === '' ? `#${row?.id ?? '—'}` : String(value)
}

const customerLabel = (row) => {
  const direct = first(row ?? {}, ['customer_name', 'customer_display_name'])
  if (direct !== '') return String(direct)
  const nested = row?.customer
  if (nested && typeof nested === 'object') {
    return String(nested.name || nested.company_name || nested.display_name || `Customer #${nested.id}`)
  }
  const id = customerIdOf(row)
  if (id === '') return 'Unassigned'
  const matched = customers.value.find((customer) => String(customer.id) === String(id))
  return matched?.name || matched?.company_name || `Customer #${id}`
}

const invoiceNumber = (invoice) => {
  const value = first(invoice ?? {}, ['number', 'invoice_number', 'doc_number'])
  return value === '' ? `#${invoice?.id ?? '—'}` : String(value)
}
const invoiceDate = (invoice) => first(invoice ?? {}, ['issue_date', 'txn_date', 'date', 'invoice_date'])
const invoiceDueDate = (invoice) => first(invoice ?? {}, ['due_date'])
const invoiceTotal = (invoice) => num(first(invoice ?? {}, ['total', 'amount']))
const invoicePaid = (invoice) => num(first(invoice ?? {}, ['amount_paid', 'applied_amount', 'paid_amount']))
const invoiceBalance = (invoice) => {
  const direct = first(invoice ?? {}, ['balance', 'amount_due', 'remaining'])
  return round(direct === '' ? Math.max(0, invoiceTotal(invoice) - invoicePaid(invoice)) : num(direct))
}
const invoiceStatus = (invoice) => String(first(invoice ?? {}, ['status']) || 'open').toLowerCase()
const isOpenInvoice = (invoice) => !['draft', 'paid'].includes(invoiceStatus(invoice)) && invoiceBalance(invoice) > 0

const applicationInvoice = (application) => invoices.value.find(
  (invoice) => String(invoice.id) === String(first(application ?? {}, ['invoice_id'])),
) || null
const applicationNumber = (application) => {
  const matched = applicationInvoice(application)
  if (matched) return invoiceNumber(matched)
  const value = first(application ?? {}, ['invoice_number', 'number'])
  return value === '' ? `#${first(application ?? {}, ['invoice_id']) || '—'}` : String(value)
}
const applicationDate = (application) => {
  const value = first(application ?? {}, ['applied_date', 'txn_date', 'date', 'created_at'])
  if (value !== '') return value
  const matched = applicationInvoice(application)
  return matched ? invoiceDate(matched) : ''
}
const applicationAmount = (application) => num(first(application ?? {}, ['amount', 'applied_amount']))

function blankForm() {
  return {
    id: null,
    customer_id: presetCustomerId.value ? String(presetCustomerId.value) : '',
    txn_date: today(),
    amount: 0,
    method: 'Cash',
    memo: '',
    voided: false,
    allocations: {},
    existingApplications: [],
  }
}
const form = ref(blankForm())

const editing = computed(() => Boolean(form.value.id))
const selected = computed(() => payments.value.find((row) => row.id === selectedId.value) || null)

const visible = computed(() => {
  const query = search.value.trim().toLowerCase()
  if (!query) return payments.value
  return payments.value.filter((row) => [
    numberOf(row), dateOf(row), customerLabel(row), methodOf(row), amountOf(row),
    applicationsOf(row).length, first(row ?? {}, ['memo']), voidedOf(row) ? 'voided' : 'active',
  ].some((value) => String(value ?? '').toLowerCase().includes(query)))
})

const totals = computed(() => ({
  count: visible.value.length,
  amount: round(visible.value.reduce((sum, row) => sum + amountOf(row), 0)),
}))

const customerOptions = computed(() => {
  const options = [...customers.value]
  const current = String(form.value.customer_id || '')
  if (current && !options.some((row) => String(row.id) === current)) {
    options.push({ id: current, name: `Customer #${current}` })
  }
  return options
})

// Open invoices for the selected customer. Invoices already applied to an edited
// payment stay visible even if their status has since changed, so saving an edit
// does not silently drop an old application.
const gridInvoices = computed(() => {
  const customer = String(form.value.customer_id || '')
  if (!customer) return []
  const rows = invoices.value.filter(
    (invoice) => String(invoice?.customer_id ?? '') === customer && isOpenInvoice(invoice),
  )
  const existing = Array.isArray(form.value.existingApplications) ? form.value.existingApplications : []
  for (const application of existing) {
    const id = String(first(application ?? {}, ['invoice_id']) || '')
    if (!id || rows.some((invoice) => String(invoice.id) === id)) continue
    const known = invoices.value.find((invoice) => String(invoice.id) === id)
    if (known && String(known.customer_id ?? '') !== customer) continue
    const applied = applicationAmount(application)
    rows.push(known ? { ...known } : {
      id,
      number: '',
      invoice_number: '',
      issue_date: first(application ?? {}, ['invoice_date', 'txn_date']),
      due_date: '',
      total: applied,
      balance: applied,
      status: 'applied',
    })
  }
  return rows.sort((a, b) => String(invoiceDate(a) || '').localeCompare(String(invoiceDate(b) || '')))
})

const allocationOf = (invoice) => round(form.value.allocations[String(invoice?.id)] ?? 0)
const isApplied = (invoice) => allocationOf(invoice) > 0
const allocationTotal = computed(() => round(Object.values(form.value.allocations || {}).reduce(
  (sum, value) => sum + num(value), 0,
)))
const amountDifference = computed(() => round(num(form.value.amount) - allocationTotal.value))

function syncAmount() {
  form.value.amount = allocationTotal.value
}

function setAllocation(invoice, value) {
  const id = String(invoice?.id ?? '')
  if (!id) return
  const balance = round(invoiceBalance(invoice))
  form.value.allocations[id] = Math.min(Math.max(round(value), 0), Math.max(balance, 0))
  syncAmount()
}

function toggleInvoice(invoice, checked) {
  const id = String(invoice?.id ?? '')
  if (!id) return
  form.value.allocations[id] = checked ? round(invoiceBalance(invoice)) : 0
  syncAmount()
}

function applyDefaults() {
  form.value.allocations = {}
  const preferred = presetInvoiceId.value
    ? gridInvoices.value.find((invoice) => String(invoice.id) === String(presetInvoiceId.value))
    : null
  const target = preferred || gridInvoices.value[0]
  if (target) form.value.allocations[String(target.id)] = round(invoiceBalance(target))
  syncAmount()
}

function onCustomerChange() {
  form.value.existingApplications = []
  applyDefaults()
}

function setAmountToApplied() {
  syncAmount()
}

async function refresh() {
  error.value = ''
  busy.value = true
  loading.value = true
  try {
    const [paymentList, customerList, invoiceList] = await Promise.all([
      api.get('/customer-payments'),
      api.get('/customers').catch(() => []),
      api.get('/invoices').catch(() => []),
    ])
    payments.value = asArray(paymentList)
    customers.value = asArray(customerList)
    invoices.value = asArray(invoiceList)
    if (!payments.value.some((row) => row.id === selectedId.value)) selectedId.value = null
  } catch (e) {
    payments.value = []
    error.value = e.message || 'Could not load receive payments.'
  } finally {
    busy.value = false
    loading.value = false
  }
}

async function fetchDetail(row) {
  try {
    const result = await api.get(`/customer-payments/${row.id}`)
    return detailOf(result, ['payment', 'customer_payment', 'record', 'data']) || row
  } catch (e) {
    error.value = e.message || 'Could not load the payment details.'
    return row
  }
}

function openNew() {
  notice.value = ''
  formError.value = ''
  form.value = blankForm()
  applyDefaults()
  formOpen.value = true
}

async function openEdit(row = selected.value) {
  if (!row?.id || busy.value) return
  notice.value = ''
  formError.value = ''
  const record = await fetchDetail(row)
  const applications = applicationsOf(record).length ? applicationsOf(record) : applicationsOf(row)
  const customer = first(record, ['customer_id']) || customerIdOf(row) || presetCustomerId.value
  const method = first(record, ['method', 'payment_method']) || methodOf(row)
  form.value = {
    id: record.id ?? row.id,
    customer_id: String(customer || ''),
    txn_date: String(dateOf(record) || dateOf(row) || today()),
    amount: round(amountOf(record) || amountOf(row)),
    method: method === '' ? 'Cash' : String(method),
    memo: String(first(record, ['memo']) || first(row, ['memo']) || ''),
    voided: voidedOf(record) || voidedOf(row),
    allocations: {},
    existingApplications: applications,
  }
  for (const application of applications) {
    const id = String(first(application ?? {}, ['invoice_id']) || '')
    if (id) form.value.allocations[id] = applicationAmount(application)
  }
  formOpen.value = true
}

async function openView(row = selected.value) {
  if (!row?.id || busy.value) return
  notice.value = ''
  viewRecord.value = await fetchDetail(row)
  viewOpen.value = true
}

function payloadApplications() {
  return Object.entries(form.value.allocations || {})
    .map(([invoiceId, value]) => ({ invoice_id: idValue(invoiceId), amount: round(value) }))
    .filter((application) => application.amount > 0)
}

async function savePayment() {
  if (saving.value) return
  formError.value = ''
  if (form.value.voided) {
    formError.value = 'Voided payments cannot be edited.'
    return
  }
  if (!form.value.customer_id) {
    formError.value = 'Select a customer before saving.'
    return
  }
  if (!form.value.txn_date) {
    formError.value = 'Choose a payment date.'
    return
  }
  const amount = round(form.value.amount)
  if (amount <= 0) {
    formError.value = 'Enter a payment amount greater than zero.'
    return
  }
  const applications = payloadApplications()
  if (!applications.length) {
    formError.value = 'Apply this payment to at least one invoice.'
    return
  }
  if (Math.abs(amountDifference.value) > 0.005) {
    formError.value = `Payment amount (${money(amount)}) does not match the applied total (${money(allocationTotal.value)}); difference ${money(Math.abs(amountDifference.value))}.`
    return
  }
  const overApplied = gridInvoices.value.find(
    (invoice) => allocationOf(invoice) > round(invoiceBalance(invoice)) + 0.005,
  )
  if (overApplied) {
    formError.value = `Applied amount for invoice ${invoiceNumber(overApplied)} exceeds its outstanding balance.`
    return
  }

  const payload = {
    customer_id: idValue(form.value.customer_id),
    txn_date: form.value.txn_date,
    amount,
    method: String(form.value.method || '').trim() || 'Cash',
    memo: String(form.value.memo || '').trim(),
    applications,
  }

  saving.value = true
  try {
    const result = editing.value
      ? await api.put(`/customer-payments/${form.value.id}`, payload)
      : await api.post('/customer-payments', payload)
    const saved = detailOf(result, ['payment', 'customer_payment', 'record', 'data'])
    formOpen.value = false
    notice.value = `Payment ${numberOf(saved || { id: form.value.id, ...payload })} saved.`
    await refresh()
  } catch (e) {
    formError.value = e.message || 'Could not save the payment.'
  } finally {
    saving.value = false
  }
}

async function voidSelected() {
  const row = selected.value
  if (!row?.id || voidedOf(row) || busy.value) return
  if (!window.confirm(`Void payment ${numberOf(row)}?`)) return
  error.value = ''
  notice.value = ''
  busy.value = true
  try {
    await api.post(`/customer-payments/${row.id}/void`)
    notice.value = `Payment ${numberOf(row)} voided.`
    await refresh()
  } catch (e) {
    error.value = e.message || 'Could not void the payment.'
  } finally {
    busy.value = false
  }
}

async function removeSelected() {
  const row = selected.value
  if (!row?.id || busy.value) return
  if (!window.confirm(`Delete payment ${numberOf(row)}?`)) return
  error.value = ''
  notice.value = ''
  busy.value = true
  try {
    await api.del(`/customer-payments/${row.id}`)
    selectedId.value = null
    notice.value = `Payment ${numberOf(row)} deleted.`
    await refresh()
  } catch (e) {
    error.value = e.message || 'Could not delete the payment.'
  } finally {
    busy.value = false
  }
}

function exportCSV() {
  downloadCsv('receive-payments.csv', [
    { label: 'Date', value: dateOf },
    { label: 'Payment #', value: numberOf },
    { label: 'Customer', value: customerLabel },
    { label: 'Method', value: methodOf },
    { label: 'Amount', value: amountOf },
    { label: 'Applied To (# invoices)', value: (row) => applicationsOf(row).length },
    { label: 'Memo', value: (row) => first(row ?? {}, ['memo']) },
    { label: 'Status', value: (row) => (voidedOf(row) ? 'Voided' : 'Active') },
  ], visible.value)
}

function applyQueryPreset() {
  const read = (key) => {
    const value = route.query[key]
    if (typeof value === 'string') return value
    return Array.isArray(value) && value.length ? String(value[0]) : ''
  }
  presetCustomerId.value = read('customer_id')
  presetInvoiceId.value = read('invoice_id')
  if (!presetCustomerId.value && presetInvoiceId.value) {
    const matched = invoices.value.find((invoice) => String(invoice.id) === presetInvoiceId.value)
    if (matched) presetCustomerId.value = String(customerIdOf(matched) || '')
  }
  if (presetCustomerId.value || presetInvoiceId.value) openNew()
}

watch(
  () => `${route.query.customer_id ?? ''}|${route.query.invoice_id ?? ''}`,
  () => applyQueryPreset(),
)
onMounted(async () => {
  await refresh()
  applyQueryPreset()
})
</script>

<template>
  <QbdWindow title="Receive Payments" subtitle="Payment History" icon="customers">
    <template #toolbar>
      <button class="btn primary" type="button" :disabled="busy || saving" @click="openNew"><span class="btn-icon">✚</span> New Payment</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" :disabled="!selected || busy || saving" @click="openEdit(selected)">Edit</button>
      <button class="btn" type="button" :disabled="!selected || busy" @click="openView(selected)">View</button>
      <button class="btn" type="button" :disabled="!selected || busy || voidedOf(selected)" @click="voidSelected">Void</button>
      <button class="btn" type="button" :disabled="!selected || busy" @click="removeSelected"><span class="btn-icon">✕</span> Delete</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" :disabled="busy" @click="refresh"><span class="btn-icon">↻</span> Refresh</button>
      <button class="btn" type="button" @click="exportCSV"><span class="btn-icon">⇩</span> Export CSV</button>
      <span class="toolbar-search"><label for="receive-payment-search">Search:</label><input id="receive-payment-search" v-model="search" type="text" placeholder="Find payment…" /></span>
    </template>

    <p v-if="error" class="error-bar">{{ error }}</p>
    <p v-if="notice" class="notice">{{ notice }}</p>
    <p v-if="loading" class="hint">Loading payments…</p>
    <div class="table-caption">
      <strong>{{ visible.length }}</strong> payment(s) &nbsp;·&nbsp; Total: <strong>{{ money(totals.amount) }}</strong>
      <span v-if="!payments.length && !loading && !error" class="hint">Use New Payment to record the first payment.</span>
    </div>
    <div class="table-wrap">
      <table class="data-table">
        <thead>
          <tr>
            <th>Date</th><th>Payment #</th><th>Customer</th><th>Method</th>
            <th class="num">Amount</th><th class="center">Applied To (# invoices)</th><th>Memo</th><th class="center">Status</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="row in visible"
            :key="row.id"
            :class="{ selected: selectedId === row.id, 'row-link': true }"
            @click="selectedId = row.id"
            @dblclick="openView(row)"
          >
            <td>{{ text(dateOf(row)) }}</td>
            <td class="bold">{{ numberOf(row) }}</td>
            <td>{{ customerLabel(row) }}</td>
            <td><span class="tag">{{ text(methodOf(row)) }}</span></td>
            <td class="num">{{ money(amountOf(row)) }}</td>
            <td class="center">{{ applicationsOf(row).length }}</td>
            <td>{{ text(first(row, ['memo'])) }}</td>
            <td class="center">
              <span class="status" :class="voidedOf(row) ? 'status--overdue' : 'status--active'">{{ voidedOf(row) ? 'Voided' : 'Active' }}</span>
            </td>
          </tr>
          <tr v-if="!visible.length">
            <td class="center" colspan="8">{{ payments.length ? 'No payments match your search.' : 'No payments found.' }}</td>
          </tr>
        </tbody>
        <tfoot v-if="visible.length">
          <tr>
            <th colspan="4" class="num">Total ({{ totals.count }} payment(s))</th>
            <th class="num">{{ money(totals.amount) }}</th>
            <th colspan="3"></th>
          </tr>
        </tfoot>
      </table>
    </div>

    <QbdDialog
      :title="editing ? 'Edit Receive Payment' : 'New Receive Payment'"
      icon="customers"
      :open="formOpen"
      wide
      @close="formOpen = false"
    >
      <form id="receive-payment-form" class="field-grid" @submit.prevent="savePayment">
        <div class="field full">
          <label class="required" for="rp-customer">Customer:</label>
          <div class="control">
            <select id="rp-customer" v-model="form.customer_id" required :disabled="saving || form.voided" @change="onCustomerChange">
              <option value="" disabled>Select customer…</option>
              <option v-for="customer in customerOptions" :key="customer.id" :value="String(customer.id)">
                {{ customer.name || customer.company_name || `Customer #${customer.id}` }}
              </option>
            </select>
          </div>
        </div>
        <div class="field">
          <label class="required" for="rp-date">Date:</label>
          <div class="control"><input id="rp-date" v-model="form.txn_date" type="date" required :disabled="saving || form.voided" /></div>
        </div>
        <div class="field">
          <label class="required" for="rp-amount">Amount:</label>
          <div class="control">
            <input id="rp-amount" v-model.number="form.amount" type="number" min="0.01" step="0.01" required :disabled="saving || form.voided" />
          </div>
        </div>
        <div class="field">
          <label for="rp-method">Method:</label>
          <div class="control"><input id="rp-method" v-model="form.method" type="text" list="rp-methods" :disabled="saving || form.voided" /></div>
          <datalist id="rp-methods">
            <option v-for="method in ['Cash', 'Check', 'Credit Card', 'Debit Card', 'ACH', 'Bank Transfer', 'Other']" :key="method" :value="method"></option>
          </datalist>
        </div>
        <div class="field full">
          <label for="rp-memo">Memo:</label>
          <div class="control"><input id="rp-memo" v-model="form.memo" type="text" :disabled="saving || form.voided" /></div>
        </div>
      </form>

      <p v-if="form.voided && formOpen" class="notice">This payment is voided and cannot be edited. View or delete it instead.</p>

      <div class="table-caption">
        <strong>Apply to Invoices</strong>
        <span class="spacer"></span>
        {{ gridInvoices.length }} open invoice(s) &nbsp;·&nbsp; Applied: <strong>{{ money(allocationTotal) }}</strong>
      </div>
      <div class="table-wrap">
        <table class="data-table">
          <thead>
            <tr>
              <th>Invoice #</th><th>Date</th><th>Due</th><th class="num">Total</th>
              <th class="num">Balance</th><th class="center">Apply</th><th class="num">Amount to Apply</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="invoice in gridInvoices" :key="invoice.id">
              <td class="bold">{{ invoiceNumber(invoice) }}</td>
              <td>{{ text(invoiceDate(invoice)) }}</td>
              <td>{{ text(invoiceDueDate(invoice)) }}</td>
              <td class="num">{{ money(invoiceTotal(invoice)) }}</td>
              <td class="num">{{ money(invoiceBalance(invoice)) }}</td>
              <td class="center">
                <input
                  type="checkbox"
                  :checked="isApplied(invoice)"
                  :aria-label="`Apply invoice ${invoiceNumber(invoice)}`"
                  :disabled="saving || form.voided"
                  @change="toggleInvoice(invoice, $event.target.checked)"
                />
              </td>
              <td class="num">
                <input
                  type="number"
                  min="0"
                  :max="round(invoiceBalance(invoice))"
                  step="0.01"
                  :value="allocationOf(invoice)"
                  :disabled="!isApplied(invoice) || saving || form.voided"
                  :aria-label="`Amount to apply to invoice ${invoiceNumber(invoice)}`"
                  @input="setAllocation(invoice, $event.target.value)"
                />
              </td>
            </tr>
            <tr v-if="!gridInvoices.length">
              <td class="center" colspan="7">No open invoices for this customer.</td>
            </tr>
          </tbody>
          <tfoot v-if="gridInvoices.length">
            <tr><th colspan="6" class="num">Total applied</th><th class="num">{{ money(allocationTotal) }}</th></tr>
          </tfoot>
        </table>
      </div>

      <p class="notice">Credit memos can be applied from the Credit Memos screen; they are not applied here.</p>
      <p v-if="Math.abs(amountDifference) > 0.005" class="error-bar">
        Applied total {{ money(allocationTotal) }} differs from the payment amount by {{ money(Math.abs(amountDifference)) }}. Adjust the amount or allocations before saving.
      </p>
      <p v-else class="hint">Payment amount matches the applied total ({{ money(allocationTotal) }}).</p>
      <p v-if="formError && formOpen" class="error-bar">{{ formError }}</p>
      <template #footer>
        <button class="btn primary" type="submit" form="receive-payment-form" :disabled="saving || form.voided">Save &amp; Close</button>
        <button class="btn" type="button" :disabled="saving || form.voided" @click="setAmountToApplied">Set Amount to Applied</button>
        <button class="btn" type="button" :disabled="saving" @click="formOpen = false">Cancel</button>
      </template>
    </QbdDialog>

    <QbdDialog title="Receive Payment Detail" icon="customers" :open="viewOpen" wide @close="viewOpen = false">
      <section v-if="viewRecord" class="detail-card">
        <h3><NavIcon name="customers" :size="14" /> Payment {{ numberOf(viewRecord) }}</h3>
        <div class="detail-row"><span class="label">Date</span><span class="value">{{ text(dateOf(viewRecord)) }}</span></div>
        <div class="detail-row"><span class="label">Customer</span><span class="value">{{ customerLabel(viewRecord) }}</span></div>
        <div class="detail-row"><span class="label">Method</span><span class="value">{{ text(methodOf(viewRecord)) }}</span></div>
        <div class="detail-row"><span class="label">Amount</span><span class="value">{{ money(amountOf(viewRecord)) }}</span></div>
        <div class="detail-row"><span class="label">Memo</span><span class="value">{{ text(first(viewRecord, ['memo'])) }}</span></div>
        <div class="detail-row">
          <span class="label">Status</span>
          <span class="value"><span class="status" :class="voidedOf(viewRecord) ? 'status--overdue' : 'status--active'">{{ voidedOf(viewRecord) ? 'Voided' : 'Active' }}</span></span>
        </div>
        <div class="table-caption"><strong>Applications</strong></div>
        <div class="table-wrap">
          <table class="report-table">
            <thead><tr><th>Invoice #</th><th>Date</th><th class="num">Amount</th></tr></thead>
            <tbody>
              <tr v-for="(application, index) in applicationsOf(viewRecord)" :key="index">
                <td>{{ applicationNumber(application) }}</td>
                <td>{{ text(applicationDate(application)) }}</td>
                <td class="num">{{ money(applicationAmount(application)) }}</td>
              </tr>
              <tr v-if="!applicationsOf(viewRecord).length"><td class="center" colspan="3">No applications recorded.</td></tr>
            </tbody>
            <tfoot v-if="applicationsOf(viewRecord).length" class="total">
              <tr><td colspan="2" class="num">Total applied</td><td class="num">{{ money(applicationsOf(viewRecord).reduce((sum, app) => sum + applicationAmount(app), 0)) }}</td></tr>
            </tfoot>
          </table>
        </div>
      </section>
      <p v-else class="notice">Select a payment to view its details.</p>
      <template #footer>
        <button class="btn" type="button" @click="viewOpen = false">Close</button>
      </template>
    </QbdDialog>
  </QbdWindow>
</template>
