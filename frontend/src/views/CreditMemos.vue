<script setup>
import { computed, onMounted, ref } from 'vue'
import { api } from '../api'
import QbdWindow from '../components/QbdWindow.vue'
import QbdDialog from '../components/QbdDialog.vue'
import NavIcon from '../components/NavIcon.vue'
import { downloadCsv } from '../utils/export'

const memos = ref([])
const customers = ref([])
const items = ref([])
const taxCodes = ref([])
const invoices = ref([])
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

const newLine = () => ({ id: null, item_id: '', description: '', quantity: 1, rate: 0, tax_code_id: '', amount: 0 })

function blankForm() {
  return {
    id: null,
    customer_id: '',
    txn_date: today(),
    number: '',
    memo: '',
    lines: [newLine()],
  }
}

function blankApply() {
  return { invoice_id: '', amount: 0 }
}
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

const linesOf = (row) => asArray(first(row ?? {}, ['items', 'lines', 'line_items', 'credit_memo_items']))
const applicationsOf = (row) => asArray(first(row ?? {}, ['applications', 'applied_to', 'credit_applications']))
const numberOf = (row) => first(row ?? {}, ['number', 'credit_memo_number', 'memo_number', 'doc_number'])
const dateOf = (row) => first(row ?? {}, ['txn_date', 'date', 'credit_date', 'transaction_date'])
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

const itemLabel = (line) => {
  const id = first(line ?? {}, ['item_id'])
  const named = first(line ?? {}, ['item_name'])
  if (id === '') return named === '' ? '—' : String(named)
  const matched = items.value.find((item) => String(item.id) === String(id))
  return matched?.name || (named === '' ? `Item #${id}` : String(named))
}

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
const appliedOf = (row) => num(first(row ?? {}, ['applied_amount', 'amount_applied', 'amount_credited']))
const remainingOf = (row) => round(totalOf(row) - appliedOf(row))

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
  if (!query) return memos.value
  return memos.value.filter((row) => [
    numberOf(row), dateOf(row), customerLabel(row), totalOf(row), appliedOf(row), remainingOf(row),
    first(row ?? {}, ['memo']),
  ].some((value) => String(value ?? '').toLowerCase().includes(query)))
})

const selected = computed(() => memos.value.find((row) => row.id === selectedId.value) || null)
const listTotals = computed(() => visible.value.reduce((sum, row) => ({
  total: sum.total + totalOf(row),
  applied: sum.applied + appliedOf(row),
  remaining: sum.remaining + remainingOf(row),
}), { total: 0, applied: 0, remaining: 0 }))

const invoiceLabel = (invoice) => {
  const number = first(invoice ?? {}, ['number', 'invoice_number', 'doc_number'])
  const label = number === '' ? `Invoice #${invoice?.id}` : `Invoice ${number}`
  const name = first(invoice ?? {}, ['customer_name'])
  const total = first(invoice ?? {}, ['total', 'balance', 'amount_due'])
  return total !== '' ? `${label} · ${customerNameOfInvoice(name, invoice)} · ${money(total)}` : `${label} · ${customerNameOfInvoice(name, invoice)}`
}

const customerNameOfInvoice = (name, invoice) => (name === '' ? 'Customer' : String(name))

const applicationLabel = (application) => {
  const number = first(application ?? {}, ['invoice_number', 'number'])
  if (number !== '') return `Invoice ${number}`
  const id = first(application ?? {}, ['invoice_id'])
  if (id === '') return text(first(application ?? {}, ['label', 'description']))
  const matched = invoices.value.find((invoice) => String(invoice.id) === String(id))
  return matched ? invoiceLabel(matched) : `Invoice #${id}`
}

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
    const [memoList, customerList, itemList, taxList] = await Promise.all([
      api.get('/credit-memos'),
      api.get('/customers').catch(() => []),
      api.get('/items').catch(() => []),
      api.get('/tax-codes').catch(() => []),
    ])
    memos.value = asArray(memoList)
    customers.value = asArray(customerList)
    items.value = asArray(itemList)
    taxCodes.value = asArray(taxList)
    if (!memos.value.some((row) => row.id === selectedId.value)) selectedId.value = null
  } catch (e) {
    error.value = e.message || 'Could not load credit memos.'
  } finally {
    busy.value = false
    loading.value = false
  }
}

