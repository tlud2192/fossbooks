<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { api } from '../api'
import QbdWindow from '../components/QbdWindow.vue'
import QbdDialog from '../components/QbdDialog.vue'
import NavIcon from '../components/NavIcon.vue'
import { downloadCsv } from '../utils/export'

const credits = ref([])
const vendors = ref([])
const bills = ref([])
const items = ref([])
const taxCodes = ref([])
const accounts = ref([])
const error = ref('')
const notice = ref('')
const search = ref('')
const selectedId = ref(null)
const busy = ref(false)
const saving = ref(false)
const loading = ref(true)

const dialogOpen = ref(false)
const viewOpen = ref(false)
const viewRecord = ref(null)
const formError = ref('')

const applyOpen = ref(false)
const applyTarget = ref(null)
const applyError = ref('')
const applyBusy = ref(false)

const today = () => new Date().toISOString().slice(0, 10)
const round = (value) => Math.round((Number(value) || 0) * 100) / 100
const num = (value) => Number(value ?? 0) || 0
const money = (value) => `$${num(value).toFixed(2)}`
const text = (value) => (value === '' || value == null ? '—' : String(value))

const newLine = () => ({
  id: null,
  item_id: '',
  description: '',
  quantity: 1,
  rate: 0,
  amount: 0,
  expense_account_id: '',
})

function blankForm() {
  return {
    id: null,
    vendor_id: '',
    txn_date: today(),
    number: '',
    memo: '',
    tax_code_id: '',
    lines: [newLine()],
  }
}

const blankApply = () => ({ bill_id: '', amount: 0 })

const form = ref(blankForm())
const applyForm = ref(blankApply())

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

const linesOf = (row) => asArray(first(row ?? {}, ['items', 'lines', 'line_items', 'credit_items']))
const applicationsOf = (row) => asArray(first(row ?? {}, ['applications', 'applied_to', 'credit_applications', 'bill_applications']))
const numberOf = (row) => first(row ?? {}, ['number', 'credit_number', 'credit_no', 'doc_number'])
const dateOf = (row) => first(row ?? {}, ['txn_date', 'date', 'credit_date', 'transaction_date'])
const vendorIdOf = (row) => first(row ?? {}, ['vendor_id'])

const vendorLabel = (row) => {
  const direct = first(row ?? {}, ['vendor_name', 'vendor_display_name'])
  if (direct !== '') return String(direct)
  const nested = row?.vendor
  if (nested && typeof nested === 'object') {
    return String(nested.name || nested.company_name || nested.display_name || `Vendor #${nested.id}`)
  }
  const id = vendorIdOf(row)
  if (id === '') return 'Unassigned'
  const matched = vendors.value.find((vendor) => String(vendor.id) === String(id))
  return matched?.name || matched?.company_name || `Vendor #${id}`
}

const itemLabel = (line) => {
  const id = first(line ?? {}, ['item_id'])
  const named = first(line ?? {}, ['item_name'])
  if (id === '') return named === '' ? '—' : String(named)
  const matched = items.value.find((item) => String(item.id) === String(id))
  return matched?.name || (named === '' ? `Item #${id}` : String(named))
}

const accountLabel = (line) => {
  const id = first(line ?? {}, ['expense_account_id', 'account_id'])
  if (id === '') return '—'
  const matched = accounts.value.find((account) => String(account.id) === String(id))
  if (!matched) return `Account #${id}`
  return `${matched.code ? `${matched.code} — ` : ''}${matched.name || `#${matched.id}`}`
}

const taxRate = (code) => {
  const rate = num(first(code ?? {}, ['rate', 'tax_rate']))
  if (rate < 0) return 0
  // TaxCodes.vue stores rates as decimals; also accept percent-style values.
  return rate > 1 && rate < 100 ? rate / 100 : rate
}

const taxCodeById = (id) => taxCodes.value.find((code) => String(code.id) === String(id)) || null
const selectedTaxCode = computed(() => taxCodeById(form.value.tax_code_id))

