<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api'
import QbdWindow from '../components/QbdWindow.vue'
import QbdDialog from '../components/QbdDialog.vue'
import { downloadCsv } from '../utils/export'

const route = useRoute()
const router = useRouter()

const bills = ref([])
const vendors = ref([])
const error = ref('')
const notice = ref('')
const search = ref('')
const selectedId = ref(null)
const saving = ref(false)

const paymentOpen = ref(false)
const paymentForm = ref(blankPayment())

const PAYMENT_METHODS = ['Cash', 'Check', 'Credit Card', 'Debit Card', 'ACH', 'Other']
const STATUSES = ['draft', 'open', 'paid', 'overdue']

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
const vendorName = (bill) => bill?.vendor_name || (bill?.vendor_id ? `Vendor #${bill.vendor_id}` : 'Unassigned')
const statusFor = (bill) => (STATUSES.includes(bill?.status) ? bill.status : 'open')
const balanceFor = (bill) => Number(bill?.balance ?? (Number(bill?.total ?? 0) - Number(bill?.amount_paid ?? 0)))

const visible = computed(() => {
  const query = search.value.trim().toLowerCase()
  if (!query) return bills.value
  return bills.value.filter((bill) =>
    [bill.id, vendorName(bill), bill.bill_date, bill.due_date, statusFor(bill), bill.memo, bill.total, bill.amount_paid]
      .some((value) => String(value ?? '').toLowerCase().includes(query)),
  )
})

const selected = computed(() => bills.value.find((bill) => bill.id === selectedId.value) || null)

const totals = computed(() => visible.value.reduce((acc, bill) => ({
  total: acc.total + Number(bill.total ?? 0),
  paid: acc.paid + Number(bill.amount_paid ?? 0),
  balance: acc.balance + balanceFor(bill),
}), { total: 0, paid: 0, balance: 0 }))

const presetVendorId = computed(() => {
  const value = route.query.vendor_id
  return value === undefined || value === null || value === '' ? '' : String(value)
})

const vendorHint = computed(() => {
  if (!presetVendorId.value) return ''
  const matched = vendors.value.find((vendor) => String(vendor.id) === presetVendorId.value)
  return matched?.name || matched?.company_name || `Vendor #${presetVendorId.value}`
})

const newBillTarget = computed(() => ({
  path: '/bills/new',
  query: presetVendorId.value ? { vendor_id: presetVendorId.value } : {},
}))

async function load() {
  error.value = ''
  try {
    const [billList, vendorList] = await Promise.all([api.get('/bills'), api.get('/vendors')])
    bills.value = asArray(billList)
    vendors.value = asArray(vendorList)
    if (!bills.value.some((bill) => bill.id === selectedId.value)) selectedId.value = null
  } catch (e) {
    error.value = e.message || 'Could not load bills.'
  }
}

function newBill() {
  router.push(newBillTarget.value)
}

function editBill(row = selected.value) {
  if (!row?.id) return
  router.push(`/bills/${row.id}/edit`)
}

function openPayment(bill = selected.value) {
  if (!bill) return
  notice.value = ''
  paymentForm.value = {
    vendor_id: bill.vendor_id == null ? '' : String(bill.vendor_id),
    vendor_name: vendorName(bill),
    bill_id: bill.id,
    bill_label: `#${bill.id} · ${money(bill.total)} · ${money(balanceFor(bill))} due`,
    date: today(),
    amount: Number(Math.max(0, balanceFor(bill)).toFixed(2)),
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
    error.value = e.message || 'Could not record the bill payment.'
  } finally {
    saving.value = false
  }
}

async function remove() {
  const row = selected.value
  if (!row) return
  if (!window.confirm(`Delete bill #${row.id}?`)) return
  notice.value = ''
  error.value = ''
  try {
    await api.del(`/bills/${row.id}`)
    selectedId.value = null
    await load()
  } catch (e) {
    error.value = e.message || 'Could not delete the bill.'
  }
}

function exportList() {
  downloadCsv('bills.csv', [
    { label: 'Bill #', key: 'id' },
    { label: 'Vendor', value: vendorName },
    { label: 'Bill Date', key: 'bill_date' },
    { label: 'Due Date', key: 'due_date' },
    { label: 'Status', value: statusFor },
    { label: 'Total', key: 'total' },
    { label: 'Paid', key: 'amount_paid' },
    { label: 'Balance', value: balanceFor },
  ], visible.value)
}

function printList() {
  window.print()
}

onMounted(load)
</script>

