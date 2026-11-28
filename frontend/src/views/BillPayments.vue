<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api'
import QbdWindow from '../components/QbdWindow.vue'
import QbdDialog from '../components/QbdDialog.vue'
import { downloadCsv } from '../utils/export'

const router = useRouter()
const payments = ref([])
const bills = ref([])
const error = ref('')
const notice = ref('')
const search = ref('')
const selectedId = ref(null)
const saving = ref(false)

const paymentOpen = ref(false)
const paymentForm = ref(blankPayment())

const PAYMENT_METHODS = ['Cash', 'Check', 'Credit Card', 'Debit Card', 'ACH', 'Other']

function today() {
  return new Date().toISOString().slice(0, 10)
}

function blankPayment() {
  return {
    vendor_id: '',
    vendor_name: '',
    bill_id: '',
    bill_label: '',
    date: today(),
    amount: 0,
    method: 'Check',
    memo: '',
  }
}

const asArray = (value) => (Array.isArray(value) ? value : [])
const money = (value) => `$${Number(value ?? 0).toFixed(2)}`
const billBalance = (bill) => Number(bill?.balance ?? (Number(bill?.total ?? 0) - Number(bill?.amount_paid ?? 0)))

const billById = computed(() => Object.fromEntries(bills.value.map((bill) => [String(bill.id), bill])))

const vendorFor = (payment) =>
  payment.vendor_name ||
  billById.value[String(payment.bill_id)]?.vendor_name ||
  (payment.vendor_id ? `Vendor #${payment.vendor_id}` : 'Unassigned')

const billFor = (payment) => `#${payment.bill_id ?? '—'}`

const visible = computed(() => {
  const query = search.value.trim().toLowerCase()
  if (!query) return payments.value
  return payments.value.filter((payment) =>
    [payment.id, vendorFor(payment), billFor(payment), payment.date, payment.method, payment.memo, payment.amount]
      .some((value) => String(value ?? '').toLowerCase().includes(query)),
  )
})

const selected = computed(() => payments.value.find((payment) => payment.id === selectedId.value) || null)

const totals = computed(() => ({
  count: visible.value.length,
  amount: visible.value.reduce((sum, payment) => sum + Number(payment.amount ?? 0), 0),
}))

const openBills = computed(() =>
  bills.value
    .filter((bill) => String(bill?.status ?? '').toLowerCase() !== 'paid')
    .slice()
    .sort((a, b) => String(a.due_date || a.bill_date || '').localeCompare(String(b.due_date || b.bill_date || ''))),
)

const openBillTotal = computed(() => openBills.value.reduce((sum, bill) => sum + Math.max(0, billBalance(bill)), 0))

async function load() {
  error.value = ''
  try {
    const [paymentList, billList] = await Promise.all([
      api.get('/bill-payments'),
      api.get('/bills'),
    ])
    payments.value = asArray(paymentList)
    bills.value = asArray(billList)
    if (!payments.value.some((payment) => payment.id === selectedId.value)) selectedId.value = null
  } catch (e) {
    error.value = e.message || 'Could not load bill payments.'
  }
}

function openPayment(bill) {
  if (!bill) return
  notice.value = ''
  paymentForm.value = {
    vendor_id: bill.vendor_id == null ? '' : String(bill.vendor_id),
    vendor_name: bill.vendor_name || (bill.vendor_id ? `Vendor #${bill.vendor_id}` : 'Unassigned'),
    bill_id: bill.id,
    bill_label: `#${bill.id} · ${money(billBalance(bill))} due`,
    date: today(),
    amount: Number(Math.max(0, billBalance(bill)).toFixed(2)),
    method: 'Check',
    memo: '',
  }
  paymentOpen.value = true
}