const taxCodeLabel = (id) => {
  if (id === '' || id == null) return '—'
  const code = taxCodeById(id)
  return code ? `${code.name || `Tax #${id}`} (${(taxRate(code) * 100).toFixed(2)}%)` : `Tax #${id}`
}

const lineRate = (line) => num(first(line ?? {}, ['rate', 'unit_price', 'price']))
const lineAmount = (line) => round(num(first(line ?? {}, ['quantity'])) * lineRate(line))

const subtotalOf = (row) => {
  const direct = first(row ?? {}, ['subtotal'])
  if (direct !== '') return num(direct)
  return round(linesOf(row).reduce((sum, line) => sum + lineAmount(line), 0))
}
const taxOf = (row) => {
  const direct = first(row ?? {}, ['tax', 'tax_amount'])
  if (direct !== '') return num(direct)
  const taxId = first(row ?? {}, ['tax_code_id'])
  return taxId === '' ? 0 : round(subtotalOf(row) * taxRate(taxCodeById(taxId)))
}
const totalOf = (row) => {
  const direct = first(row ?? {}, ['total', 'amount'])
  return direct !== '' ? num(direct) : round(subtotalOf(row) + taxOf(row))
}
const appliedOf = (row) => num(first(row ?? {}, ['applied_amount', 'amount_applied', 'amount_credited']))
const remainingOf = (row) => {
  const direct = first(row ?? {}, ['remaining_amount', 'remaining'])
  return direct !== '' ? num(direct) : round(totalOf(row) - appliedOf(row))
}

const formSubtotal = computed(() => round(form.value.lines.reduce((sum, line) => sum + lineAmount(line), 0)))
const formTax = computed(() => round(formSubtotal.value * taxRate(selectedTaxCode.value)))
const formTotal = computed(() => round(formSubtotal.value + formTax.value))
const editing = computed(() => Boolean(form.value.id))

const vendorOptions = computed(() => {
  const options = [...vendors.value]
  const current = String(form.value.vendor_id || '')
  if (current && !options.some((row) => String(row.id) === current)) {
    options.push({ id: current, name: `Vendor #${current}` })
  }
  return options
})

const matchedExpenseAccounts = computed(() =>
  accounts.value.filter((account) => String(account.type ?? '').toLowerCase() === 'expense'),
)
const expenseAccounts = computed(() =>
  matchedExpenseAccounts.value.length ? matchedExpenseAccounts.value : accounts.value,
)

const billBalance = (bill) => {
  if (!bill || typeof bill !== 'object') return 0
  const direct = first(bill, ['balance', 'amount_due', 'remaining'])
  if (direct !== '') return num(direct)
  return round(num(first(bill, ['total'])) - num(first(bill, ['amount_paid'])))
}

const eligibleBills = computed(() => {
  if (!applyTarget.value) return []
  const vendorId = vendorIdOf(applyTarget.value)
  return bills.value
    .filter((bill) => String(vendorIdOf(bill)) === String(vendorId))
    .filter((bill) => String(first(bill, ['status']) || '').toLowerCase() !== 'paid')
    .filter((bill) => billBalance(bill) > 0)
    .slice()
    .sort((a, b) => String(first(a, ['bill_date', 'due_date', 'date']) || '')
      .localeCompare(String(first(b, ['bill_date', 'due_date', 'date']) || '')))
})

const billLabel = (bill) => {
  const number = first(bill ?? {}, ['number', 'bill_number', 'bill_no'])
  const label = number === '' ? `Bill #${bill?.id}` : `Bill ${number}`
  const date = first(bill ?? {}, ['bill_date', 'date'])
  const balance = billBalance(bill)
  return [label, date === '' ? '' : String(date), money(balance)].filter(Boolean).join(' · ')
}

