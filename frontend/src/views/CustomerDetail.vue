<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api'
import NavIcon from '../components/NavIcon.vue'
import QbdWindow from '../components/QbdWindow.vue'
import QbdDialog from '../components/QbdDialog.vue'

const route = useRoute()
const router = useRouter()
const customerId = computed(() => route.params.id)

const customer = ref(null)
const loading = ref(true)
const error = ref('')
const formError = ref('')
const activeTab = ref('overview')
const editOpen = ref(false)
const paymentOpen = ref(false)

const blankContact = () => ({
  name: '', company_name: '', email: '', phone: '', address: '', city: '', state: '', zip: '',
})
const blankPayment = () => ({
  invoice_id: '',
  date: new Date().toISOString().slice(0, 10),
  amount: 0,
  method: 'Cash',
  memo: '',
})
const form = ref(blankContact())
const payment = ref(blankPayment())

const tabs = [
  { id: 'overview', label: 'Overview' },
  { id: 'invoices', label: 'Invoices' },
  { id: 'payments', label: 'Payments' },
  { id: 'transactions', label: 'Transactions' },
]
const methods = ['Cash', 'Check', 'Credit Card', 'Bank Transfer', 'Other']

const invoices = computed(() => (Array.isArray(customer.value?.invoices) ? customer.value.invoices : []))
const payments = computed(() => (Array.isArray(customer.value?.payments) ? customer.value.payments : []))
const transactions = computed(() => (Array.isArray(customer.value?.transactions) ? customer.value.transactions : []))
const invoiceBalance = (invoice) => Number(
  invoice?.balance ?? (Number(invoice?.total ?? 0) - Number(invoice?.amount_paid ?? 0)),
)
const unpaidInvoices = computed(() => invoices.value.filter(
  (invoice) => String(invoice?.status ?? '').toLowerCase() !== 'paid' && invoiceBalance(invoice) > 0,
))
const received = computed(() => payments.value.reduce((sum, row) => sum + Number(row?.amount ?? 0), 0))
const invoiceTotals = computed(() => invoices.value.reduce((acc, row) => ({
  total: acc.total + Number(row?.total ?? 0),
  balance: acc.balance + invoiceBalance(row),
}), { total: 0, balance: 0 }))
const addressLine = computed(() => {
  const source = customer.value || {}
  const cityLine = [source.city, source.state, source.zip].filter((part) => String(part ?? '').trim()).join(' ')
  return [source.address, cityLine].filter((part) => String(part ?? '').trim()).join(', ')
})

const money = (value) => `$${Number(value ?? 0).toFixed(2)}`
const txDate = (row) => row?.date || row?.transaction_date || row?.created_at || '—'
const txType = (row) => row?.type || row?.kind || 'Transaction'
const txDescription = (row) => row?.description || row?.memo || row?.detail || '—'
const txAmount = (row) => row?.amount ?? row?.total ?? 0

async function load() {
  loading.value = true
  error.value = ''
  try {
    customer.value = await api.get(`/customers/${customerId.value}`)
  } catch (e) {
    customer.value = null
    error.value = e.message
  } finally {
    loading.value = false
  }
}

function openEdit() {
  const source = customer.value || {}
  form.value = {
    id: source.id,
    name: source.name ?? '',
    company_name: source.company_name ?? '',
    email: source.email ?? '',
    phone: source.phone ?? '',
    address: source.address ?? '',
    city: source.city ?? '',
    state: source.state ?? '',
    zip: source.zip ?? '',
  }
  formError.value = ''
  editOpen.value = true
}

async function saveEdit() {
  formError.value = ''
  if (!String(form.value.name ?? '').trim()) {
    formError.value = 'Customer name is required.'
    return
  }
  try {
    await api.put(`/customers/${customerId.value}`, {
      name: String(form.value.name).trim(),
      company_name: form.value.company_name ?? '',
      email: form.value.email ?? '',
      phone: form.value.phone ?? '',
      address: form.value.address ?? '',
      city: form.value.city ?? '',
      state: form.value.state ?? '',
      zip: form.value.zip ?? '',
    })
    editOpen.value = false
    await load()
  } catch (e) {
    formError.value = e.message
  }
}