async function savePayment() {
  if (saving.value) return
  error.value = ''
  if (!paymentForm.value.bill_id) {
    error.value = 'Select a bill to pay.'
    return
  }
  if (!paymentForm.value.date) {
    error.value = 'Choose a payment date.'
    return
  }
  const amount = Number(paymentForm.value.amount)
  if (!Number.isFinite(amount) || amount <= 0) {
    error.value = 'Enter a payment amount greater than zero.'
    return
  }

  saving.value = true
  try {
    const result = await api.post('/bill-payments', {
      vendor_id: paymentForm.value.vendor_id ? Number(paymentForm.value.vendor_id) : null,
      bill_id: Number(paymentForm.value.bill_id),
      date: paymentForm.value.date,
      amount,
      method: String(paymentForm.value.method || '').trim() || 'Check',
      memo: String(paymentForm.value.memo || '').trim(),
    })
    paymentOpen.value = false
    notice.value = `Payment of ${money(amount)} recorded${result?.id ? ` (payment #${result.id})` : ''}.`
    await load()
  } catch (e) {
    error.value = e.message || 'Could not record the payment.'
  } finally {
    saving.value = false
  }
}

async function removeSelected() {
  if (!selected.value) return
  if (!window.confirm(`Delete bill payment #${selected.value.id}?`)) return
  notice.value = ''
  error.value = ''
  try {
    await api.del(`/bill-payments/${selected.value.id}`)
    selectedId.value = null
    await load()
  } catch (e) {
    error.value = e.message || 'Could not delete the payment.'
  }
}

function exportList() {
  downloadCsv('bill-payments.csv', [
    { label: 'Payment #', key: 'id' },
    { label: 'Vendor', value: vendorFor },
    { label: 'Bill #', value: billFor },
    { label: 'Date', key: 'date' },
    { label: 'Method', key: 'method' },
    { label: 'Amount', key: 'amount' },
    { label: 'Memo', key: 'memo' },
  ], visible.value)
}

onMounted(load)
</script>

<template>
  <QbdWindow title="Bill Payments" subtitle="Payment History" icon="bills">
    <template #toolbar>
      <button class="btn" type="button" :disabled="!selected" @click="removeSelected"><span class="btn-icon">✕</span> Delete</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" @click="load"><span class="btn-icon">↻</span> Refresh</button>
      <button class="btn" type="button" @click="exportList"><span class="btn-icon">⇩</span> Export CSV</button>
      <span class="toolbar-sep"></span>
      <button class="btn primary" type="button" @click="router.push('/vendor-credits')"><span class="btn-icon">↩</span> Vendor Credits</button>
      <span class="toolbar-search"><label for="payment-search">Search:</label><input id="payment-search" v-model="search" type="text" placeholder="Find payment…" /></span>
    </template>

    <p v-if="error" class="error-bar">{{ error }}</p>
    <p v-if="notice" class="notice">{{ notice }}</p>
    <div class="table-caption">
      <strong>{{ visible.length }}</strong> payment(s) &nbsp;·&nbsp; Total: <strong>{{ money(totals.amount) }}</strong>
      <span v-if="!payments.length && !error" class="hint">Pay a bill below to record the first payment.</span>
    </div>
    <div class="table-wrap">
      <table class="data-table">
        <thead>
          <tr>
            <th class="center">#</th><th>Vendor</th><th>Bill #</th><th>Date</th><th>Method</th>
            <th class="num">Amount</th><th>Memo</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="payment in visible"
            :key="payment.id"
            :class="{ selected: selectedId === payment.id, 'row-link': true }"
            @click="selectedId = payment.id"
          >
            <td class="center">{{ payment.id }}</td>
            <td class="bold">{{ vendorFor(payment) }}</td>
            <td>{{ billFor(payment) }}</td>
            <td>{{ payment.date || '—' }}</td>
            <td><span class="tag">{{ payment.method || '—' }}</span></td>
            <td class="num">{{ money(payment.amount) }}</td>
            <td>{{ payment.memo || '—' }}</td>
          </tr>
          <tr v-if="!visible.length"><td class="center" colspan="7">No bill payments found.</td></tr>
        </tbody>
        <tfoot v-if="visible.length">
          <tr><th colspan="5" class="num">Total</th><th class="num">{{ money(totals.amount) }}</th><th></th></tr>
        </tfoot>
      </table>
    </div>

    <div class="detail-card" style="margin-top: 10px">
      <h3>Open Bills <span class="spacer"></span><span>{{ openBills.length }} bill(s) · {{ money(openBillTotal) }} due</span></h3>
      <div class="table-wrap">
        <table class="data-table">
          <thead>
            <tr><th class="center">Bill #</th><th>Vendor</th><th>Due</th><th class="num">Balance</th><th class="center">Action</th></tr>
          </thead>
          <tbody>
            <tr v-for="bill in openBills" :key="bill.id">
              <td class="center">{{ bill.id }}</td>
              <td>{{ bill.vendor_name || (bill.vendor_id ? `Vendor #${bill.vendor_id}` : 'Unassigned') }}</td>
              <td>{{ bill.due_date || bill.bill_date || '—' }}</td>
              <td class="num">{{ money(billBalance(bill)) }}</td>
              <td class="center"><button class="btn" type="button" :disabled="saving || billBalance(bill) <= 0" @click="openPayment(bill)">Pay</button></td>
            </tr>
            <tr v-if="!openBills.length"><td class="center" colspan="5">No open bills. All bills are paid.</td></tr>
          </tbody>
        </table>
      </div>
    </div>
  </QbdWindow>

  <QbdDialog title="Enter Bill Payment" icon="bills" :open="paymentOpen" @close="paymentOpen = false">
    <form id="open-bill-payment-form" class="field-grid" @submit.prevent="savePayment">
      <div class="field">
        <label for="open-payment-vendor">Vendor:</label>
        <div class="control"><input id="open-payment-vendor" :value="paymentForm.vendor_name || '—'" type="text" readonly /></div>
      </div>
      <div class="field">
        <label for="open-payment-bill">Bill:</label>
        <div class="control"><input id="open-payment-bill" :value="paymentForm.bill_label || '—'" type="text" readonly /></div>
      </div>
      <div class="field">
        <label class="required" for="open-payment-date">Date:</label>
        <div class="control"><input id="open-payment-date" v-model="paymentForm.date" type="date" required /></div>
      </div>
      <div class="field">
        <label class="required" for="open-payment-amount">Amount:</label>
        <div class="control"><input id="open-payment-amount" v-model.number="paymentForm.amount" type="number" min="0.01" step="0.01" required /></div>
      </div>
      <div class="field">
        <label for="open-payment-method">Method:</label>
        <div class="control">
          <select id="open-payment-method" v-model="paymentForm.method">
            <option v-for="method in PAYMENT_METHODS" :key="method">{{ method }}</option>
          </select>
        </div>
      </div>
      <div class="field">
        <label for="open-payment-memo">Memo:</label>
        <div class="control"><input id="open-payment-memo" v-model="paymentForm.memo" type="text" /></div>
      </div>
    </form>
    <p v-if="error" class="error-bar">{{ error }}</p>
    <template #footer>
      <button class="btn primary" type="submit" form="open-bill-payment-form" :disabled="saving">Save Payment</button>
      <button class="btn" type="button" :disabled="saving" @click="paymentOpen = false">Cancel</button>
    </template>
  </QbdDialog>
</template>