const applicationBillLabel = (application) => {
  const number = first(application ?? {}, ['bill_number', 'number', 'bill_no'])
  if (number !== '') return `Bill ${number}`
  const id = first(application ?? {}, ['bill_id'])
  if (id === '') return text(first(application ?? {}, ['label', 'description']))
  const matched = bills.value.find((bill) => String(bill.id) === String(id))
  return matched ? billLabel(matched) : `Bill #${id}`
}

const applyMax = computed(() => {
  const bill = eligibleBills.value.find((entry) => String(entry.id) === String(applyForm.value.bill_id))
  return round(Math.min(remainingOf(applyTarget.value), billBalance(bill)))
})

const isSelected = (row) => row?.id != null && String(row.id) === String(selectedId.value)

const visible = computed(() => {
  const query = search.value.trim().toLowerCase()
  if (!query) return credits.value
  return credits.value.filter((row) => [
    numberOf(row), dateOf(row), vendorLabel(row), totalOf(row), appliedOf(row), remainingOf(row),
    first(row ?? {}, ['memo']),
  ].some((value) => String(value ?? '').toLowerCase().includes(query)))
})

const selected = computed(() => credits.value.find((row) => isSelected(row)) || null)
const listTotals = computed(() => visible.value.reduce((sum, row) => ({
  total: sum.total + totalOf(row),
  applied: sum.applied + appliedOf(row),
  remaining: sum.remaining + remainingOf(row),
}), { total: 0, applied: 0, remaining: 0 }))

function recalc(line) {
  line.amount = lineAmount(line)
}

function onItemChange(line) {
  const picked = items.value.find((item) => String(item.id) === String(line.item_id))
  if (picked) {
    line.description = picked.description || picked.name || ''
    line.rate = num(first(picked, ['price', 'rate', 'unit_price', 'cost']))
    if (picked.expense_account_id != null) line.expense_account_id = String(picked.expense_account_id)
  } else {
    line.description = ''
    line.rate = 0
  }
  recalc(line)
}

function addLine() {
  form.value.lines.push(newLine())
}

function removeLine(index) {
  form.value.lines.splice(index, 1)
  if (!form.value.lines.length) form.value.lines.push(newLine())
}

function mapLines(raw) {
  const source = asArray(raw)
  return (source.length ? source : [newLine()]).map((line) => {
    const mapped = {
      id: line?.id ?? null,
      item_id: String(first(line ?? {}, ['item_id']) || ''),
      description: String(first(line ?? {}, ['description']) || ''),
      quantity: num(first(line ?? {}, ['quantity'])),
      rate: lineRate(line),
      expense_account_id: String(first(line ?? {}, ['expense_account_id', 'account_id']) || ''),
      amount: 0,
    }
    mapped.amount = lineAmount(mapped)
    return mapped
  })
}

async function load() {
  error.value = ''
  busy.value = true
  loading.value = true
  try {
    const [creditList, vendorList, billList, itemList, taxList, accountList] = await Promise.all([
      api.get('/vendor-credits'),
      api.get('/vendors').catch(() => []),
      api.get('/bills').catch(() => []),
      api.get('/items').catch(() => []),
      api.get('/tax-codes').catch(() => []),
      api.get('/accounts').catch(() => []),
    ])
    credits.value = asArray(creditList)
    vendors.value = asArray(vendorList)
    bills.value = asArray(billList)
    items.value = asArray(itemList)
    taxCodes.value = asArray(taxList)
    accounts.value = asArray(accountList)
    if (!credits.value.some((row) => isSelected(row))) selectedId.value = null
  } catch (e) {
    error.value = e.message || 'Could not load vendor credits.'
  } finally {
    busy.value = false
    loading.value = false
  }
}

async function fetchDetail(row, quiet = false) {
  if (!row?.id) return row
  try {
    const result = await api.get(`/vendor-credits/${row.id}`)
    return detailOf(result, ['vendor_credit', 'credit', 'record', 'data']) || row
  } catch (e) {
    if (!quiet) error.value = e.message || 'Could not load the vendor credit details.'
    return row
  }
}

