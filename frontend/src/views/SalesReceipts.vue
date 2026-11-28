<script setup>
import { computed, onMounted, ref } from 'vue'
import { api } from '../api'
import QbdWindow from '../components/QbdWindow.vue'
import QbdDialog from '../components/QbdDialog.vue'
import NavIcon from '../components/NavIcon.vue'
import { downloadCsv } from '../utils/export'

const receipts = ref([])
const customers = ref([])
const items = ref([])
const taxCodes = ref([])
const bankAccounts = ref([])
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

const PAYMENT_METHODS = ['Cash', 'Check', 'Credit Card', 'Debit Card', 'ACH', 'Other']

const today = () => new Date().toISOString().slice(0, 10)
const round = (value) => Math.round((Number(value) || 0) * 100) / 100
const num = (value) => Number(value ?? 0) || 0
const money = (value) => `$${num(value).toFixed(2)}`
const text = (value) => (value === '' || value == null ? '—' : String(value))

const newLine = () => ({ id: null, item_id: '', description: '', quantity: 1, rate: 0, tax_code_id: '', amount: 0 })

function blankForm() {
  return {
    id: null,
    customer_id: '',
    txn_date: today(),
    number: '',
    payment_method: 'Cash',
    deposit_to_account_id: '',
    memo: '',
    lines: [newLine()],
  }
}
const form = ref(blankForm())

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

const linesOf = (row) => asArray(first(row ?? {}, ['items', 'lines', 'line_items', 'receipt_items']))
const numberOf = (row) => first(row ?? {}, ['number', 'receipt_number', 'doc_number'])
const dateOf = (row) => first(row ?? {}, ['txn_date', 'date', 'transaction_date'])
const customerIdOf = (row) => first(row ?? {}, ['customer_id'])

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

const accountLabel = (id, fallback = '') => {
  if (fallback !== '') return String(fallback)
  if (id === '' || id == null) return '—'
  const matched = bankAccounts.value.find((account) => String(account.id) === String(id))
  return matched?.name || matched?.account_name || matched?.bank_name || `Account #${id}`
}

const depositAccountOf = (row) => {
  const name = first(row ?? {}, ['deposit_to_account_name', 'deposit_account_name'])
  return accountLabel(first(row ?? {}, ['deposit_to_account_id', 'account_id']), name === '' ? '' : name)
}

const statusOf = (row) => {
  const status = first(row ?? {}, ['status'])
  if (status !== '') return String(status)
  return row?.posted === true ? 'posted' : ''
}
const hasStatus = computed(() => receipts.value.some((row) => Boolean(statusOf(row))))

const itemLabel = (line) => {
  const id = first(line ?? {}, ['item_id'])
  const named = first(line ?? {}, ['item_name'])
  if (id === '') return named === '' ? '—' : String(named)
  const matched = items.value.find((item) => String(item.id) === String(id))
  return matched?.name || (named === '' ? `Item #${id}` : String(named))
}

const itemCostFor = (line) => {
  const id = first(line ?? {}, ['item_id'])
  if (id === '' || id == null) return 0
  const matched = items.value.find((item) => String(item.id) === String(id))
  return num(matched?.cost)
}
const lineCogs = (line) => round(num(first(line ?? {}, ['quantity'])) * itemCostFor(line))

const taxRate = (code) => {
  const rate = num(first(code ?? {}, ['rate', 'tax_rate']))
  if (rate < 0) return 0
  // TaxCodes.vue stores rates as decimals; also accept percent-style values.
  return rate > 1 && rate < 100 ? rate / 100 : rate
}

const lineRate = (line) => num(first(line ?? {}, ['rate', 'unit_price', 'price']))
const lineTaxCodeId = (line) => String(first(line ?? {}, ['tax_code_id']) || '')
const taxCodeLabel = (line) => {
  const id = lineTaxCodeId(line)
  if (!id) return '—'
  const code = taxCodes.value.find((entry) => String(entry.id) === id)
  return code ? `${code.name || `Tax #${id}`} (${(taxRate(code) * 100).toFixed(2)}%)` : `Tax #${id}`
}

const lineAmount = (line) => round(num(first(line ?? {}, ['quantity'])) * lineRate(line))
const lineTax = (line) => (lineTaxCodeId(line) ? round(lineAmount(line) * taxRate(taxCodes.value.find(
  (code) => String(code.id) === lineTaxCodeId(line),
))) : 0)