function receivePayment() {
  router.push({ path: '/receive-payments', query: { customer_id: customerId.value } })
}

function openPayment() {
  payment.value = blankPayment()
  const first = unpaidInvoices.value[0]
  if (first) {
    payment.value.invoice_id = first.id
    payment.value.amount = Number(invoiceBalance(first).toFixed(2))
  }
  formError.value = ''
  paymentOpen.value = true
}

function onInvoiceChange() {
  const match = invoices.value.find((invoice) => String(invoice.id) === String(payment.value.invoice_id))
  payment.value.amount = match ? Number(invoiceBalance(match).toFixed(2)) : 0
}

async function savePayment() {
  formError.value = ''
  if (!payment.value.invoice_id) {
    formError.value = 'Select an invoice with an outstanding balance.'
    return
  }
  if (!(Number(payment.value.amount) > 0)) {
    formError.value = 'Enter a payment amount greater than zero.'
    return
  }
  try {
    await api.post('/payments', {
      customer_id: Number(customerId.value),
      invoice_id: Number(payment.value.invoice_id),
      date: payment.value.date,
      amount: Number(payment.value.amount),
      method: payment.value.method,
      memo: payment.value.memo ?? '',
    })
    paymentOpen.value = false
    activeTab.value = 'payments'
    await load()
  } catch (e) {
    formError.value = e.message
  }
}

async function deletePayment(row) {
  if (!row?.id) return
  if (!window.confirm(`Delete payment #${row.id}?`)) return
  error.value = ''
  try {
    await api.del(`/payments/${row.id}`)
    await load()
  } catch (e) {
    error.value = e.message
  }
}

function newInvoice() {
  router.push({ path: '/invoices/new', query: { customer_id: String(customerId.value) } })
}

watch(() => route.params.id, (id) => { if (id) load() })
onMounted(load)
</script>

