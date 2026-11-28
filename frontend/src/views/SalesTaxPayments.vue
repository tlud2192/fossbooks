<script setup>
import { computed, onMounted, ref } from 'vue'
import { api } from '../api'
import QbdWindow from '../components/QbdWindow.vue'
import QbdDialog from '../components/QbdDialog.vue'
import { downloadCsv } from '../utils/export'

const payments = ref([])
const taxCodes = ref([])
const bankAccounts = ref([])
const error = ref('')
const notice = ref('')
const formError = ref('')
const search = ref('')
const selectedId = ref(null)
const busy = ref(false)
const saving = ref(false)
const dialogOpen = ref(false)

const today = () => new Date().toISOString().slice(0, 10)
const num = (value) => Number(value ?? 0) || 0
const money = (value) => `$${num(value).toFixed(2)}`
const text = (value) => (value === '' || value == null ? '—' : String(value))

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

const taxRate = (code) => {
  const rate = num(first(code ?? {}, ['rate', 'tax_rate']))
  if (rate < 0) return 0
  // TaxCodes.vue stores rates as decimals; also accept percent-style values.
  return rate > 1 && rate <= 100 ? rate / 100 : rate
}

const percentText = (rate) => `${(num(rate) * 100).toFixed(2)}%`

const codeIdOf = (row) => String(first(row ?? {}, ['tax_code_id']) || '')

const taxCodeLabel = (row) => {
  const direct = first(row ?? {}, ['tax_code_name'])
  if (direct !== '') return String(direct)
  const id = codeIdOf(row)
  if (!id) return '—'
  const matched = taxCodes.value.find((code) => String(code.id) === id)
  return matched ? matched.name || `Tax #${id}` : `Tax #${id}`
}

const rateOf = (row) => {
  const direct = first(row ?? {}, ['rate', 'tax_rate'])
  if (direct !== '') return taxRate({ rate: direct })
  const matched = taxCodes.value.find((code) => String(code.id) === codeIdOf(row))
  return taxRate(matched)
}

const dateOf = (row) => first(row ?? {}, ['date', 'txn_date', 'payment_date'])
const amountOf = (row) => num(first(row ?? {}, ['amount', 'payment_amount']))
const methodOf = (row) => first(row ?? {}, ['method', 'payment_method'])
const checkNumberOf = (row) => first(row ?? {}, ['check_number', 'check_no'])
const memoOf = (row) => first(row ?? {}, ['memo', 'note'])
const hasBankTxn = (row) => first(row ?? {}, ['bank_transaction_id', 'bank_txn_id']) !== ''

const visible = computed(() => {
  const query = search.value.trim().toLowerCase()
  if (!query) return payments.value
  return payments.value.filter((row) => [
    dateOf(row), taxCodeLabel(row), percentText(rateOf(row)), amountOf(row),
    methodOf(row), checkNumberOf(row), memoOf(row), hasBankTxn(row) ? 'Yes' : 'No',
  ].some((value) => String(value ?? '').toLowerCase().includes(query)))
})

const selected = computed(() => payments.value.find((row) => row.id === selectedId.value) || null)

const totals = computed(() => ({
  count: visible.value.length,
  amount: visible.value.reduce((sum, row) => sum + amountOf(row), 0),
}))

const bankAccountLabel = (account) =>
  `${account?.name || `Bank Account #${account?.id}`}${account?.current_balance != null ? ` · ${money(account.current_balance)}` : ''}`

function defaultTaxCodeId() {
  const match = taxCodes.value.find((code) => String(code.name ?? '').trim().toLowerCase() === 'sales tax')
  return match ? String(match.id) : ''
}

function blankForm() {
  return {
    tax_code_id: defaultTaxCodeId(),
    date: today(),
    amount: 0,
    method: 'Check',
    check_number: '',
    memo: '',
    write_check: false,
    bank_account_id: '',
  }
}
const form = ref(blankForm())

async function refresh() {
  error.value = ''
  busy.value = true
  try {
    const [paymentList, taxList, bankList] = await Promise.all([
      api.get('/sales-tax-payments'),
      api.get('/tax-codes').catch(() => []),
      api.get('/bank-accounts').catch(() => []),
    ])
    payments.value = asArray(paymentList)
    taxCodes.value = asArray(taxList)
    bankAccounts.value = asArray(bankList)
    if (!payments.value.some((row) => row.id === selectedId.value)) selectedId.value = null
  } catch (e) {
    error.value = e.message || 'Could not load sales tax payments.'
  } finally {
    busy.value = false
  }
}