const subtotalOf = (row) => {
  const direct = first(row ?? {}, ['subtotal'])
  if (direct !== '') return num(direct)
  return round(linesOf(row).reduce((sum, line) => sum + lineAmount(line), 0))
}
const taxOf = (row) => {
  const direct = first(row ?? {}, ['tax', 'tax_amount'])
  if (direct !== '') return num(direct)
  return round(linesOf(row).reduce((sum, line) => sum + lineTax(line), 0))
}
const totalOf = (row) => {
  const direct = first(row ?? {}, ['total', 'amount'])
  return direct !== '' ? num(direct) : round(subtotalOf(row) + taxOf(row))
}

const formSubtotal = computed(() => round(form.value.lines.reduce((sum, line) => sum + lineAmount(line), 0)))
const formTax = computed(() => round(form.value.lines.reduce((sum, line) => sum + lineTax(line), 0)))
const formTotal = computed(() => round(formSubtotal.value + formTax.value))
const editing = computed(() => Boolean(form.value.id))

const customerOptions = computed(() => {
  const options = [...customers.value]
  const current = String(form.value.customer_id || '')
  if (current && !options.some((row) => String(row.id) === current)) {
    options.push({ id: current, name: `Customer #${current}` })
  }
  return options
})

const visible = computed(() => {
  const query = search.value.trim().toLowerCase()
  if (!query) return receipts.value
  return receipts.value.filter((row) => [
    numberOf(row), dateOf(row), customerLabel(row), first(row ?? {}, ['payment_method']),
    depositAccountOf(row), subtotalOf(row), taxOf(row), totalOf(row), first(row ?? {}, ['memo']),
  ].some((value) => String(value ?? '').toLowerCase().includes(query)))
})

const selected = computed(() => receipts.value.find((row) => row.id === selectedId.value) || null)
const listTotals = computed(() => visible.value.reduce((sum, row) => ({
  subtotal: sum.subtotal + subtotalOf(row),
  tax: sum.tax + taxOf(row),
  total: sum.total + totalOf(row),
}), { subtotal: 0, tax: 0, total: 0 }))

function recalc(line) {
  line.amount = lineAmount(line)
}

function onItemChange(line) {
  const picked = items.value.find((item) => String(item.id) === String(line.item_id))
  if (picked) {
    line.description = picked.description || picked.name || ''
    line.rate = num(first(picked, ['price', 'unit_price', 'rate']))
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
      tax_code_id: lineTaxCodeId(line),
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
    const [receiptList, customerList, itemList, taxList, accountList] = await Promise.all([
      api.get('/sales-receipts'),
      api.get('/customers').catch(() => []),
      api.get('/items').catch(() => []),
      api.get('/tax-codes').catch(() => []),
      api.get('/bank-accounts').catch(() => []),
    ])
    receipts.value = asArray(receiptList)
    customers.value = asArray(customerList)
    items.value = asArray(itemList)
    taxCodes.value = asArray(taxList)
    bankAccounts.value = asArray(accountList)
    if (!receipts.value.some((row) => row.id === selectedId.value)) selectedId.value = null
  } catch (e) {
    error.value = e.message || 'Could not load sales receipts.'
  } finally {
    busy.value = false
    loading.value = false
  }
}

