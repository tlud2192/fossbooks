<script setup>
import { computed, onMounted, ref } from 'vue'
import { api } from '../api'
import QbdWindow from '../components/QbdWindow.vue'
import QbdDialog from '../components/QbdDialog.vue'

const kinds = ['invoice', 'expense', 'bill', 'check']
const frequencies = ['weekly', 'monthly', 'quarterly', 'yearly']

const asArray = (value) => (Array.isArray(value) ? value : [])
const num = (value) => Number(value ?? 0) || 0
const money = (value) => `$${num(value).toFixed(2)}`
const today = () => new Date().toISOString().slice(0, 10)

const examples = {
  invoice: {
    customer_id: 1,
    issue_date: today(),
    due_date: today(),
    status: 'draft',
    memo: 'Monthly service',
    items: [{ description: 'Service', quantity: 1, unit_price: 100 }],
  },
  expense: { account_id: 1, description: 'Office supplies', amount: 50, expense_date: today() },
  bill: { vendor_id: 1, bill_date: today(), due_date: today(), memo: 'Monthly bill', total: 250 },
  check: { bank_account_id: 1, date: today(), type: 'check', payee: 'Landlord', amount: 800, account_id: 1 },
}
const exampleLine = (kind) => JSON.stringify(examples[kind] ?? {})

const templates = ref([])
const customers = ref([])
const error = ref('')
const formError = ref('')
const notice = ref('')
const search = ref('')
const selectedId = ref(null)
const dialogOpen = ref(false)
const busy = ref(false)

const blank = () => ({
  id: null,
  kind: 'invoice',
  frequency: 'monthly',
  next_date: today(),
  active: true,
  payloadText: JSON.stringify(examples.invoice, null, 2),
})
const form = ref(blank())

const visible = computed(() => {
  const query = search.value.trim().toLowerCase()
  if (!query) return templates.value
  return templates.value.filter((row) =>
    [row?.id, row?.kind, row?.frequency, row?.next_date, row?.active,
      row?.last_run_at, rowSummary(row)]
      .some((value) => String(value ?? '').toLowerCase().includes(query)),
  )
})
const selected = computed(() => templates.value.find((row) => row.id === selectedId.value) || null)
const editing = computed(() => Boolean(form.value.id))

function payloadOf(row) {
  const raw = row?.payload
  if (raw && typeof raw === 'object' && !Array.isArray(raw)) return raw
  if (typeof raw === 'string') {
    try {
      const parsed = JSON.parse(raw)
      if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) return parsed
    } catch {
      // fall through to an empty payload
    }
  }
  return {}
}
function customerLabel(id) {
  if (id == null || id === '') return ''
  return customers.value.find((customer) => String(customer.id) === String(id))?.name || `Customer #${id}`
}
function rowSummary(row) {
  const payload = payloadOf(row)
  const kind = String(row?.kind ?? '').toLowerCase()
  if (kind === 'invoice') {
    const customer = customerLabel(payload.customer_id)
    const total = Array.isArray(payload.items)
      ? payload.items.reduce((sum, line) => sum + num(line?.quantity) * num(line?.unit_price), 0)
      : num(payload.total)
    return ['Invoice', customer ? `for ${customer}` : '', total ? money(total) : '', payload.memo]
      .filter(Boolean).join(' — ')
  }
  if (kind === 'expense') {
    return ['Expense', payload.description || '', payload.amount ? money(payload.amount) : '']
      .filter(Boolean).join(' — ') || 'Expense'
  }
  if (kind === 'bill') {
    return ['Bill', payload.vendor_id ? `Vendor #${payload.vendor_id}` : '', payload.memo || '',
      payload.total ? money(payload.total) : ''].filter(Boolean).join(' — ')
  }
  if (kind === 'check') {
    return ['Check', payload.payee || '', payload.amount ? money(payload.amount) : '']
      .filter(Boolean).join(' — ')
  }
  return 'Transaction'
}