<template>
  <QbdWindow title="Customer Center" :subtitle="customer ? customer.name : `Customer #${customerId}`" icon="customers">
    <template #toolbar>
      <RouterLink class="btn" to="/customers">← Customers</RouterLink>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" :disabled="!customer" @click="load"><span class="btn-icon">↻</span> Refresh</button>
      <button class="btn" type="button" :disabled="!customer" @click="openEdit">Edit Customer</button>
      <button class="btn primary" type="button" :disabled="!customer" @click="newInvoice"><span class="btn-icon">✚</span> New Invoice</button>
      <button class="btn" type="button" :disabled="!customer" @click="receivePayment">Receive Payment</button>
    </template>

    <p v-if="error" class="error-bar">{{ error }}</p>
    <div v-if="loading" class="notice">Loading customer…</div>
    <div v-else-if="!customer" class="empty-state">
      Customer not found. <RouterLink to="/customers">Back to Customers</RouterLink>
    </div>
    <div v-else class="detail-layout">
      <div class="detail-card">
        <h3><NavIcon name="customers" :size="14" /> Contact Information</h3>
        <div class="detail-row"><span class="label">Customer:</span><span class="value">{{ customer.name || '—' }}</span></div>
        <div class="detail-row"><span class="label">Company:</span><span class="value">{{ customer.company_name || '—' }}</span></div>
        <div class="detail-row"><span class="label">Address:</span><span class="value">{{ addressLine || '—' }}</span></div>
        <div class="detail-row"><span class="label">Phone:</span><span class="value">{{ customer.phone || '—' }}</span></div>
        <div class="detail-row"><span class="label">Email:</span><span class="value">{{ customer.email || '—' }}</span></div>
        <div class="detail-row"><span class="label">Balance:</span><span class="value">{{ money(customer.balance) }}</span></div>
        <div class="detail-actions">
          <button class="btn" type="button" @click="openEdit">Edit Contact</button>
          <button class="btn" type="button" @click="receivePayment">Receive Payment</button>
        </div>
      </div>

      <div class="detail-card">
        <div class="local-tabs">
          <button
            v-for="tab in tabs"
            :key="tab.id"
            type="button"
            class="local-tab"
            :class="{ active: activeTab === tab.id }"
            @click="activeTab = tab.id"
          >{{ tab.label }}</button>
        </div>
        <div class="local-panel">
          <div v-if="activeTab === 'overview'">
            <div class="detail-row"><span class="label">Customer #</span><span class="value">{{ customer.id }}</span></div>
            <div class="detail-row"><span class="label">Customer Since</span><span class="value">{{ customer.created_at || '—' }}</span></div>
            <div class="detail-row"><span class="label">Invoices</span><span class="value">{{ invoices.length }}</span></div>
            <div class="detail-row"><span class="label">Open Invoices</span><span class="value">{{ unpaidInvoices.length }}</span></div>
            <div class="detail-row"><span class="label">Invoice Total</span><span class="value">{{ money(invoiceTotals.total) }}</span></div>
            <div class="detail-row"><span class="label">Payments Received</span><span class="value">{{ money(received) }}</span></div>
            <div class="detail-row"><span class="label">Outstanding Balance</span><span class="value">{{ money(invoiceTotals.balance) }}</span></div>
          </div>

          <div v-else-if="activeTab === 'invoices'">
            <div class="table-wrap">
              <table class="data-table">
                <thead><tr><th class="center">#</th><th>Issue</th><th>Due</th><th>Status</th><th class="num">Total</th><th class="num">Balance</th></tr></thead>
                <tbody>
                  <tr v-for="invoice in invoices" :key="invoice.id">
                    <td class="center">{{ invoice.id }}</td>
                    <td>{{ invoice.issue_date || '—' }}</td>
                    <td>{{ invoice.due_date || '—' }}</td>
                    <td><span class="status" :class="`status--${invoice.status || 'draft'}`">{{ invoice.status || 'draft' }}</span></td>
                    <td class="num">{{ money(invoice.total) }}</td>
                    <td class="num" :class="{ negative: invoiceBalance(invoice) > 0 }">{{ money(invoiceBalance(invoice)) }}</td>
                  </tr>
                  <tr v-if="!invoices.length"><td class="center" colspan="6">No invoices for this customer.</td></tr>
                </tbody>
                <tfoot v-if="invoices.length">
                  <tr><th colspan="4" class="num">Total</th><th class="num">{{ money(invoiceTotals.total) }}</th><th class="num">{{ money(invoiceTotals.balance) }}</th></tr>
                </tfoot>
              </table>
            </div>
          </div>

          <div v-else-if="activeTab === 'payments'">
            <div class="table-wrap">
              <table class="data-table">
                <thead><tr><th class="center">#</th><th>Date</th><th>Method</th><th>Memo</th><th class="num">Amount</th><th class="center">Action</th></tr></thead>
                <tbody>
                  <tr v-for="row in payments" :key="row.id">
                    <td class="center">{{ row.id }}</td>
                    <td>{{ row.date || '—' }}</td>
                    <td>{{ row.method || '—' }}</td>
                    <td>{{ row.memo || '—' }}</td>
                    <td class="num positive">{{ money(row.amount) }}</td>
                    <td class="center"><button class="btn" type="button" :disabled="!row.id" @click="deletePayment(row)">Delete</button></td>
                  </tr>
                  <tr v-if="!payments.length"><td class="center" colspan="6">No payments received yet.</td></tr>
                </tbody>
                <tfoot v-if="payments.length">
                  <tr><th colspan="4" class="num">Total</th><th class="num">{{ money(received) }}</th><th></th></tr>
                </tfoot>
              </table>
            </div>
          </div>

          <div v-else>
            <div class="table-wrap">
              <table class="data-table">
                <thead><tr><th>Date</th><th>Type</th><th>Description</th><th class="num">Amount</th></tr></thead>
                <tbody>
                  <tr v-for="(row, index) in transactions" :key="row.id || `${txDate(row)}-${index}`">
                    <td>{{ txDate(row) }}</td>
                    <td><span class="tag">{{ txType(row) }}</span></td>
                    <td>{{ txDescription(row) }}</td>
                    <td class="num">{{ money(txAmount(row)) }}</td>
                  </tr>
                  <tr v-if="!transactions.length"><td class="center" colspan="4">No transactions for this customer.</td></tr>
                </tbody>
              </table>
            </div>
          </div>
        </div>
      </div>
    </div>
  </QbdWindow>

  <QbdDialog title="Edit Customer" icon="customers" :open="editOpen" @close="editOpen = false">
    <form id="customer-edit-form" class="field-grid" @submit.prevent="saveEdit">
      <div class="field full"><label class="required" for="edit-customer-name">Customer Name:</label><div class="control"><input id="edit-customer-name" v-model="form.name" type="text" required /></div></div>
      <div class="field full"><label for="edit-customer-company">Company:</label><div class="control"><input id="edit-customer-company" v-model="form.company_name" type="text" /></div></div>
      <div class="field"><label for="edit-customer-email">Email:</label><div class="control"><input id="edit-customer-email" v-model="form.email" type="text" /></div></div>
      <div class="field"><label for="edit-customer-phone">Phone:</label><div class="control"><input id="edit-customer-phone" v-model="form.phone" type="text" /></div></div>
      <div class="field full"><label for="edit-customer-address">Address:</label><div class="control"><input id="edit-customer-address" v-model="form.address" type="text" /></div></div>
      <div class="field"><label for="edit-customer-city">City:</label><div class="control"><input id="edit-customer-city" v-model="form.city" type="text" /></div></div>
      <div class="field"><label for="edit-customer-state">State:</label><div class="control"><input id="edit-customer-state" v-model="form.state" type="text" /></div></div>
      <div class="field"><label for="edit-customer-zip">Zip:</label><div class="control"><input id="edit-customer-zip" v-model="form.zip" type="text" /></div></div>
    </form>
    <p v-if="formError && editOpen" class="error-bar">{{ formError }}</p>
    <template #footer>
      <button class="btn primary" type="submit" form="customer-edit-form">Save &amp; Close</button>
      <button class="btn" type="button" @click="editOpen = false">Cancel</button>
    </template>
  </QbdDialog>

  <QbdDialog title="Receive Payment" icon="customers" :open="paymentOpen" @close="paymentOpen = false">
    <form id="payment-form" class="field-grid" @submit.prevent="savePayment">
      <div class="field full">
        <label class="required" for="payment-invoice">Invoice:</label>
        <div class="control">
          <select id="payment-invoice" v-model="payment.invoice_id" required @change="onInvoiceChange">
            <option value="" disabled>Select invoice…</option>
            <option v-for="invoice in unpaidInvoices" :key="invoice.id" :value="invoice.id">
              #{{ invoice.id }} — {{ money(invoiceBalance(invoice)) }} due
            </option>
          </select>
        </div>
      </div>
      <div class="field"><label class="required" for="payment-date">Date:</label><div class="control"><input id="payment-date" v-model="payment.date" type="date" required /></div></div>
      <div class="field"><label class="required" for="payment-amount">Amount:</label><div class="control"><input id="payment-amount" v-model.number="payment.amount" type="number" min="0.01" step="0.01" required /></div></div>
      <div class="field"><label for="payment-method">Method:</label><div class="control"><select id="payment-method" v-model="payment.method"><option v-for="method in methods" :key="method">{{ method }}</option></select></div></div>
      <div class="field"><label for="payment-memo">Memo:</label><div class="control"><input id="payment-memo" v-model="payment.memo" type="text" /></div></div>
    </form>
    <p v-if="!unpaidInvoices.length" class="notice">All invoices are paid. Create a new invoice before receiving a payment.</p>
    <p v-if="formError && paymentOpen" class="error-bar">{{ formError }}</p>
    <template #footer>
      <button class="btn primary" type="submit" form="payment-form" :disabled="!unpaidInvoices.length">Save Payment</button>
      <button class="btn" type="button" @click="paymentOpen = false">Cancel</button>
    </template>
  </QbdDialog>
</template>