<template>
  <QbdWindow title="Bills" subtitle="Enter Bills" icon="bills">
    <template #toolbar>
      <button class="btn primary" type="button" @click="newBill"><span class="btn-icon">✚</span> New Bill</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" :disabled="!selected" @click="editBill(selected)">Edit</button>
      <button class="btn" type="button" :disabled="!selected" @click="openPayment(selected)">Enter Bill Payment</button>
      <button class="btn" type="button" :disabled="!selected" @click="remove"><span class="btn-icon">✕</span> Delete</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" @click="load"><span class="btn-icon">↻</span> Refresh</button>
      <button class="btn" type="button" @click="exportList"><span class="btn-icon">⇩</span> Export CSV</button>
      <button class="btn" type="button" @click="printList"><span class="btn-icon">🖨</span> Print</button>
      <span class="toolbar-search"><label for="bill-search">Search:</label><input id="bill-search" v-model="search" type="text" placeholder="Find bill…" /></span>
    </template>

    <p v-if="error" class="error-bar">{{ error }}</p>
    <p v-if="notice" class="notice">{{ notice }}</p>
    <p v-if="vendorHint" class="notice">
      Vendor preset from link: <strong>{{ vendorHint }}</strong>.
      <RouterLink :to="newBillTarget">Create a bill for this vendor</RouterLink>.
    </p>
    <div class="table-caption">
      <strong>{{ visible.length }}</strong> bill(s) &nbsp;·&nbsp; Total: <strong>{{ money(totals.total) }}</strong>
      &nbsp;·&nbsp; Paid: <strong>{{ money(totals.paid) }}</strong>
      &nbsp;·&nbsp; Balance: <strong>{{ money(totals.balance) }}</strong>
      <span v-if="!bills.length && !error" class="hint">Use New Bill to create the first bill.</span>
    </div>
    <div class="table-wrap">
      <table class="data-table">
        <thead>
          <tr>
            <th class="center">#</th><th>Vendor</th><th>Bill Date</th><th>Due</th><th>Status</th>
            <th class="num">Total</th><th class="num">Paid</th><th class="num">Balance</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="bill in visible"
            :key="bill.id"
            :class="{ selected: selectedId === bill.id, 'row-link': true }"
            @click="selectedId = bill.id"
            @dblclick="editBill(bill)"
          >
            <td class="center">{{ bill.id }}</td>
            <td class="bold">{{ vendorName(bill) }}</td>
            <td>{{ bill.bill_date || '—' }}</td>
            <td>{{ bill.due_date || '—' }}</td>
            <td><span class="tag" :class="`status--${statusFor(bill)}`">{{ statusFor(bill) }}</span></td>
            <td class="num">{{ money(bill.total) }}</td>
            <td class="num">{{ money(bill.amount_paid) }}</td>
            <td class="num" :class="{ negative: balanceFor(bill) > 0 }">{{ money(balanceFor(bill)) }}</td>
          </tr>
          <tr v-if="!visible.length"><td class="center" colspan="8">No bills found.</td></tr>
        </tbody>
        <tfoot v-if="visible.length">
          <tr>
            <th colspan="5" class="num">Total</th>
            <th class="num">{{ money(totals.total) }}</th>
            <th class="num">{{ money(totals.paid) }}</th>
            <th class="num">{{ money(totals.balance) }}</th>
          </tr>
        </tfoot>
      </table>
    </div>
  </QbdWindow>

  <QbdDialog title="Enter Bill Payment" icon="bills" :open="paymentOpen" @close="paymentOpen = false">
    <form id="bill-payment-form" class="field-grid" @submit.prevent="savePayment">
      <div class="field">
        <label for="payment-vendor">Vendor:</label>
        <div class="control"><input id="payment-vendor" :value="paymentForm.vendor_name || '—'" type="text" readonly /></div>
      </div>
      <div class="field">
        <label for="payment-bill">Bill:</label>
        <div class="control"><input id="payment-bill" :value="paymentForm.bill_label || '—'" type="text" readonly /></div>
      </div>
      <div class="field">
        <label class="required" for="payment-date">Date:</label>
        <div class="control"><input id="payment-date" v-model="paymentForm.date" type="date" required /></div>
      </div>
      <div class="field">
        <label class="required" for="payment-amount">Amount:</label>
        <div class="control"><input id="payment-amount" v-model.number="paymentForm.amount" type="number" min="0.01" step="0.01" required /></div>
      </div>
      <div class="field">
        <label for="payment-method">Method:</label>
        <div class="control">
          <select id="payment-method" v-model="paymentForm.method">
            <option v-for="method in PAYMENT_METHODS" :key="method">{{ method }}</option>
          </select>
        </div>
      </div>
      <div class="field">
        <label for="payment-memo">Memo:</label>
        <div class="control"><input id="payment-memo" v-model="paymentForm.memo" type="text" /></div>
      </div>
    </form>
    <p v-if="error" class="error-bar">{{ error }}</p>
    <template #footer>
      <button class="btn primary" type="submit" form="bill-payment-form" :disabled="saving">Save Payment</button>
      <button class="btn" type="button" :disabled="saving" @click="paymentOpen = false">Cancel</button>
    </template>
  </QbdDialog>
</template>