async function fetchDetail(row) {
  try {
    const result = await api.get(`/credit-memos/${row.id}`)
    return detailOf(result, ['credit_memo', 'memo', 'record', 'data']) || row
  } catch (e) {
    error.value = e.message || 'Could not load the credit memo details.'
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
    if (editing.value) await api.put(`/credit-memos/${form.value.id}`, payload)
    else await api.post('/credit-memos', payload)
    dialogOpen.value = false
    notice.value = `Credit memo${payload.number ? ` ${payload.number}` : ''} saved.`
    await load()
  } catch (e) {
    formError.value = e.message || 'Could not save the credit memo.'
  } finally {
    saving.value = false
  }
}

async function openApply(row = selected.value) {
  if (!row?.id || applyBusy.value) return
  applyTarget.value = row
  applyForm.value = { invoice_id: '', amount: remainingOf(row) }
  applyError.value = ''
  notice.value = ''
  applyBusy.value = true
  try {
    invoices.value = asArray(await api.get('/invoices').catch(() => []))
  } finally {
    applyBusy.value = false
  }
  applyOpen.value = true
}

async function saveApply() {
  if (applyBusy.value || !applyTarget.value) return
  applyError.value = ''
  if (!applyForm.value.invoice_id) {
    applyError.value = 'Select an invoice to apply the credit to.'
    return
  }
  const amount = num(applyForm.value.amount)
  const remaining = remainingOf(applyTarget.value)
  if (amount <= 0) {
    applyError.value = 'Enter an amount greater than zero.'
    return
  }
  if (amount > remaining + 0.005) {
    applyError.value = `Amount cannot exceed the remaining credit (${money(remaining)}).`
    return
  }

  applyBusy.value = true
  try {
    await api.post(`/credit-memos/${applyTarget.value.id}/apply`, {
      invoice_id: Number(applyForm.value.invoice_id),
      amount,
    })
    applyOpen.value = false
    const picked = invoices.value.find((invoice) => String(invoice.id) === String(applyForm.value.invoice_id))
    notice.value = `Applied ${money(amount)} to ${picked ? invoiceLabel(picked) : `invoice #${applyForm.value.invoice_id}`}.`
    await load()
  } catch (e) {
    applyError.value = e.message || 'Could not apply the credit memo.'
  } finally {
    applyBusy.value = false
  }
}

async function remove() {
  const row = selected.value
  if (!row?.id || busy.value) return
  if (!window.confirm(`Delete credit memo ${text(numberOf(row))}?`)) return
  notice.value = ''
  error.value = ''
  busy.value = true
  try {
    await api.del(`/credit-memos/${row.id}`)
    selectedId.value = null
    notice.value = 'Credit memo deleted.'
    await load()
  } catch (e) {
    error.value = e.message || 'Could not delete the credit memo.'
  } finally {
    busy.value = false
  }
}

function exportList() {
  downloadCsv('credit-memos.csv', [
    { label: 'Number', value: numberOf },
    { label: 'Date', value: dateOf },
    { label: 'Customer', value: customerLabel },
    { label: 'Total', value: totalOf },
    { label: 'Applied', value: appliedOf },
    { label: 'Remaining', value: remainingOf },
    { label: 'Memo', value: (row) => first(row ?? {}, ['memo']) },
  ], visible.value)
}

onMounted(load)
</script>