async function load() {
  error.value = ''
  try {
    templates.value = asArray(await api.get('/recurring'))
    if (!templates.value.some((row) => row.id === selectedId.value)) selectedId.value = null
  } catch (e) {
    error.value = e.message
  }
}

async function loadCustomers() {
  try {
    customers.value = asArray(await api.get('/customers'))
  } catch (e) {
    error.value = e.message
  }
}

function openNew() {
  form.value = blank()
  formError.value = ''
  dialogOpen.value = true
}

function openEdit(row = selected.value) {
  if (!row?.id) return
  form.value = {
    id: row.id,
    kind: kinds.includes(String(row.kind)) ? row.kind : 'invoice',
    frequency: frequencies.includes(String(row.frequency)) ? row.frequency : 'monthly',
    next_date: String(row.next_date || today()).slice(0, 10),
    active: row.active !== false,
    payloadText: JSON.stringify(payloadOf(row), null, 2),
  }
  formError.value = ''
  dialogOpen.value = true
}

function insertExample() {
  form.value.payloadText = JSON.stringify(examples[form.value.kind] ?? {}, null, 2)
  formError.value = ''
}

async function save() {
  formError.value = ''
  let payload
  try {
    payload = JSON.parse(form.value.payloadText)
  } catch {
    formError.value = 'Payload must be valid JSON (use double quotes around keys and strings).'
    return
  }
  if (!payload || typeof payload !== 'object' || Array.isArray(payload)) {
    formError.value = 'Payload must be a JSON object.'
    return
  }
  if (!form.value.next_date) {
    formError.value = 'Next date is required.'
    return
  }
  const body = {
    kind: form.value.kind,
    frequency: form.value.frequency,
    next_date: form.value.next_date,
    active: Boolean(form.value.active),
    payload,
  }
  busy.value = true
  try {
    if (editing.value) await api.put(`/recurring/${form.value.id}`, body)
    else await api.post('/recurring', body)
    dialogOpen.value = false
    notice.value = editing.value ? 'Recurring template updated.' : 'Recurring template created.'
    await load()
  } catch (e) {
    formError.value = e.message
  } finally {
    busy.value = false
  }
}

