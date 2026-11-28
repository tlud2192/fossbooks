<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { api } from '../api'
import QbdWindow from '../components/QbdWindow.vue'
import QbdDialog from '../components/QbdDialog.vue'
import { downloadCsv } from '../utils/export'

const route = useRoute()
const expenses = ref([])
const vendors = ref([])
const accounts = ref([])
const error = ref('')
const formError = ref('')
const search = ref('')
const selected = ref(null)
const dialogOpen = ref(false)
const editingId = ref(null)
const saving = ref(false)

const PAYMENT_METHODS = ['Cash', 'Check', 'Credit Card', 'Debit Card', 'ACH', 'Other']

const blank = () => ({
  vendor_id: '',
  vendor: '',
  account_id: '',
  expense_date: new Date().toISOString().slice(0, 10),
  amount: 0,
  payment_method: 'Check',
  description: '',
})
const form = ref(blank())

const today = () => new Date().toISOString().slice(0, 10)
const asArray = (value) => (Array.isArray(value) ? value : [])
const toId = (value) => (value === '' || value == null ? null : Number(value))
const money = (value) => `$${Number(value ?? 0).toFixed(2)}`

const vendorNames = computed(() =>
  Object.fromEntries(
    vendors.value.map((vendor) => [String(vendor.id), vendor.name || vendor.company_name || `#${vendor.id}`]),
  ),
)
const accountNames = computed(() =>
  Object.fromEntries(
    accounts.value.map((account) => [String(account.id), account.name || account.code || `#${account.id}`]),
  ),
)

const vendorFor = (expense) => expense.vendor || vendorNames.value[String(expense.vendor_id)] || '—'
const accountFor = (expense) =>
  expense.account_name || accountNames.value[String(expense.account_id)] || '—'

const visible = computed(() => {
  const query = search.value.trim().toLowerCase()
  if (!query) return expenses.value
  return expenses.value.filter((expense) =>
    [
      expense.expense_date,
      vendorFor(expense),
      accountFor(expense),
      expense.description,
      expense.payment_method,
    ].some((value) => String(value ?? '').toLowerCase().includes(query)),
  )
})
const total = computed(() => visible.value.reduce((sum, expense) => sum + Number(expense.amount ?? 0), 0))

async function load() {
  error.value = ''
  const previousId = selected.value?.id
  try {
    const [expenseList, vendorList, accountList] = await Promise.all([
      api.get('/expenses'),
      api.get('/vendors'),
      api.get('/accounts'),
    ])
    expenses.value = asArray(expenseList)
    vendors.value = asArray(vendorList).slice().sort((a, b) => String(a.name || '').localeCompare(String(b.name || '')))
    accounts.value = asArray(accountList).slice().sort((a, b) => String(a.name || '').localeCompare(String(b.name || '')))
    selected.value = expenses.value.find((expense) => String(expense.id) === String(previousId)) || null
  } catch (e) {
    error.value = e.message || 'Could not load expenses.'
  }
}

function openNew() {
  form.value = blank()
  const preset = route.query.vendor_id
  if (preset !== undefined && preset !== null && preset !== '' && vendorNames.value[String(preset)]) {
    form.value.vendor_id = String(preset)
  }
  editingId.value = null
  formError.value = ''
  dialogOpen.value = true
}

function openEdit(expense = selected.value) {
  if (!expense) return
  const matchedVendor = vendors.value.find((vendor) => String(vendor.id) === String(expense.vendor_id))
  const vendorId = matchedVendor ? String(matchedVendor.id) : expense.vendor ? 'other' : ''
  form.value = {
    vendor_id: vendorId,
    vendor: vendorId === 'other' ? String(expense.vendor || '') : '',
    account_id: expense.account_id == null ? '' : String(expense.account_id),
    expense_date: expense.expense_date || today(),
    amount: Number(expense.amount ?? 0),
    payment_method: expense.payment_method || 'Check',
    description: expense.description || '',
  }
  editingId.value = expense.id
  formError.value = ''
  dialogOpen.value = true
}

