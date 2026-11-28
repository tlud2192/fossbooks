<script setup>
import { computed, onMounted, ref } from 'vue'
import { api } from '../api'
import QbdWindow from '../components/QbdWindow.vue'
import QbdDialog from '../components/QbdDialog.vue'
import NavIcon from '../components/NavIcon.vue'
import { downloadCsv } from '../utils/export'

const entries = ref([])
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

const today = () => new Date().toISOString().slice(0, 10)
const round = (value) => Math.round((Number(value) || 0) * 100) / 100
const num = (value) => Number(value ?? 0) || 0
const money = (value) => `$${num(value).toFixed(2)}`
const text = (value) => (value === '' || value == null ? '—' : String(value))

const newLine = () => ({ id: null, account_id: '', debit: 0, credit: 0, memo: '' })

function blankForm() {
  return {
    id: null,
    txn_date: today(),
    number: '',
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

const linesOf = (row) => asArray(first(row ?? {}, ['lines', 'items', 'line_items', 'journal_lines']))
const numberOf = (row) => first(row ?? {}, ['number', 'entry_number', 'journal_number', 'doc_number'])
const dateOf = (row) => first(row ?? {}, ['txn_date', 'date', 'transaction_date'])

const accountLabel = (id, fallback = '') => {
  if (fallback !== '') return String(fallback)
  if (id === '' || id == null) return '—'
  const matched = accounts.value.find((account) => String(account.id) === String(id))
  if (!matched) return `Account #${id}`
  const code = first(matched, ['number', 'code'])
  const name = matched.name || matched.account_name || `Account #${matched.id}`
  return code === '' ? name : `${code} — ${name}`
}

const lineAccountId = (line) => String(first(line ?? {}, ['account_id', 'account']) || '')
const lineAccountLabel = (line) => {
  const fallback = first(line ?? {}, ['account_name', 'account_number'])
  return accountLabel(lineAccountId(line), fallback === '' ? '' : fallback)
}
const lineDebit = (line) => num(first(line ?? {}, ['debit', 'debit_amount']))
const lineCredit = (line) => num(first(line ?? {}, ['credit', 'credit_amount']))
const lineMemo = (line) => String(first(line ?? {}, ['memo', 'description']) || '')

const debitsOf = (row) => {
  const direct = first(row ?? {}, ['debits', 'total_debits', 'debit_total'])
  if (direct !== '') return num(direct)
  return round(linesOf(row).reduce((sum, line) => sum + lineDebit(line), 0))
}
const creditsOf = (row) => {
  const direct = first(row ?? {}, ['credits', 'total_credits', 'credit_total'])
  if (direct !== '') return num(direct)
  return round(linesOf(row).reduce((sum, line) => sum + lineCredit(line), 0))
}
const lineCountOf = (row) => {
  const direct = first(row ?? {}, ['line_count'])
  return direct === '' ? linesOf(row).length : num(direct)
}
const balancedOf = (row) => Math.abs(round(debitsOf(row) - creditsOf(row))) < 0.005

const visible = computed(() => {
  const query = search.value.trim().toLowerCase()
  if (!query) return entries.value
  return entries.value.filter((row) => [
    numberOf(row), dateOf(row), first(row ?? {}, ['memo']), debitsOf(row), creditsOf(row), lineCountOf(row),
  ].some((value) => String(value ?? '').toLowerCase().includes(query)))
})

const selected = computed(() => entries.value.find((row) => row.id === selectedId.value) || null)
const listTotals = computed(() => visible.value.reduce((sum, row) => ({
  debits: sum.debits + debitsOf(row),
  credits: sum.credits + creditsOf(row),
}), { debits: 0, credits: 0 }))

const formDebits = computed(() => round(form.value.lines.reduce((sum, line) => sum + lineDebit(line), 0)))
const formCredits = computed(() => round(form.value.lines.reduce((sum, line) => sum + lineCredit(line), 0)))
const difference = computed(() => round(formDebits.value - formCredits.value))
const balanced = computed(() => Math.abs(difference.value) < 0.005)
const editing = computed(() => Boolean(form.value.id))
const canSave = computed(() => form.value.lines.length > 0 && balanced.value)

function onDebitInput(line) {
  if (lineDebit(line) > 0 && lineCredit(line) > 0) line.credit = 0
}

function onCreditInput(line) {
  if (lineCredit(line) > 0 && lineDebit(line) > 0) line.debit = 0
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
  return (source.length ? source : [newLine()]).map((line) => ({
    id: line?.id ?? null,
    account_id: lineAccountId(line),
    debit: lineDebit(line),
    credit: lineCredit(line),
    memo: lineMemo(line),
  }))
}

async function load() {
  error.value = ''
  busy.value = true
  loading.value = true
  try {
    const [entryList, accountList] = await Promise.all([
      api.get('/journal-entries'),
      api.get('/accounts').catch(() => []),
    ])
    entries.value = asArray(entryList)
    accounts.value = asArray(accountList)
    if (!entries.value.some((row) => row.id === selectedId.value)) selectedId.value = null
  } catch (e) {
    error.value = e.message || 'Could not load journal entries.'
  } finally {
    busy.value = false
    loading.value = false
  }
}

async function fetchDetail(row) {
  try {
    const result = await api.get(`/journal-entries/${row.id}`)
    return detailOf(result, ['journal_entry', 'entry', 'record', 'data']) || row
  } catch (e) {
    error.value = e.message || 'Could not load the journal entry details.'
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
    const payload = {
      account_id: Number(line.account_id),
      debit: lineDebit(line),
      credit: lineCredit(line),
      memo: String(line.memo ?? '').trim(),
    }
    if (line.id) payload.id = line.id
    return payload
  })
}

async function save() {
  if (saving.value) return
  formError.value = ''
  if (!form.value.txn_date) {
    formError.value = 'Choose a transaction date.'
    return
  }
  if (!form.value.lines.length) {
    formError.value = 'Add at least one journal line.'
    return
  }
  if (!balanced.value) {
    formError.value = `Debits and credits must match. Difference: ${money(difference)}.`
    return
  }
  const lines = payloadLines()
  if (lines.some((line) => !Number.isFinite(line.account_id) || !line.account_id)) {
    formError.value = 'Every line needs an account.'
    return
  }
  if (lines.some((line) => (line.debit > 0) === (line.credit > 0))) {
    formError.value = 'Every line needs either a debit or a credit, not both and not neither.'
    return
  }

  const payload = {
    txn_date: form.value.txn_date,
    number: String(form.value.number ?? '').trim(),
    memo: String(form.value.memo ?? '').trim(),
    debits: formDebits.value,
    credits: formCredits.value,
    lines,
  }
  if (form.value.id) payload.id = Number(form.value.id)

  saving.value = true
  try {
    if (editing.value) await api.put(`/journal-entries/${form.value.id}`, payload)
    else await api.post('/journal-entries', payload)
    dialogOpen.value = false
    notice.value = `Journal entry${payload.number ? ` ${payload.number}` : ''} saved.`
    await load()
  } catch (e) {
    formError.value = e.message || 'Could not save the journal entry.'
  } finally {
    saving.value = false
  }
}

async function remove() {
  const row = selected.value
  if (!row?.id || busy.value) return
  if (!window.confirm(`Delete journal entry ${text(numberOf(row))}?`)) return
  notice.value = ''
  error.value = ''
  busy.value = true
  try {
    await api.del(`/journal-entries/${row.id}`)
    selectedId.value = null
    notice.value = 'Journal entry deleted.'
    await load()
  } catch (e) {
    error.value = e.message || 'Could not delete the journal entry.'
  } finally {
    busy.value = false
  }
}

function exportList() {
  downloadCsv('journal-entries.csv', [
    { label: 'Number', value: numberOf },
    { label: 'Date', value: dateOf },
    { label: 'Memo', value: (row) => first(row ?? {}, ['memo']) },
    { label: 'Debits', value: debitsOf },
    { label: 'Credits', value: creditsOf },
    { label: 'Balanced', value: (row) => (balancedOf(row) ? 'Yes' : 'No') },
    { label: 'Lines', value: lineCountOf },
  ], visible.value)
}

onMounted(load)
</script>

<template>
  <QbdWindow title="Journal Entries" subtitle="Make General Journal Entries" icon="accounts">
    <template #toolbar>
      <button class="btn primary" type="button" :disabled="busy" @click="openNew"><span class="btn-icon">✚</span> New</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" :disabled="!selected || busy" @click="openEdit(selected)">Edit</button>
      <button class="btn" type="button" :disabled="!selected || busy" @click="openView(selected)">View</button>
      <button class="btn" type="button" :disabled="!selected || busy" @click="remove"><span class="btn-icon">✕</span> Delete</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" :disabled="busy" @click="load"><span class="btn-icon">↻</span> Refresh</button>
      <button class="btn" type="button" @click="exportList"><span class="btn-icon">⇩</span> Export CSV</button>
      <span class="toolbar-search"><label for="journal-search">Search:</label><input id="journal-search" v-model="search" type="text" placeholder="Find entry…" /></span>
    </template>

    <p v-if="error" class="error-bar">{{ error }}</p>
    <p v-if="notice" class="notice">{{ notice }}</p>
    <p v-if="loading" class="hint">Loading journal entries…</p>
    <div class="table-caption">
      <strong>{{ visible.length }}</strong> entry(ies) &nbsp;·&nbsp; Debits: <strong>{{ money(listTotals.debits) }}</strong>
      &nbsp;·&nbsp; Credits: <strong>{{ money(listTotals.credits) }}</strong>
      <span v-if="!entries.length && !loading && !error" class="hint">Use New to create the first journal entry.</span>
    </div>
    <div class="table-wrap">
      <table class="data-table">
        <thead>
          <tr>
            <th class="center">#</th><th>Number</th><th>Date</th><th>Memo</th>
            <th class="num">Debits</th><th class="num">Credits</th><th class="center">Balanced</th><th class="center">Lines</th>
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
            <td>{{ text(first(row, ['memo'])) }}</td>
            <td class="num">{{ money(debitsOf(row)) }}</td>
            <td class="num">{{ money(creditsOf(row)) }}</td>
            <td class="center">
              <span class="status" :class="balancedOf(row) ? 'status--paid' : 'status--overdue'">
                {{ balancedOf(row) ? 'Balanced' : 'Out of balance' }}
              </span>
            </td>
            <td class="center">{{ lineCountOf(row) }}</td>
          </tr>
          <tr v-if="!visible.length">
            <td class="center" colspan="8">
              {{ entries.length ? 'No journal entries match your search.' : 'No journal entries found.' }}
            </td>
          </tr>
        </tbody>
        <tfoot v-if="visible.length">
          <tr>
            <th colspan="4" class="num">Total</th>
            <th class="num">{{ money(listTotals.debits) }}</th>
            <th class="num">{{ money(listTotals.credits) }}</th>
            <th></th><th></th>
          </tr>
        </tfoot>
      </table>
    </div>

    <QbdDialog
      :title="editing ? 'Edit Journal Entry' : 'New Journal Entry'"
      icon="accounts"
      :open="dialogOpen"
      wide
      @close="dialogOpen = false"
    >
      <form id="journal-entry-form" class="field-grid" @submit.prevent="save">
        <div class="field">
          <label class="required" for="je-date">Date:</label>
          <div class="control"><input id="je-date" v-model="form.txn_date" type="date" required /></div>
        </div>
        <div class="field">
          <label for="je-number">Number:</label>
          <div class="control"><input id="je-number" v-model="form.number" type="text" /></div>
        </div>
        <div class="field full">
          <label for="je-memo">Memo:</label>
          <div class="control"><input id="je-memo" v-model="form.memo" type="text" /></div>
        </div>
      </form>

      <div class="table-caption">
        <strong>Entry Lines</strong>
        <button class="btn" type="button" :disabled="saving" @click="addLine"><span class="btn-icon">✚</span> Add Line</button>
      </div>
      <div class="table-wrap">
        <table class="line-items">
          <thead>
            <tr>
              <th>Account</th><th class="num">Debit</th><th class="num">Credit</th><th>Memo</th><th class="center">Remove</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(line, index) in form.lines" :key="index">
              <td>
                <select v-model="line.account_id" :aria-label="`Account for line ${index + 1}`">
                  <option value="">— Select account —</option>
                  <option v-for="account in accounts" :key="account.id" :value="String(account.id)">
                    {{ accountLabel(account.id) }}
                  </option>
                </select>
              </td>
              <td class="num"><input v-model.number="line.debit" type="number" min="0" step="0.01" :aria-label="`Debit for line ${index + 1}`" @input="onDebitInput(line)" /></td>
              <td class="num"><input v-model.number="line.credit" type="number" min="0" step="0.01" :aria-label="`Credit for line ${index + 1}`" @input="onCreditInput(line)" /></td>
              <td><input v-model="line.memo" type="text" :aria-label="`Memo for line ${index + 1}`" /></td>
              <td class="center"><button class="row-remove" type="button" title="Remove line" :disabled="saving" @click="removeLine(index)">✕</button></td>
            </tr>
            <tr v-if="!form.lines.length"><td class="center" colspan="5">No lines. Use Add Line to add one.</td></tr>
          </tbody>
          <tfoot>
            <tr>
              <th class="num">Totals</th>
              <th class="num">{{ money(formDebits) }}</th>
              <th class="num">{{ money(formCredits) }}</th>
              <th class="num">Difference</th>
              <th class="num" :class="{ negative: !balanced }">{{ money(difference) }}</th>
            </tr>
          </tfoot>
        </table>
      </div>
      <p v-if="balanced && form.lines.length" class="notice">Entry is balanced. You can save it.</p>
      <p v-else class="hint">Enter at least one line with an account, and make debits equal credits before saving.</p>
      <p v-if="formError && dialogOpen" class="error-bar">{{ formError }}</p>
      <template #footer>
        <button class="btn primary" type="submit" form="journal-entry-form" :disabled="saving || !canSave">Save &amp; Close</button>
        <button class="btn" type="button" :disabled="saving" @click="dialogOpen = false">Cancel</button>
      </template>
    </QbdDialog>

    <QbdDialog title="Journal Entry Detail" icon="accounts" :open="viewOpen" wide @close="viewOpen = false">
      <section v-if="viewRecord" class="detail-card">
        <h3>
          <NavIcon name="accounts" :size="14" />
          Journal Entry {{ text(numberOf(viewRecord)) }}
        </h3>
        <div class="detail-row"><span class="label">Date</span><span class="value">{{ text(dateOf(viewRecord)) }}</span></div>
        <div class="detail-row"><span class="label">Memo</span><span class="value">{{ text(first(viewRecord, ['memo'])) }}</span></div>
        <div class="detail-row"><span class="label">Debits / Credits</span><span class="value">{{ money(debitsOf(viewRecord)) }} / {{ money(creditsOf(viewRecord)) }}</span></div>
        <div class="table-wrap">
          <table class="report-table">
            <thead>
              <tr><th>Account</th><th>Memo</th><th class="num">Debit</th><th class="num">Credit</th></tr>
            </thead>
            <tbody>
              <tr v-for="(line, index) in linesOf(viewRecord)" :key="index">
                <td>{{ lineAccountLabel(line) }}</td>
                <td>{{ text(lineMemo(line)) }}</td>
                <td class="num">{{ money(lineDebit(line)) }}</td>
                <td class="num">{{ money(lineCredit(line)) }}</td>
              </tr>
              <tr v-if="!linesOf(viewRecord).length"><td class="center" colspan="4">No lines recorded.</td></tr>
            </tbody>
            <tfoot class="total">
              <tr>
                <td colspan="2" class="num">Total</td>
                <td class="num">{{ money(debitsOf(viewRecord)) }}</td>
                <td class="num">{{ money(creditsOf(viewRecord)) }}</td>
              </tr>
            </tfoot>
          </table>
        </div>
      </section>
      <p v-else class="notice">Select a journal entry to view its details.</p>
      <template #footer>
        <button class="btn" type="button" @click="viewOpen = false">Close</button>
      </template>
    </QbdDialog>
  </QbdWindow>
</template>