async function remove() {
  const row = selected.value
  if (!row?.id || busy.value) return
  if (!window.confirm(`Delete recurring ${row.kind || 'transaction'} template #${row.id}?`)) return
  busy.value = true
  error.value = ''
  try {
    await api.del(`/recurring/${row.id}`)
    selectedId.value = null
    notice.value = `Recurring template #${row.id} deleted.`
    await load()
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}

async function runNow() {
  const row = selected.value
  if (!row?.id || busy.value) return
  if (!window.confirm(`Run recurring ${row.kind || 'transaction'} template #${row.id} now?`)) return
  busy.value = true
  error.value = ''
  notice.value = ''
  try {
    const result = await api.post(`/recurring/${row.id}/run`)
    const createdId = result?.invoice?.id ?? result?.bill?.id ?? result?.expense?.id ?? result?.id
    notice.value = createdId
      ? `Template #${row.id} ran successfully — created #${createdId}.`
      : `Template #${row.id} ran successfully.`
    await load()
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}

onMounted(() => {
  loadCustomers()
  load()
})
</script>

<template>
  <QbdWindow title="Recurring Transactions" subtitle="Memorized Templates" icon="recurring">
    <template #toolbar>
      <button class="btn primary" type="button" @click="openNew"><span class="btn-icon">✚</span> New</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" :disabled="!selected || busy" @click="openEdit(selected)">Edit</button>
      <button class="btn" type="button" :disabled="!selected || busy" @click="remove"><span class="btn-icon">✕</span> Delete</button>
      <button class="btn" type="button" :disabled="!selected || busy" title="Run this template now" @click="runNow"><span class="btn-icon">▶</span> Run Now</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" :disabled="busy" @click="load"><span class="btn-icon">↻</span> Refresh</button>
      <span class="toolbar-search"><label for="recurring-search">Search:</label><input id="recurring-search" v-model="search" type="text" placeholder="Find template…" /></span>
    </template>

    <p v-if="error" class="error-bar">{{ error }}</p>
    <p v-if="notice" class="notice">{{ notice }}</p>
    <div class="table-caption">
      <strong>{{ visible.length }}</strong> recurring template(s)
      <span v-if="!templates.length && !error" class="hint">Use New to memorize a repeating transaction.</span>
    </div>
    <div class="table-wrap">
      <table class="data-table">
        <thead>
          <tr><th>Kind</th><th>Summary</th><th>Frequency</th><th>Next Date</th><th class="center">Active</th><th>Last Run</th></tr>
        </thead>
        <tbody>
          <tr
            v-for="(row, index) in visible"
            :key="row.id ?? index"
            :class="{ selected: selectedId === row.id, 'row-link': true }"
            @click="selectedId = row.id"
            @dblclick="openEdit(row)"
          >
            <td><span class="tag">{{ row.kind || 'transaction' }}</span></td>
            <td class="bold">{{ rowSummary(row) }}</td>
            <td>{{ row.frequency || '—' }}</td>
            <td>{{ row.next_date || '—' }}</td>
            <td class="center"><span class="tag" :class="row.active === false ? 'muted' : 'positive'">{{ row.active === false ? 'No' : 'Yes' }}</span></td>
            <td>{{ row.last_run_at || 'Never' }}</td>
          </tr>
          <tr v-if="!visible.length"><td class="center" colspan="6">No recurring templates found.</td></tr>
        </tbody>
      </table>
    </div>

    <QbdDialog
      :title="editing ? 'Edit Recurring Template' : 'New Recurring Template'"
      icon="recurring"
      :open="dialogOpen"
      wide
      @close="dialogOpen = false"
    >
      <form id="recurring-form" class="field-grid" @submit.prevent="save">
        <div class="field">
          <label class="required" for="recurring-kind">Kind:</label>
          <div class="control">
            <select id="recurring-kind" v-model="form.kind">
              <option v-for="kind in kinds" :key="kind" :value="kind">{{ kind }}</option>
            </select>
          </div>
        </div>
        <div class="field">
          <label class="required" for="recurring-frequency">Frequency:</label>
          <div class="control">
            <select id="recurring-frequency" v-model="form.frequency">
              <option v-for="frequency in frequencies" :key="frequency" :value="frequency">{{ frequency }}</option>
            </select>
          </div>
        </div>
        <div class="field">
          <label class="required" for="recurring-next">Next Date:</label>
          <div class="control"><input id="recurring-next" v-model="form.next_date" type="date" required /></div>
        </div>
        <div class="field">
          <label for="recurring-active">Active:</label>
          <div class="control"><input id="recurring-active" v-model="form.active" type="checkbox" /></div>
        </div>
        <div class="field full">
          <label class="required" for="recurring-payload">Payload (JSON):</label>
          <div class="control">
            <textarea id="recurring-payload" v-model="form.payloadText" rows="8" spellcheck="false" style="width: 100%; height: 130px; font-family: monospace" required></textarea>
          </div>
        </div>
      </form>
      <div class="table-caption">
        <button class="btn" type="button" @click="insertExample">Insert {{ form.kind }} example</button>
      </div>
      <div class="hint">
        <div>Payload examples (valid JSON):</div>
        <div v-for="kind in kinds" :key="kind"><strong>{{ kind }}:</strong> {{ exampleLine(kind) }}</div>
      </div>
      <p v-if="formError && dialogOpen" class="error-bar">{{ formError }}</p>
      <template #footer>
        <button class="btn primary" type="submit" form="recurring-form" :disabled="busy">Save &amp; Close</button>
        <button class="btn" type="button" @click="dialogOpen = false">Cancel</button>
      </template>
    </QbdDialog>
  </QbdWindow>
</template>