async function save() {
  if (saving.value) return
  formError.value = ''
  if (!form.value.expense_date) {
    formError.value = 'Choose an expense date.'
    return
  }
  const amount = Number(form.value.amount)
  if (!Number.isFinite(amount) || amount < 0) {
    formError.value = 'Enter a valid amount.'
    return
  }
  if (!form.value.account_id) {
    formError.value = 'Choose an account.'
    return
  }
  if (form.value.vendor_id === 'other' && !String(form.value.vendor || '').trim()) {
    formError.value = 'Enter the vendor name.'
    return
  }

  const vendorId = form.value.vendor_id
  const vendorName =
    vendorId === 'other'
      ? String(form.value.vendor || '').trim()
      : vendorId === ''
        ? ''
        : vendorNames.value[vendorId] || ''
  const account = accounts.value.find((item) => String(item.id) === String(form.value.account_id))
  const editing = expenses.value.find((expense) => String(expense.id) === String(editingId.value))
  const payload = {
    account_id: toId(form.value.account_id),
    account_name: account?.name || '',
    vendor_id: vendorId === 'other' || vendorId === '' ? null : toId(vendorId),
    vendor: vendorName,
    description: String(form.value.description || '').trim(),
    amount,
    expense_date: form.value.expense_date,
    payment_method: String(form.value.payment_method || '').trim(),
  }
  if (editing) payload.created_at = editing.created_at

  saving.value = true
  try {
    if (editingId.value != null) await api.put(`/expenses/${editingId.value}`, payload)
    else await api.post('/expenses', payload)
    dialogOpen.value = false
    await load()
  } catch (e) {
    formError.value = e.message || 'Could not save expense.'
  } finally {
    saving.value = false
  }
}

async function removeSelected() {
  if (!selected.value) return
  const label = vendorFor(selected.value)
  if (!window.confirm(`Delete the expense for ${label}?`)) return
  const id = selected.value.id
  error.value = ''
  try {
    await api.del(`/expenses/${id}`)
    selected.value = null
    await load()
  } catch (e) {
    error.value = e.message || 'Could not delete expense.'
  }
}

function printList() {
  window.print()
}

function exportList() {
  downloadCsv(
    'expenses.csv',
    [
      { label: 'Date', key: 'expense_date' },
      { label: 'Vendor', value: (row) => vendorFor(row) },
      { label: 'Account', value: (row) => accountFor(row) },
      { label: 'Description', key: 'description' },
      { label: 'Payment Method', key: 'payment_method' },
      { label: 'Amount', key: 'amount' },
    ],
    visible.value,
  )
}

onMounted(load)
</script>