function openNew() {
  notice.value = ''
  formError.value = ''
  form.value = blankForm()
  dialogOpen.value = true
}

async function openEdit(row = selected.value) {
  if (!row?.id || busy.value) return
  notice.value = ''
  formError.value = ''
  const record = await fetchDetail(row, true)
  form.value = {
    id: record.id ?? row.id,
    vendor_id: String(first(record, ['vendor_id']) === '' ? vendorIdOf(row) : first(record, ['vendor_id'])),
    txn_date: String(dateOf(record) || today()),
    number: String(numberOf(record) ?? ''),
    memo: String(first(record, ['memo']) || ''),
    tax_code_id: String(first(record, ['tax_code_id']) || ''),
    lines: mapLines(linesOf(record).length ? linesOf(record) : linesOf(row)),
  }
  dialogOpen.value = true
}

async function openView(row = selected.value) {
  if (!row?.id || busy.value) return
  notice.value = ''
  viewRecord.value = await fetchDetail(row, true)
  viewOpen.value = true
}

function payloadLines() {
  return form.value.lines.map((line) => {
    const rate = lineRate(line)
    return {
      item_id: line.item_id === '' || line.item_id == null ? null : Number(line.item_id),
      description: String(line.description ?? '').trim(),
      quantity: num(line.quantity),
      rate,
      amount: round(num(line.quantity) * rate),
      expense_account_id: line.expense_account_id === '' || line.expense_account_id == null
        ? null
        : Number(line.expense_account_id),
    }
  })
}

async function save() {
  if (saving.value) return
  formError.value = ''
  if (!form.value.vendor_id) {
    formError.value = 'Select a vendor before saving.'
    return
  }
  if (!form.value.txn_date) {
    formError.value = 'Choose a transaction date.'
    return
  }
  const lines = payloadLines()
  if (!lines.some((line) => line.description || line.item_id)) {
    formError.value = 'Add at least one line item with a description.'
    return
  }
  if (lines.some((line) => line.quantity <= 0 || line.rate < 0)) {
    formError.value = 'Each line needs a quantity greater than zero and a non-negative rate.'
    return
  }

  const payload = {
    vendor_id: Number(form.value.vendor_id),
    txn_date: form.value.txn_date,
    number: String(form.value.number ?? '').trim(),
    memo: String(form.value.memo ?? '').trim(),
    tax_code_id: form.value.tax_code_id === '' ? null : Number(form.value.tax_code_id),
    items: lines,
  }

  saving.value = true
  try {
    if (editing.value) await api.put(`/vendor-credits/${form.value.id}`, payload)
    else await api.post('/vendor-credits', payload)
    dialogOpen.value = false
    notice.value = `Vendor credit${payload.number ? ` ${payload.number}` : ''} saved.`
    await load()
  } catch (e) {
    formError.value = e.message || 'Could not save the vendor credit.'
  } finally {
    saving.value = false
  }
}

async function openApply(row = selected.value) {
  if (!row?.id || applyBusy.value) return
  applyTarget.value = row
  applyForm.value = blankApply()
  applyError.value = ''
  notice.value = ''
  applyBusy.value = true
  try {
    bills.value = asArray(await api.get('/bills').catch(() => bills.value))
  } finally {
    applyBusy.value = false
  }
  applyOpen.value = true
}

watch(() => applyForm.value.bill_id, () => {
  applyForm.value.amount = applyMax.value > 0 ? applyMax.value : 0
})