async function fetchDetail(row) {
  try {
    const result = await api.get(`/sales-receipts/${row.id}`)
    return detailOf(result, ['sales_receipt', 'receipt', 'record', 'data']) || row
  } catch (e) {
    error.value = e.message || 'Could not load the sales receipt details.'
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
  const record = await fetchDetail(row)
  form.value = {
    id: record.id ?? row.id,
    customer_id: String(customerIdOf(record) === '' ? customerIdOf(row) : customerIdOf(record)),
    txn_date: String(dateOf(record) || today()),
    number: String(numberOf(record) ?? ''),
    payment_method: String(first(record, ['payment_method']) || 'Cash'),
    deposit_to_account_id: String(first(record, ['deposit_to_account_id', 'account_id']) || ''),
    memo: String(first(record, ['memo']) || ''),
    lines: mapLines(linesOf(record).length ? linesOf(record) : linesOf(row)),
  }
  dialogOpen.value = true
}

async function openView(row = selected.value) {
  if (!row?.id || busy.value) return
  notice.value = ''
  viewRecord.value = await fetchDetail(row)
  viewOpen.value = true
}

function payloadLines() {
  return form.value.lines.map((line) => {
    const rate = lineRate(line)
    const payload = {
      description: String(line.description ?? '').trim(),
      quantity: num(line.quantity),
      rate,
      unit_price: rate,
      amount: round(num(line.quantity) * rate),
      tax_code_id: line.tax_code_id === '' ? null : Number(line.tax_code_id),
    }
    payload.item_id = line.item_id === '' || line.item_id == null ? null : Number(line.item_id)
    if (line.id) payload.id = line.id
    return payload
  })
}

async function save() {
  if (saving.value) return
  formError.value = ''
  if (!form.value.customer_id) {
    formError.value = 'Select a customer before saving.'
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
    customer_id: Number(form.value.customer_id),
    txn_date: form.value.txn_date,
    number: String(form.value.number ?? '').trim(),
    payment_method: String(form.value.payment_method || '').trim() || 'Cash',
    deposit_to_account_id: form.value.deposit_to_account_id === '' ? null : Number(form.value.deposit_to_account_id),
    memo: String(form.value.memo ?? '').trim(),
    subtotal: formSubtotal.value,
    tax: formTax.value,
    tax_amount: formTax.value,
    total: formTotal.value,
    items: lines,
  }
  if (form.value.id) payload.id = Number(form.value.id)

  saving.value = true
  try {
    if (editing.value) await api.put(`/sales-receipts/${form.value.id}`, payload)
    else await api.post('/sales-receipts', payload)
    dialogOpen.value = false
    notice.value = `Sales receipt${payload.number ? ` ${payload.number}` : ''} saved.`
    await load()
  } catch (e) {
    formError.value = e.message || 'Could not save the sales receipt.'
  } finally {
    saving.value = false
  }
}

async function remove() {
  const row = selected.value
  if (!row?.id || busy.value) return
  if (!window.confirm(`Delete sales receipt ${text(numberOf(row))}?`)) return
  notice.value = ''
  error.value = ''
  busy.value = true
  try {
    await api.del(`/sales-receipts/${row.id}`)
    selectedId.value = null
    notice.value = 'Sales receipt deleted.'
    await load()
  } catch (e) {
    error.value = e.message || 'Could not delete the sales receipt.'
  } finally {
    busy.value = false
  }
}

function exportList() {
  downloadCsv('sales-receipts.csv', [
    { label: 'Number', value: numberOf },
    { label: 'Date', value: dateOf },
    { label: 'Customer', value: customerLabel },
    { label: 'Payment Method', value: (row) => text(first(row ?? {}, ['payment_method'])) },
    { label: 'Deposit Account', value: depositAccountOf },
    { label: 'Subtotal', value: subtotalOf },
    { label: 'Tax', value: taxOf },
    { label: 'Total', value: totalOf },
    { label: 'Memo', value: (row) => first(row ?? {}, ['memo']) },
  ], visible.value)
}

onMounted(load)
</script>

<template>
  <QbdWindow title="Sales Receipts" subtitle="Enter Sales Receipts" icon="invoices">
    <template #toolbar>
      <button class="btn primary" type="button" :disabled="busy" @click="openNew"><span class="btn-icon">✚</span> New</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" :disabled="!selected || busy" @click="openEdit(selected)">Edit</button>
      <button class="btn" type="button" :disabled="!selected || busy" @click="openView(selected)">View</button>
      <button class="btn" type="button" :disabled="!selected || busy" @click="remove"><span class="btn-icon">✕</span> Delete</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" :disabled="busy" @click="load"><span class="btn-icon">↻</span> Refresh</button>
      <button class="btn" type="button" @click="exportList"><span class="btn-icon">⇩</span> Export CSV</button>
      <span class="toolbar-search"><label for="sales-receipt-search">Search:</label><input id="sales-receipt-search" v-model="search" type="text" placeholder="Find receipt…" /></span>
    </template>

    <p v-if="error" class="error-bar">{{ error }}</p>
    <p v-if="notice" class="notice">{{ notice }}</p>
    <p v-if="loading" class="hint">Loading sales receipts…</p>
    <div class="table-caption">
      <strong>{{ visible.length }}</strong> receipt(s) &nbsp;·&nbsp; Subtotal: <strong>{{ money(listTotals.subtotal) }}</strong>
      &nbsp;·&nbsp; Tax: <strong>{{ money(listTotals.tax) }}</strong>
      &nbsp;·&nbsp; Total: <strong>{{ money(listTotals.total) }}</strong>
      <span v-if="!receipts.length && !loading && !error" class="hint">Use New to create the first sales receipt.</span>
    </div>
    <div class="table-wrap">
      <table class="data-table">
        <thead>
          <tr>
            <th class="center">#</th><th>Number</th><th>Date</th><th>Customer</th><th>Payment Method</th>
            <th>Deposit Account</th><th class="num">Subtotal</th><th class="num">Tax</th><th class="num">Total</th>
            <th v-if="hasStatus">Status</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="(row, index) in visible"
            :key="row.id ?? index"
            :class="{ selected: selectedId === row.id, 'row-link': true }"
            @click="selectedId = row.id"
            @dblclick="openEdit(row)"
          >
            <td class="center">{{ row.id }}</td>
            <td class="bold">{{ text(numberOf(row)) }}</td>
            <td>{{ text(dateOf(row)) }}</td>
            <td>{{ customerLabel(row) }}</td>
            <td><span class="tag">{{ text(first(row, ['payment_method'])) }}</span></td>
            <td>{{ depositAccountOf(row) }}</td>
            <td class="num">{{ money(subtotalOf(row)) }}</td>
            <td class="num">{{ money(taxOf(row)) }}</td>
            <td class="num bold">{{ money(totalOf(row)) }}</td>
            <td v-if="hasStatus"><span class="tag">{{ statusOf(row) }}</span></td>
          </tr>
          <tr v-if="!visible.length">
            <td class="center" :colspan="hasStatus ? 10 : 9">
              {{ receipts.length ? 'No sales receipts match your search.' : 'No sales receipts found.' }}
            </td>
          </tr>
        </tbody>
        <tfoot v-if="visible.length">
          <tr>
            <th :colspan="6" class="num">Total</th>
            <th class="num">{{ money(listTotals.subtotal) }}</th>
            <th class="num">{{ money(listTotals.tax) }}</th>
            <th class="num">{{ money(listTotals.total) }}</th>
            <th v-if="hasStatus"></th>
          </tr>
        </tfoot>
      </table>
    </div>

    <QbdDialog
      :title="editing ? 'Edit Sales Receipt' : 'New Sales Receipt'"
      icon="invoices"
      :open="dialogOpen"
      wide
      @close="dialogOpen = false"
    >
      <form id="sales-receipt-form" class="field-grid" @submit.prevent="save">
        <div class="field">
          <label class="required" for="sr-customer">Customer:</label>
          <div class="control">
            <select id="sr-customer" v-model="form.customer_id" required>
              <option value="" disabled>Select customer…</option>
              <option v-for="customer in customerOptions" :key="customer.id" :value="String(customer.id)">
                {{ customer.name || customer.company_name || `Customer #${customer.id}` }}
              </option>
            </select>
          </div>
        </div>
        <div class="field">
          <label class="required" for="sr-date">Date:</label>
          <div class="control"><input id="sr-date" v-model="form.txn_date" type="date" required /></div>
        </div>
        <div class="field">
          <label for="sr-number">Number:</label>
          <div class="control"><input id="sr-number" v-model="form.number" type="text" /></div>
        </div>
        <div class="field">
          <label for="sr-method">Payment Method:</label>
          <div class="control">
            <select id="sr-method" v-model="form.payment_method">
              <option v-for="method in PAYMENT_METHODS" :key="method" :value="method">{{ method }}</option>
            </select>
          </div>
        </div>
        <div class="field full">
          <label for="sr-deposit">Deposit To Account:</label>
          <div class="control">
            <select id="sr-deposit" v-model="form.deposit_to_account_id">
              <option value="">— None —</option>
              <option v-for="account in bankAccounts" :key="account.id" :value="String(account.id)">
                {{ account.name || account.account_name || account.bank_name || `Account #${account.id}` }}
              </option>
            </select>
          </div>
        </div>
        <div class="field full">
          <label for="sr-memo">Memo:</label>
          <div class="control"><input id="sr-memo" v-model="form.memo" type="text" /></div>
        </div>
      </form>

      <div class="table-caption">
        <strong>Line Items</strong>
        <button class="btn" type="button" :disabled="saving" @click="addLine"><span class="btn-icon">✚</span> Add Line</button>
      </div>
      <div class="table-wrap">
        <table class="line-items">
          <thead>
            <tr>
              <th>Item</th><th>Description</th><th class="num">Qty</th><th class="num">Rate</th>
              <th class="num">Unit Cost</th><th class="num">Est. COGS</th>
              <th>Tax Code</th><th class="num">Amount</th><th class="center">Remove</th>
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
              <td class="num"><input :value="money(itemCostFor(line))" type="text" readonly tabindex="-1" :aria-label="`Unit cost for line ${index + 1}`" /></td>
              <td class="num"><input :value="money(lineCogs(line))" type="text" readonly tabindex="-1" :aria-label="`Estimated COGS for line ${index + 1}`" /></td>
              <td>
                <select v-model="line.tax_code_id" :aria-label="`Tax code for line ${index + 1}`">
                  <option value="">— None —</option>
                  <option v-for="code in taxCodes" :key="code.id" :value="String(code.id)">
                    {{ code.name }} ({{ (taxRate(code) * 100).toFixed(2) }}%)
                  </option>
                </select>
              </td>
              <td class="num"><input :value="money(line.amount)" type="text" readonly tabindex="-1" :aria-label="`Amount for line ${index + 1}`" /></td>
              <td class="center"><button class="row-remove" type="button" title="Remove line" :disabled="saving" @click="removeLine(index)">✕</button></td>
            </tr>
            <tr v-if="!form.lines.length"><td class="center" colspan="9">No lines. Use Add Line to add one.</td></tr>
          </tbody>
          <tfoot>
            <tr><th colspan="7" class="num">Subtotal</th><th class="num">{{ money(formSubtotal) }}</th><th></th></tr>
            <tr><th colspan="7" class="num">Tax</th><th class="num">{{ money(formTax) }}</th><th></th></tr>
            <tr><th colspan="7" class="num">Total</th><th class="num">{{ money(formTotal) }}</th><th></th></tr>
          </tfoot>
        </table>
      </div>
      <p class="hint">Tax is computed per line from the selected tax code rate.</p>
      <p v-if="formError && dialogOpen" class="error-bar">{{ formError }}</p>
      <template #footer>
        <button class="btn primary" type="submit" form="sales-receipt-form" :disabled="saving">Save &amp; Close</button>
        <button class="btn" type="button" :disabled="saving" @click="dialogOpen = false">Cancel</button>
      </template>
    </QbdDialog>

    <QbdDialog title="Sales Receipt Detail" icon="invoices" :open="viewOpen" wide @close="viewOpen = false">
      <section v-if="viewRecord" class="detail-card">
        <h3>
          <NavIcon name="invoices" :size="14" />
          Sales Receipt {{ text(numberOf(viewRecord)) }}
        </h3>
        <div class="detail-row"><span class="label">Date</span><span class="value">{{ text(dateOf(viewRecord)) }}</span></div>
        <div class="detail-row"><span class="label">Customer</span><span class="value">{{ customerLabel(viewRecord) }}</span></div>
        <div class="detail-row"><span class="label">Payment Method</span><span class="value">{{ text(first(viewRecord, ['payment_method'])) }}</span></div>
        <div class="detail-row"><span class="label">Deposit To</span><span class="value">{{ depositAccountOf(viewRecord) }}</span></div>
        <div class="detail-row"><span class="label">Memo</span><span class="value">{{ text(first(viewRecord, ['memo'])) }}</span></div>
        <div class="detail-row"><span class="label">Total</span><span class="value">{{ money(totalOf(viewRecord)) }}</span></div>
        <div class="table-wrap">
          <table class="report-table">
            <thead>
              <tr>
                <th>Item</th><th>Description</th><th class="num">Qty</th><th class="num">Rate</th>
                <th class="num">Unit Cost</th><th class="num">Est. COGS</th>
                <th>Tax Code</th><th class="num">Amount</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(line, index) in linesOf(viewRecord)" :key="index">
                <td>{{ itemLabel(line) }}</td>
                <td>{{ text(first(line, ['description'])) }}</td>
                <td class="num">{{ num(first(line, ['quantity'])) }}</td>
                <td class="num">{{ money(lineRate(line)) }}</td>
                <td class="num">{{ money(itemCostFor(line)) }}</td>
                <td class="num">{{ money(lineCogs(line)) }}</td>
                <td>{{ taxCodeLabel(line) }}</td>
                <td class="num">{{ money(lineAmount(line)) }}</td>
              </tr>
              <tr v-if="!linesOf(viewRecord).length"><td class="center" colspan="8">No lines recorded.</td></tr>
            </tbody>
            <tfoot class="total">
              <tr><td colspan="7" class="num">Subtotal / Tax / Total</td><td class="num">{{ money(subtotalOf(viewRecord)) }} / {{ money(taxOf(viewRecord)) }} / {{ money(totalOf(viewRecord)) }}</td></tr>
            </tfoot>
          </table>
        </div>
      </section>
      <p v-else class="notice">Select a sales receipt to view its details.</p>
      <template #footer>
        <button class="btn" type="button" @click="viewOpen = false">Close</button>
      </template>
    </QbdDialog>
  </QbdWindow>
</template>