<template>
  <QbdWindow title="Credit Memos" subtitle="Credits and Refunds" icon="invoices">
    <template #toolbar>
      <button class="btn primary" type="button" :disabled="busy" @click="openNew"><span class="btn-icon">✚</span> New</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" :disabled="!selected || busy" @click="openEdit(selected)">Edit</button>
      <button class="btn" type="button" :disabled="!selected || busy" @click="openView(selected)">View</button>
      <button class="btn" type="button" :disabled="!selected || busy || remainingOf(selected) <= 0" title="Apply credit to an invoice" @click="openApply(selected)">Apply to Invoice</button>
      <button class="btn" type="button" :disabled="!selected || busy" @click="remove"><span class="btn-icon">✕</span> Delete</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" :disabled="busy" @click="load"><span class="btn-icon">↻</span> Refresh</button>
      <button class="btn" type="button" @click="exportList"><span class="btn-icon">⇩</span> Export CSV</button>
      <span class="toolbar-search"><label for="credit-memo-search">Search:</label><input id="credit-memo-search" v-model="search" type="text" placeholder="Find credit memo…" /></span>
    </template>

    <p v-if="error" class="error-bar">{{ error }}</p>
    <p v-if="notice" class="notice">{{ notice }}</p>
    <p v-if="loading" class="hint">Loading credit memos…</p>
    <div class="table-caption">
      <strong>{{ visible.length }}</strong> credit memo(s) &nbsp;·&nbsp; Total: <strong>{{ money(listTotals.total) }}</strong>
      &nbsp;·&nbsp; Applied: <strong>{{ money(listTotals.applied) }}</strong>
      &nbsp;·&nbsp; Remaining: <strong>{{ money(listTotals.remaining) }}</strong>
      <span v-if="!memos.length && !loading && !error" class="hint">Use New to create the first credit memo.</span>
    </div>
    <div class="table-wrap">
      <table class="data-table">
        <thead>
          <tr>
            <th class="center">#</th><th>Number</th><th>Date</th><th>Customer</th>
            <th class="num">Total</th><th class="num">Applied</th><th class="num">Remaining</th><th>Memo</th><th class="center">Action</th>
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
            <td class="num">{{ money(totalOf(row)) }}</td>
            <td class="num">{{ money(appliedOf(row)) }}</td>
            <td class="num bold">{{ money(remainingOf(row)) }}</td>
            <td>{{ text(first(row, ['memo'])) }}</td>
            <td class="center">
              <button class="btn" type="button" :disabled="busy || remainingOf(row) <= 0" @click.stop="openApply(row)">Apply</button>
            </td>
          </tr>
          <tr v-if="!visible.length">
            <td class="center" colspan="9">
              {{ memos.length ? 'No credit memos match your search.' : 'No credit memos found.' }}
            </td>
          </tr>
        </tbody>
        <tfoot v-if="visible.length">
          <tr>
            <th colspan="4" class="num">Total</th>
            <th class="num">{{ money(listTotals.total) }}</th>
            <th class="num">{{ money(listTotals.applied) }}</th>
            <th class="num">{{ money(listTotals.remaining) }}</th>
            <th></th><th></th>
          </tr>
        </tfoot>
      </table>
    </div>

    <QbdDialog
      :title="editing ? 'Edit Credit Memo' : 'New Credit Memo'"
      icon="invoices"
      :open="dialogOpen"
      wide
      @close="dialogOpen = false"
    >
      <form id="credit-memo-form" class="field-grid" @submit.prevent="save">
        <div class="field">
          <label class="required" for="cm-customer">Customer:</label>
          <div class="control">
            <select id="cm-customer" v-model="form.customer_id" required>
              <option value="" disabled>Select customer…</option>
              <option v-for="customer in customerOptions" :key="customer.id" :value="String(customer.id)">
                {{ customer.name || customer.company_name || `Customer #${customer.id}` }}
              </option>
            </select>
          </div>
        </div>
        <div class="field">
          <label class="required" for="cm-date">Date:</label>
          <div class="control"><input id="cm-date" v-model="form.txn_date" type="date" required /></div>
        </div>
        <div class="field">
          <label for="cm-number">Number:</label>
          <div class="control"><input id="cm-number" v-model="form.number" type="text" /></div>
        </div>
        <div class="field full">
          <label for="cm-memo">Memo:</label>
          <div class="control"><input id="cm-memo" v-model="form.memo" type="text" /></div>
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
            <tr v-if="!form.lines.length"><td class="center" colspan="7">No lines. Use Add Line to add one.</td></tr>
          </tbody>
          <tfoot>
            <tr><th colspan="5" class="num">Subtotal</th><th class="num">{{ money(formSubtotal) }}</th><th></th></tr>
            <tr><th colspan="5" class="num">Tax</th><th class="num">{{ money(formTax) }}</th><th></th></tr>
            <tr><th colspan="5" class="num">Total</th><th class="num">{{ money(formTotal) }}</th><th></th></tr>
          </tfoot>
        </table>
      </div>
      <p v-if="formError && dialogOpen" class="error-bar">{{ formError }}</p>
      <template #footer>
        <button class="btn primary" type="submit" form="credit-memo-form" :disabled="saving">Save &amp; Close</button>
        <button class="btn" type="button" :disabled="saving" @click="dialogOpen = false">Cancel</button>
      </template>
    </QbdDialog>

    <QbdDialog
      title="Apply Credit to Invoice"
      icon="invoices"
      :open="applyOpen"
      @close="applyOpen = false"
    >
      <form id="credit-apply-form" class="field-grid" @submit.prevent="saveApply">
        <div class="field full">
          <label for="apply-invoice">Invoice:</label>
          <div class="control">
            <select id="apply-invoice" v-model="applyForm.invoice_id" required>
              <option value="" disabled>Select invoice…</option>
              <option v-for="invoice in invoices" :key="invoice.id" :value="String(invoice.id)">{{ invoiceLabel(invoice) }}</option>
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
              :max="applyTarget ? remainingOf(applyTarget) : undefined"
              step="0.01"
              required
            />
          </div>
        </div>
      </form>
      <p v-if="applyTarget" class="notice">
        Credit memo {{ text(numberOf(applyTarget)) }} — remaining {{ money(remainingOf(applyTarget)) }}.
      </p>
      <p v-if="!invoices.length" class="hint">No invoices available. Create an invoice before applying this credit.</p>
      <p v-if="applyError && applyOpen" class="error-bar">{{ applyError }}</p>
      <template #footer>
        <button class="btn primary" type="submit" form="credit-apply-form" :disabled="applyBusy || !invoices.length">Apply Credit</button>
        <button class="btn" type="button" :disabled="applyBusy" @click="applyOpen = false">Cancel</button>
      </template>
    </QbdDialog>

    <QbdDialog title="Credit Memo Detail" icon="invoices" :open="viewOpen" wide @close="viewOpen = false">
      <section v-if="viewRecord" class="detail-card">
        <h3>
          <NavIcon name="invoices" :size="14" />
          Credit Memo {{ text(numberOf(viewRecord)) }}
        </h3>
        <div class="detail-row"><span class="label">Date</span><span class="value">{{ text(dateOf(viewRecord)) }}</span></div>
        <div class="detail-row"><span class="label">Customer</span><span class="value">{{ customerLabel(viewRecord) }}</span></div>
        <div class="detail-row"><span class="label">Memo</span><span class="value">{{ text(first(viewRecord, ['memo'])) }}</span></div>
        <div class="detail-row"><span class="label">Total / Applied / Remaining</span><span class="value">{{ money(totalOf(viewRecord)) }} / {{ money(appliedOf(viewRecord)) }} / {{ money(remainingOf(viewRecord)) }}</span></div>
        <div class="table-wrap">
          <table class="report-table">
            <thead>
              <tr><th>Item</th><th>Description</th><th class="num">Qty</th><th class="num">Rate</th><th>Tax Code</th><th class="num">Amount</th></tr>
            </thead>
            <tbody>
              <tr v-for="(line, index) in linesOf(viewRecord)" :key="index">
                <td>{{ itemLabel(line) }}</td>
                <td>{{ text(first(line, ['description'])) }}</td>
                <td class="num">{{ num(first(line, ['quantity'])) }}</td>
                <td class="num">{{ money(lineRate(line)) }}</td>
                <td>{{ taxCodeLabel(line) }}</td>
                <td class="num">{{ money(lineAmount(line)) }}</td>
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
              <tr><th>Invoice</th><th>Date</th><th class="num">Amount</th></tr>
            </thead>
            <tbody>
              <tr v-for="(application, index) in applicationsOf(viewRecord)" :key="index">
                <td>{{ applicationLabel(application) }}</td>
                <td>{{ text(first(application, ['txn_date', 'date', 'created_at'])) }}</td>
                <td class="num">{{ money(first(application, ['amount', 'applied_amount'])) }}</td>
              </tr>
              <tr v-if="!applicationsOf(viewRecord).length">
                <td class="center" colspan="3">No applications recorded. Use Apply to Invoice to apply this credit.</td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>
      <p v-else class="notice">Select a credit memo to view its details.</p>
      <template #footer>
        <button class="btn" type="button" @click="viewOpen = false">Close</button>
      </template>
    </QbdDialog>
  </QbdWindow>
</template>