async function saveApply() {
  if (applyBusy.value || !applyTarget.value) return
  applyError.value = ''
  if (!applyForm.value.bill_id) {
    applyError.value = 'Select a bill to apply the credit to.'
    return
  }
  const amount = num(applyForm.value.amount)
  const max = applyMax.value
  if (amount <= 0) {
    applyError.value = 'Enter an amount greater than zero.'
    return
  }
  if (amount > max + 0.005) {
    applyError.value = `Amount cannot exceed the remaining credit or bill balance (${money(max)}).`
    return
  }

  applyBusy.value = true
  try {
    const result = await api.post(`/vendor-credits/${applyTarget.value.id}/apply`, {
      bill_id: Number(applyForm.value.bill_id),
      amount,
    })
    applyOpen.value = false
    const bill = eligibleBills.value.find((entry) => String(entry.id) === String(applyForm.value.bill_id))
    notice.value = `Applied ${money(amount)} to ${bill ? billLabel(bill) : `bill #${applyForm.value.bill_id}`}.`
    viewRecord.value = detailOf(result, ['vendor_credit', 'credit', 'record', 'data']) || applyTarget.value
    await load()
    if (viewOpen.value) viewRecord.value = await fetchDetail(viewRecord.value, true)
  } catch (e) {
    applyError.value = e.message || 'Could not apply the vendor credit.'
  } finally {
    applyBusy.value = false
  }
}

async function remove() {
  const row = selected.value
  if (!row?.id || busy.value) return
  if (!window.confirm(`Delete vendor credit ${text(numberOf(row))}?`)) return
  notice.value = ''
  error.value = ''
  viewOpen.value = false
  busy.value = true
  try {
    await api.del(`/vendor-credits/${row.id}`)
    selectedId.value = null
    notice.value = 'Vendor credit deleted.'
    await load()
  } catch (e) {
    error.value = e.message || 'Could not delete the vendor credit.'
  } finally {
    busy.value = false
  }
}

function exportList() {
  downloadCsv('vendor-credits.csv', [
    { label: 'Date', value: dateOf },
    { label: 'Credit #', value: numberOf },
    { label: 'Vendor', value: vendorLabel },
    { label: 'Memo', value: (row) => first(row ?? {}, ['memo']) },
    { label: 'Total', value: totalOf },
    { label: 'Applied', value: appliedOf },
    { label: 'Remaining', value: remainingOf },
  ], visible.value)
}

onMounted(load)
</script>