<template>
  <QbdWindow title="Expenses" subtitle="Expense List" icon="expenses">
    <template #toolbar>
      <button class="btn primary" type="button" @click="openNew"><span class="btn-icon">✚</span> New Expense</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" :disabled="!selected" @click="openEdit(selected)">Edit</button>
      <button class="btn" type="button" :disabled="!selected" @click="removeSelected">Delete</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" @click="load"><span class="btn-icon">↻</span> Refresh</button>
      <button class="btn" type="button" @click="exportList"><span class="btn-icon">⇩</span> Export CSV</button>
      <button class="btn" type="button" @click="printList"><span class="btn-icon">🖨</span> Print</button>
      <span class="toolbar-search"><label for="expense-search">Search:</label><input id="expense-search" v-model="search" type="text" placeholder="Find expense…" /></span>
    </template>

    <p v-if="error" class="error-bar">{{ error }}</p>
    <div class="table-caption">
      <strong>{{ visible.length }}</strong> expense(s) &nbsp;·&nbsp; Total: <strong>{{ money(total) }}</strong>
      <span v-if="!vendors.length" class="hint"><RouterLink to="/vendors">Create a vendor first.</RouterLink></span>
      <span v-if="!accounts.length" class="hint"><RouterLink to="/accounts">Set up accounts first.</RouterLink></span>
    </div>
    <div class="table-wrap">
      <table class="data-table">
        <thead>
          <tr><th>Date</th><th>Vendor</th><th>Account</th><th>Description</th><th>Payment</th><th class="num">Amount</th></tr>
        </thead>
        <tbody>
          <tr
            v-for="expense in visible"
            :key="expense.id"
            :class="{ selected: selected && String(selected.id) === String(expense.id) }"
            @click="selected = expense"
            @dblclick="openEdit(expense)"
          >
            <td>{{ expense.expense_date || '—' }}</td>
            <td>{{ vendorFor(expense) }}</td>
            <td>{{ accountFor(expense) }}</td>
            <td>{{ expense.description || '—' }}</td>
            <td>{{ expense.payment_method || '—' }}</td>
            <td class="num">{{ money(expense.amount) }}</td>
          </tr>
          <tr v-if="!visible.length"><td class="center" colspan="6">No expenses found.</td></tr>
        </tbody>
        <tfoot v-if="visible.length">
          <tr><th colspan="5" class="num">Total</th><th class="num">{{ money(total) }}</th></tr>
        </tfoot>
      </table>
    </div>
  </QbdWindow>

  <QbdDialog
    :title="editingId != null ? 'Edit Expense' : 'Enter Expense'"
    icon="expenses"
    :open="dialogOpen"
    @close="dialogOpen = false"
  >
    <form id="expense-form" class="field-grid" @submit.prevent="save">
      <div class="field full">
        <label for="expense-vendor">Vendor:</label>
        <div class="control">
          <select id="expense-vendor" v-model="form.vendor_id">
            <option value="">— No vendor —</option>
            <option v-for="vendor in vendors" :key="vendor.id" :value="String(vendor.id)">{{ vendorNames[String(vendor.id)] }}</option>
            <option value="other">Other (enter a name)…</option>
          </select>
        </div>
      </div>
      <div v-if="form.vendor_id === 'other'" class="field full">
        <label class="required" for="expense-vendor-name">Vendor Name:</label>
        <div class="control"><input id="expense-vendor-name" v-model="form.vendor" type="text" :required="form.vendor_id === 'other'" /></div>
      </div>
      <div class="field full">
        <label class="required" for="expense-account">Account:</label>
        <div class="control">
          <select id="expense-account" v-model="form.account_id" required>
            <option value="" disabled>Select account…</option>
            <option v-for="account in accounts" :key="account.id" :value="String(account.id)">
              {{ account.code ? `${account.code} — ` : '' }}{{ account.name || `#${account.id}` }}
            </option>
          </select>
        </div>
      </div>
      <div class="field">
        <label class="required" for="expense-date">Date:</label>
        <div class="control"><input id="expense-date" v-model="form.expense_date" type="date" required /></div>
      </div>
      <div class="field">
        <label class="required" for="expense-amount">Amount:</label>
        <div class="control"><input id="expense-amount" v-model.number="form.amount" type="number" min="0" step="0.01" required /></div>
      </div>
      <div class="field">
        <label for="expense-payment">Payment Method:</label>
        <div class="control">
          <input id="expense-payment" v-model="form.payment_method" type="text" list="expense-payment-methods" />
          <datalist id="expense-payment-methods"><option v-for="method in PAYMENT_METHODS" :key="method" :value="method" /></datalist>
        </div>
      </div>
      <div class="field">
        <label for="expense-memo">Description:</label>
        <div class="control"><input id="expense-memo" v-model="form.description" type="text" /></div>
      </div>
    </form>
    <p v-if="formError" class="error-bar">{{ formError }}</p>
    <template #footer>
      <button class="btn primary" type="submit" form="expense-form" :disabled="saving">Save &amp; Close</button>
      <button class="btn" type="button" @click="dialogOpen = false">Cancel</button>
    </template>
  </QbdDialog>
</template>