function openNew() {
  notice.value = ''
  formError.value = ''
  form.value = blankForm()
  dialogOpen.value = true
}

async function save() {
  if (saving.value) return
  formError.value = ''
  if (!form.value.tax_code_id) {
    formError.value = 'Select a tax code before saving.'
    return
  }
  if (!form.value.date) {
    formError.value = 'Choose a payment date.'
    return
  }
  const amount = Number(form.value.amount)
  if (!Number.isFinite(amount) || amount <= 0) {
    formError.value = 'Enter an amount greater than zero.'
    return
  }
  const checkNumber = String(form.value.check_number ?? '').trim()
  if (form.value.write_check && !form.value.bank_account_id) {
    formError.value = 'Select a bank account for the check.'
    return
  }
  if (form.value.write_check && !checkNumber) {
    formError.value = 'Enter a check number for the check.'
    return
  }

  const payload = {
    tax_code_id: Number(form.value.tax_code_id),
    date: form.value.date,
    amount,
    method: String(form.value.method || 'Check').trim() || 'Check',
    check_number: checkNumber,
    memo: String(form.value.memo ?? '').trim(),
    create_check: Boolean(form.value.write_check),
  }
  if (form.value.write_check) payload.bank_account_id = Number(form.value.bank_account_id)

  saving.value = true
  try {
    const result = await api.post('/sales-tax-payments', payload)
    const record = detailOf(result, ['payment', 'sales_tax_payment', 'record', 'data']) || result
    dialogOpen.value = false
    notice.value = `Sales tax payment of ${money(amount)} recorded${record?.id ? ` (payment #${record.id})` : ''}${payload.create_check ? '; check written from the selected bank account' : ''}.`
    await refresh()
  } catch (e) {
    formError.value = e.message || 'Could not record the sales tax payment.'
  } finally {
    saving.value = false
  }
}

async function remove() {
  const row = selected.value
  if (!row?.id || busy.value) return
  if (!window.confirm(`Delete sales tax payment #${row.id}?`)) return
  const index = payments.value.findIndex((entry) => entry.id === row.id)
  const nextId = payments.value[index + 1]?.id ?? payments.value[index - 1]?.id ?? null
  notice.value = ''
  error.value = ''
  busy.value = true
  try {
    await api.del(`/sales-tax-payments/${row.id}`)
    selectedId.value = nextId
    notice.value = 'Sales tax payment deleted.'
    await refresh()
  } catch (e) {
    error.value = e.message || 'Could not delete the sales tax payment.'
  } finally {
    busy.value = false
  }
}

function exportCSV() {
  downloadCsv('sales-tax-payments.csv', [
    { label: 'Date', value: dateOf },
    { label: 'Tax Code', value: taxCodeLabel },
    { label: 'Rate (%)', value: (row) => (num(rateOf(row)) * 100).toFixed(2) },
    { label: 'Amount', value: amountOf },
    { label: 'Method', value: methodOf },
    { label: 'Check #', value: checkNumberOf },
    { label: 'Memo', value: memoOf },
    { label: 'Bank Txn', value: (row) => (hasBankTxn(row) ? 'Yes' : 'No') },
  ], visible.value)
}

onMounted(refresh)
</script>

<template>
  <QbdWindow title="Pay Sales Tax" subtitle="Sales Tax Payments" icon="tax">
    <template #toolbar>
      <button class="btn primary" type="button" :disabled="busy" @click="openNew"><span class="btn-icon">✚</span> New Payment</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" :disabled="busy" @click="refresh"><span class="btn-icon">↻</span> Refresh</button>
      <button class="btn" type="button" @click="exportCSV"><span class="btn-icon">⇩</span> Export</button>
      <button class="btn" type="button" :disabled="!selected || busy" @click="remove"><span class="btn-icon">✕</span> Delete</button>
      <span class="toolbar-search"><label for="sales-tax-payment-search">Search:</label><input id="sales-tax-payment-search" v-model="search" type="text" placeholder="Find payment…" /></span>
    </template>

    <p v-if="error" class="error-bar">{{ error }}</p>
    <p v-if="notice" class="notice">{{ notice }}</p>
    <p class="notice">Record sales tax payments here. When Write check is selected, the check is issued from the bank account and the payment is applied to Sales Tax Payable.</p>
    <div class="table-caption">
      <strong>{{ visible.length }}</strong> payment(s) &nbsp;·&nbsp; Paid: <strong>{{ money(totals.amount) }}</strong>
      <span v-if="!payments.length && !error" class="hint">Use New Payment to record the first sales tax payment.</span>
    </div>
    <div class="table-wrap">
      <table class="data-table">
        <thead>
          <tr>
            <th>Date</th><th>Tax Code</th><th class="num">Rate (%)</th><th class="num">Amount</th>
            <th>Method</th><th>Check #</th><th>Memo</th><th class="center">Bank Txn</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="(row, index) in visible"
            :key="row.id ?? index"
            :class="{ selected: selectedId === row.id, 'row-link': true }"
            @click="selectedId = row.id"
          >
            <td>{{ text(dateOf(row)) }}</td>
            <td class="bold">{{ taxCodeLabel(row) }}</td>
            <td class="num">{{ percentText(rateOf(row)) }}</td>
            <td class="num">{{ money(amountOf(row)) }}</td>
            <td><span class="tag">{{ text(methodOf(row)) }}</span></td>
            <td>{{ text(checkNumberOf(row)) }}</td>
            <td>{{ text(memoOf(row)) }}</td>
            <td class="center"><span class="tag" :class="hasBankTxn(row) ? 'positive' : 'muted'">{{ hasBankTxn(row) ? 'Yes' : 'No' }}</span></td>
          </tr>
          <tr v-if="!visible.length">
            <td class="center" colspan="8">{{ payments.length ? 'No sales tax payments match your search.' : 'No sales tax payments found.' }}</td>
          </tr>
        </tbody>
        <tfoot v-if="visible.length">
          <tr>
            <th colspan="3" class="num">Total ({{ visible.length }} payment(s))</th>
            <th class="num">{{ money(totals.amount) }}</th>
            <th colspan="4"></th>
          </tr>
        </tfoot>
      </table>
    </div>

    <QbdDialog title="Pay Sales Tax" icon="tax" :open="dialogOpen" @close="dialogOpen = false">
      <form id="sales-tax-payment-form" class="field-grid" @submit.prevent="save">
        <div class="field">
          <label class="required" for="tax-payment-code">Tax Code:</label>
          <div class="control">
            <select id="tax-payment-code" v-model="form.tax_code_id" required>
              <option value="" disabled>Select tax code…</option>
              <option v-for="code in taxCodes" :key="code.id" :value="String(code.id)">
                {{ code.name || `Tax #${code.id}` }} ({{ percentText(taxRate(code)) }})
              </option>
            </select>
          </div>
        </div>
        <div class="field">
          <label class="required" for="tax-payment-date">Date:</label>
          <div class="control"><input id="tax-payment-date" v-model="form.date" type="date" required /></div>
        </div>
        <div class="field">
          <label class="required" for="tax-payment-amount">Amount:</label>
          <div class="control"><input id="tax-payment-amount" v-model.number="form.amount" type="number" min="0.01" step="0.01" required /></div>
        </div>
        <div class="field">
          <label for="tax-payment-method">Method:</label>
          <div class="control"><input id="tax-payment-method" v-model="form.method" type="text" /></div>
        </div>
        <div class="field">
          <label for="tax-payment-check">Check #:</label>
          <div class="control"><input id="tax-payment-check" v-model="form.check_number" type="text" /></div>
        </div>
        <div class="field full">
          <label for="tax-payment-memo">Memo:</label>
          <div class="control"><input id="tax-payment-memo" v-model="form.memo" type="text" /></div>
        </div>
        <div class="field">
          <label for="tax-payment-write-check">Write check:</label>
          <div class="control"><input id="tax-payment-write-check" v-model="form.write_check" type="checkbox" /></div>
        </div>
        <div class="field">
          <label for="tax-payment-bank-account">Bank Account:</label>
          <div class="control">
            <select id="tax-payment-bank-account" v-model="form.bank_account_id" :disabled="!form.write_check" :required="form.write_check">
              <option value="" disabled>{{ form.write_check ? 'Select bank account…' : 'Not applicable' }}</option>
              <option v-for="account in bankAccounts" :key="account.id" :value="String(account.id)">{{ bankAccountLabel(account) }}</option>
            </select>
          </div>
        </div>
      </form>
      <p class="hint">When Write check is selected, a check is created from the bank account and charged to Sales Tax Payable.</p>
      <p v-if="formError && dialogOpen" class="error-bar">{{ formError }}</p>
      <template #footer>
        <button class="btn primary" type="submit" form="sales-tax-payment-form" :disabled="saving">Save &amp; Close</button>
        <button class="btn" type="button" :disabled="saving" @click="dialogOpen = false">Cancel</button>
      </template>
    </QbdDialog>
  </QbdWindow>
</template>