<template>
  <QbdWindow title="Vendor Credits" subtitle="Credits and Refunds" icon="bills">
    <template #toolbar>
      <button class="btn primary" type="button" :disabled="busy" @click="openNew"><span class="btn-icon">✚</span> New Credit</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" :disabled="!selected || busy" @click="openEdit(selected)">Edit</button>
      <button class="btn" type="button" :disabled="!selected || busy || remainingOf(selected) <= 0" title="Apply credit to a bill" @click="openApply(selected)">Apply to Bill</button>
      <button class="btn" type="button" :disabled="!selected || busy" @click="openView(selected)">View</button>
      <button class="btn" type="button" :disabled="!selected || busy" @click="remove"><span class="btn-icon">✕</span> Delete</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" :disabled="busy" @click="load"><span class="btn-icon">↻</span> Refresh</button>
      <button class="btn" type="button" title="Export CSV" @click="exportList"><span class="btn-icon">⇩</span> Export</button>
      <span class="toolbar-search"><label for="vendor-credit-search">Search:</label><input id="vendor-credit-search" v-model="search" type="text" placeholder="Find vendor credit…" /></span>
    </template>

    <p v-if="error" class="error-bar">{{ error }}</p>
    <p v-if="notice" class="notice">{{ notice }}</p>
    <p v-if="loading" class="hint">Loading vendor credits…</p>
    <div class="table-caption">
      <strong>{{ visible.length }}</strong> vendor credit(s) &nbsp;·&nbsp; Total: <strong>{{ money(listTotals.total) }}</strong>
      &nbsp;·&nbsp; Applied: <strong>{{ money(listTotals.applied) }}</strong>
      &nbsp;·&nbsp; Remaining: <strong>{{ money(listTotals.remaining) }}</strong>
      <span v-if="!credits.length && !loading && !error" class="hint">Use New Credit to create the first vendor credit.</span>
    </div>
    <div class="table-wrap">
      <table class="data-table">
        <thead>
          <tr>
            <th>Date</th><th>Credit #</th><th>Vendor</th><th>Memo</th>
            <th class="num">Total</th><th class="num">Applied</th><th class="num">Remaining</th><th class="center">Action</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="(row, index) in visible"
            :key="row.id ?? index"
            :class="{ selected: isSelected(row), 'row-link': true }"
            @click="selectedId = row.id"
            @dblclick="openEdit(row)"
          >
            <td>{{ text(dateOf(row)) }}</td>
            <td class="bold">{{ text(numberOf(row)) }}</td>
            <td>{{ vendorLabel(row) }}</td>
            <td>{{ text(first(row, ['memo'])) }}</td>
            <td class="num">{{ money(totalOf(row)) }}</td>
            <td class="num">{{ money(appliedOf(row)) }}</td>
            <td class="num bold">{{ money(remainingOf(row)) }}</td>
            <td class="center">
              <button class="btn" type="button" :disabled="busy || remainingOf(row) <= 0" @click.stop="openApply(row)">Apply</button>
            </td>
          </tr>
          <tr v-if="!visible.length">
            <td class="center" colspan="8">
              {{ credits.length ? 'No vendor credits match your search.' : 'No vendor credits found.' }}
            </td>
          </tr>
        </tbody>
        <tfoot v-if="visible.length">
          <tr>
            <th colspan="4" class="num">Total</th>
            <th class="num">{{ money(listTotals.total) }}</th>
            <th class="num">{{ money(listTotals.applied) }}</th>
            <th class="num">{{ money(listTotals.remaining) }}</th>
            <th></th>
          </tr>
        </tfoot>
      </table>
    </div>

    <QbdDialog
      :title="editing ? 'Edit Vendor Credit' : 'New Vendor Credit'"
      icon="bills"
      :open="dialogOpen"
      wide
      @close="dialogOpen = false"
    >
      <form id="vendor-credit-form" class="field-grid" @submit.prevent="save">
        <div class="field">
          <label class="required" for="vc-vendor">Vendor:</label>
          <div class="control">
            <select id="vc-vendor" v-model="form.vendor_id" required>
              <option value="" disabled>Select vendor…</option>
              <option v-for="vendor in vendorOptions" :key="vendor.id" :value="String(vendor.id)">
                {{ vendor.name || vendor.company_name || `Vendor #${vendor.id}` }}
              </option>
            </select>
          </div>
        </div>
        <div class="field">
          <label class="required" for="vc-date">Date:</label>
          <div class="control"><input id="vc-date" v-model="form.txn_date" type="date" required /></div>
        </div>
        <div class="field">
          <label for="vc-number">Credit #:</label>
          <div class="control"><input id="vc-number" v-model="form.number" type="text" placeholder="Auto if blank" /></div>
        </div>
        <div class="field">
          <label for="vc-tax-code">Tax Code:</label>
          <div class="control">
            <select id="vc-tax-code" v-model="form.tax_code_id">
              <option value="">— None —</option>
              <option v-for="code in taxCodes" :key="code.id" :value="String(code.id)">
                {{ code.name || `Tax #${code.id}` }} ({{ (taxRate(code) * 100).toFixed(2) }}%)
              </option>
            </select>
          </div>
        </div>
        <div class="field full">
          <label for="vc-memo">Memo:</label>
          <div class="control"><input id="vc-memo" v-model="form.memo" type="text" /></div>
        </div>
      </form>

      <div class="table-caption">
        <strong>Line Items</strong>
        <button class="btn" type="button" :disabled="saving" @click="addLine"><span class="btn-icon">✚</span> Add Line</button>
        <span class="hint">Item price is used as the default rate; tax uses {{ taxCodeLabel(form.tax_code_id) }}.</span>
      </div>
      <div class="table-wrap">
        <table class="line-items">
          <thead>
            <tr>
              <th>Item</th><th>Description</th><th class="num">Qty</th><th class="num">Rate</th>
              <th class="num">Amount</th><th>Expense Account</th><th class="center">Delete</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(line, index) in form.lines" :key="index">
              <td>
                <select v-model="line.item_id" :aria-label="`Item for line ${index + 1}`" @change="onItemChange(line)">
                  <option value="">— No item —</option>
                  <option v-for="item in items" :key="item.id" :value="String(item.id)">{{ item.name }}</option>
                </select>
              </td>
              <td><input v-model="line.description" type="text" :aria-label="`Description for line ${index + 1}`" /></td>
              <td class="num"><input v-model.number="line.quantity" type="number" min="0" step="0.01" :aria-label="`Quantity for line ${index + 1}`" @input="recalc(line)" /></td>
              <td class="num"><input v-model.number="line.rate" type="number" min="0" step="0.01" :aria-label="`Rate for line ${index + 1}`" @input="recalc(line)" /></td>
              <td class="num"><input :value="money(line.amount)" type="text" readonly tabindex="-1" :aria-label="`Amount for line ${index + 1}`" /></td>
              <td>
                <select v-model="line.expense_account_id" :aria-label="`Expense account for line ${index + 1}`">
                  <option value="">— No account —</option>
                  <option v-for="account in expenseAccounts" :key="account.id" :value="String(account.id)">
                    {{ account.code ? `${account.code} — ` : '' }}{{ account.name || `#${account.id}` }}
                  </option>
                </select>
              </td>
              <td class="center"><button class="row-remove" type="button" title="Delete line" :disabled="saving" @click="removeLine(index)">✕</button></td>
            </tr>
            <tr v-if="!form.lines.length"><td class="center" colspan="7">No lines. Use Add Line to add one.</td></tr>
          </tbody>
          <tfoot>
            <tr><th colspan="5" class="num">Subtotal</th><th class="num">{{ money(formSubtotal) }}</th><th></th></tr>
            <tr><th colspan="5" class="num">Tax</th><th class="num">{{ money(formTax) }}</th><th></th></tr>
            <tr><th colspan="5" class="num">Total</th><th class="num">{{ money(formTotal) }}</th><th></th></tr>
          </tfoot>
        </table>
      </div>
      <p v-if="!vendors.length" class="notice">No vendors yet. Create a vendor before saving this credit.</p>
      <p v-if="formError && dialogOpen" class="error-bar">{{ formError }}</p>
      <template #footer>
        <button class="btn primary" type="submit" form="vendor-credit-form" :disabled="saving">Save &amp; Close</button>
        <button class="btn" type="button" :disabled="saving" @click="dialogOpen = false">Cancel</button>
      </template>
    </QbdDialog>

    <QbdDialog
      title="Apply Credit to Bill"
      icon="bills"
      :open="applyOpen"
      @close="applyOpen = false"
    >
      <form id="vendor-credit-apply-form" class="field-grid" @submit.prevent="saveApply">
        <div class="field full">
          <label for="apply-bill">Bill:</label>
          <div class="control">
            <select id="apply-bill" v-model="applyForm.bill_id" required>
              <option value="" disabled>Select bill…</option>
              <option v-for="bill in eligibleBills" :key="bill.id" :value="String(bill.id)">{{ billLabel(bill) }}</option>
            </select>
          </div>
        </div>
        <div class="field full">
          <label class="required" for="apply-amount">Amount:</label>
          <div class="control">
            <input
              id="apply-amount"
              v-model.number="applyForm.amount"
              type="number"
              min="0.01"
              :max="applyMax || undefined"
              step="0.01"
              required
            />
          </div>
        </div>
      </form>
      <p v-if="applyTarget" class="notice">
        Vendor credit {{ text(numberOf(applyTarget)) }} — remaining {{ money(remainingOf(applyTarget)) }}.
      </p>
      <p v-if="!eligibleBills.length" class="hint">No open bills with a balance for this vendor. Create a bill before applying the credit.</p>
      <p v-if="applyError && applyOpen" class="error-bar">{{ applyError }}</p>
      <template #footer>
        <button class="btn primary" type="submit" form="vendor-credit-apply-form" :disabled="applyBusy || !eligibleBills.length">Apply Credit</button>
        <button class="btn" type="button" :disabled="applyBusy" @click="applyOpen = false">Cancel</button>
      </template>
    </QbdDialog>

    <QbdDialog title="Vendor Credit Detail" icon="bills" :open="viewOpen" wide @close="viewOpen = false">
      <section v-if="viewRecord" class="detail-card">
        <h3>
          <NavIcon name="bills" :size="14" />
          Vendor Credit {{ text(numberOf(viewRecord)) }}
        </h3>
        <div class="detail-row"><span class="label">Date</span><span class="value">{{ text(dateOf(viewRecord)) }}</span></div>
        <div class="detail-row"><span class="label">Vendor</span><span class="value">{{ vendorLabel(viewRecord) }}</span></div>
        <div class="detail-row"><span class="label">Memo</span><span class="value">{{ text(first(viewRecord, ['memo'])) }}</span></div>
        <div class="detail-row"><span class="label">Tax Code</span><span class="value">{{ taxCodeLabel(first(viewRecord, ['tax_code_id'])) }}</span></div>
        <div class="detail-row"><span class="label">Total / Applied / Remaining</span><span class="value">{{ money(totalOf(viewRecord)) }} / {{ money(appliedOf(viewRecord)) }} / {{ money(remainingOf(viewRecord)) }}</span></div>
        <div class="table-wrap">
          <table class="report-table">
            <thead>
              <tr><th>Item</th><th>Description</th><th class="num">Qty</th><th class="num">Rate</th><th class="num">Amount</th><th>Expense Account</th></tr>
            </thead>
            <tbody>
              <tr v-for="(line, index) in linesOf(viewRecord)" :key="index">
                <td>{{ itemLabel(line) }}</td>
                <td>{{ text(first(line, ['description'])) }}</td>
                <td class="num">{{ num(first(line, ['quantity'])) }}</td>
                <td class="num">{{ money(lineRate(line)) }}</td>
                <td class="num">{{ money(lineAmount(line)) }}</td>
                <td>{{ accountLabel(line) }}</td>
              </tr>
              <tr v-if="!linesOf(viewRecord).length"><td class="center" colspan="6">No lines recorded.</td></tr>
            </tbody>
            <tfoot class="total">
              <tr><td colspan="5" class="num">Subtotal / Tax / Total</td><td class="num">{{ money(subtotalOf(viewRecord)) }} / {{ money(taxOf(viewRecord)) }} / {{ money(totalOf(viewRecord)) }}</td></tr>
            </tfoot>
          </table>
        </div>
        <div class="table-caption"><strong>Applications</strong></div>
        <div class="table-wrap">
          <table class="report-table">
            <thead>
              <tr><th>Bill #</th><th>Date</th><th class="num">Amount</th></tr>
            </thead>
            <tbody>
              <tr v-for="(application, index) in applicationsOf(viewRecord)" :key="index">
                <td>{{ applicationBillLabel(application) }}</td>
                <td>{{ text(first(application, ['bill_date', 'txn_date', 'date', 'created_at'])) }}</td>
                <td class="num">{{ money(first(application, ['amount', 'applied_amount'])) }}</td>
              </tr>
              <tr v-if="!applicationsOf(viewRecord).length">
                <td class="center" colspan="3">No applications recorded. Use Apply to Bill to apply this credit.</td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>
      <p v-else class="notice">Select a vendor credit to view its details.</p>
      <template #footer>
        <button class="btn" type="button" @click="viewOpen = false">Close</button>
      </template>
    </QbdDialog>
  </QbdWindow>
</template>
