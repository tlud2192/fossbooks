<script setup>
import { computed, onMounted, ref } from 'vue'
import { api } from '../api'
import QbdWindow from '../components/QbdWindow.vue'
import QbdDialog from '../components/QbdDialog.vue'
import NavIcon from '../components/NavIcon.vue'
import { downloadCsv } from '../utils/export'

const bankAccounts = ref([])
const reconciliations = ref([])
const detail = ref(null)
const selectedIds = ref([])
const search = ref('')
const loading = ref(false)
const detailLoading = ref(false)
const saving = ref(false)
const clearing = ref(false)
const completing = ref(false)
const error = ref('')
const notice = ref('')
const detailError = ref('')
const detailNotice = ref('')
const dialogOpen = ref(false)
const formError = ref('')

const asArray = (value) => (Array.isArray(value) ? value : [])
const isObject = (value) => Boolean(value) && typeof value === 'object' && !Array.isArray(value)
const num = (value) => Number(value ?? 0) || 0
const money = (value) => `$${num(value).toFixed(2)}`
const text = (value) => (value === '' || value == null ? '—' : String(value))
const today = () => new Date().toISOString().slice(0, 10)
const statusOf = (value) => String(value || 'draft').toLowerCase()

function normalizeList(value, keys = []) {
  if (Array.isArray(value)) return value.filter(isObject)
  if (isObject(value)) {
    for (const key of [...keys, 'rows', 'data', 'items']) {
      if (Array.isArray(value[key])) return value[key].filter(isObject)
    }
  }
  return []
}

function statusClass(status) {
  const value = statusOf(status)
  if (['draft', 'open', 'pending'].includes(value)) return 'draft'
  if (['completed', 'complete', 'closed', 'posted'].includes(value)) return 'paid'
  if (['cancelled', 'canceled', 'void'].includes(value)) return 'overdue'
  return 'sent'
}

function blankForm() {
  return {
    bank_account_id: '',
    statement_date: today(),
    ending_balance: 0,
    notes: '',
  }
}
const form = ref(blankForm())

const isDraft = computed(() => statusOf(detail.value?.status) === 'draft')
const canChange = computed(() => isDraft.value && !clearing.value && !completing.value)
const transactionList = computed(() => asArray(detail.value?.transactions))

const summary = computed(() => {
  const source = isObject(detail.value?.summary) ? detail.value.summary : {}
  const statementBalance = num(source.statement_balance ?? detail.value?.ending_balance)
  const clearedBalance = num(source.cleared_balance)
  return {
    opening_balance: num(source.opening_balance),
    cleared_balance: clearedBalance,
    statement_balance: statementBalance,
    difference: num(source.difference ?? (statementBalance - clearedBalance)),
  }
})
const differenceNonzero = computed(() => Math.abs(summary.value.difference) > 0.005)

const visibleTransactions = computed(() => {
  const query = search.value.trim().toLowerCase()
  if (!query) return transactionList.value
  return transactionList.value.filter((tx) => [
    tx.id, tx.date, tx.type, tx.payee, tx.memo, tx.amount, tx.reconciliation_id,
    tx.cleared ? 'cleared' : 'uncleared',
  ].some((value) => String(value ?? '').toLowerCase().includes(query)))
})

const visibleTotals = computed(() => {
  const rows = visibleTransactions.value
  const cleared = rows.filter((tx) => Boolean(tx.cleared))
  return {
    count: rows.length,
    cleared: cleared.length,
    amount: rows.reduce((sum, tx) => sum + num(tx.amount), 0),
    clearedAmount: cleared.reduce((sum, tx) => sum + num(tx.amount), 0),
  }
})

function bankAccountLabel(id, fallback = '') {
  const match = bankAccounts.value.find((account) => String(account.id) === String(id))
  if (match) return match.name || match.account_name || `Account #${match.id}`
  return fallback || (id === '' || id == null ? '—' : `Account #${id}`)
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    const [bankList, reconciliationList] = await Promise.all([
      api.get('/bank-accounts'),
      api.get('/reconciliations'),
    ])
    bankAccounts.value = normalizeList(bankList, ['bank_accounts', 'accounts'])
    reconciliations.value = normalizeList(reconciliationList, ['reconciliations'])
  } catch (e) {
    error.value = e.message || 'Could not load reconciliations.'
  } finally {
    loading.value = false
  }
}

async function openDetail(record) {
  const id = record?.id ?? record
  if (id == null) return
  selectedIds.value = []
  search.value = ''
  detailError.value = ''
  detailNotice.value = ''
  detailLoading.value = true
  try {
    detail.value = await api.get(`/reconciliations/${id}`)
  } catch (e) {
    detail.value = null
    detailError.value = e.message || 'Could not load the reconciliation.'
  } finally {
    detailLoading.value = false
  }
}

async function refreshDetail() {
  if (!detail.value) return
  detail.value = await api.get(`/reconciliations/${detail.value.id}`)
}

async function refreshDetailWithErrors() {
  detailError.value = ''
  try {
    await refreshDetail()
  } catch (e) {
    detailError.value = e.message || 'Could not refresh the reconciliation.'
  }
}

async function setCleared(action, ids) {
  const target = asArray(ids).map(String)
  if (!detail.value || !target.length || !isDraft.value || clearing.value || completing.value) return false
  clearing.value = true
  detailError.value = ''
  detailNotice.value = ''
  try {
    await api.post(`/reconciliations/${detail.value.id}/${action}`, { ids: target })
    detail.value = await api.get(`/reconciliations/${detail.value.id}`)
    detailNotice.value = `${target.length} transaction${target.length === 1 ? '' : 's'} ${action === 'clear' ? 'marked cleared' : 'marked uncleared'}.`
    return true
  } catch (e) {
    detailError.value = e.message || `Could not ${action} the selected transactions.`
    return false
  } finally {
    clearing.value = false
  }
}

async function toggleTransaction(tx, event) {
  const next = Boolean(event.target.checked)
  const previous = Boolean(tx.cleared)
  const ok = await setCleared(next ? 'clear' : 'unclear', [tx.id])
  if (!ok) event.target.checked = previous
}

function toggleRowSelection(id) {
  const key = String(id)
  selectedIds.value = selectedIds.value.some((value) => String(value) === key)
    ? selectedIds.value.filter((value) => String(value) !== key)
    : [...selectedIds.value, id]
}

async function applySelected(action) {
  if (!selectedIds.value.length) return
  const ok = await setCleared(action, selectedIds.value)
  if (ok) selectedIds.value = []
}

async function completeReconciliation() {
  if (!detail.value || !isDraft.value || differenceNonzero.value || completing.value) return
  completing.value = true
  detailError.value = ''
  detailNotice.value = ''
  try {
    await api.post(`/reconciliations/${detail.value.id}/complete`, {})
    detailNotice.value = 'Reconciliation completed.'
    await Promise.all([refreshDetail(), load()])
  } catch (e) {
    detailError.value = e.message || 'Could not complete the reconciliation.'
  } finally {
    completing.value = false
  }
}

async function removeReconciliation(record) {
  if (!window.confirm(`Delete reconciliation #${record.id}?`)) return
  error.value = ''
  notice.value = ''
  try {
    await api.del(`/reconciliations/${record.id}`)
    if (detail.value && String(detail.value.id) === String(record.id)) {
      detail.value = null
      selectedIds.value = []
    }
    notice.value = `Reconciliation #${record.id} deleted.`
    await load()
  } catch (e) {
    error.value = e.message || 'Could not delete the reconciliation.'
  }
}

function openNew() {
  form.value = blankForm()
  formError.value = ''
  dialogOpen.value = true
}

async function save() {
  if (saving.value) return
  formError.value = ''
  if (!form.value.bank_account_id) {
    formError.value = 'Select a bank account.'
    return
  }
  if (!form.value.statement_date) {
    formError.value = 'Choose a statement date.'
    return
  }
  const endingBalance = Number(form.value.ending_balance)
  if (!Number.isFinite(endingBalance)) {
    formError.value = 'Enter a valid ending balance.'
    return
  }

  saving.value = true
  try {
    const result = await api.post('/reconciliations', {
      bank_account_id: Number(form.value.bank_account_id),
      statement_date: form.value.statement_date,
      ending_balance: endingBalance,
      notes: String(form.value.notes || '').trim(),
    })
    dialogOpen.value = false
    notice.value = `Reconciliation created${result?.id ? ` (#${result.id})` : ''}.`
    await load()
  } catch (e) {
    formError.value = e.message || 'Could not create the reconciliation.'
  } finally {
    saving.value = false
  }
}

function exportDetail() {
  if (!detail.value) return
  downloadCsv(`reconciliation-${detail.value.id}.csv`, [
    { label: 'Date', key: 'date' },
    { label: 'Type', key: 'type' },
    { label: 'Payee', key: 'payee' },
    { label: 'Memo', key: 'memo' },
    { label: 'Amount', key: 'amount' },
    { label: 'Cleared', value: (row) => (row.cleared ? 'Yes' : 'No') },
    { label: 'Reconciliation ID', key: 'reconciliation_id' },
  ], visibleTransactions.value)
}

onMounted(load)
</script>

<template>
  <QbdWindow title="Bank Reconciliation" subtitle="Match the bank statement to the register" icon="banking">
    <template #toolbar>
      <button class="btn primary" type="button" @click="openNew"><span class="btn-icon">✚</span> New Reconciliation</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" :disabled="loading" @click="load"><span class="btn-icon">↻</span> Refresh</button>
    </template>

    <p v-if="error" class="error-bar">{{ error }}</p>
    <p v-if="notice" class="notice">{{ notice }}</p>
    <p v-if="loading" class="hint">Loading reconciliations…</p>

    <section class="detail-card">
      <h3>
        <NavIcon name="banking" :size="14" />
        Reconciliations
        <span class="spacer"></span>
        <span class="tag">{{ reconciliations.length }}</span>
      </h3>
      <div class="table-caption">Select a reconciliation to review its cleared transactions.</div>
      <div class="table-wrap">
        <table class="data-table">
          <thead>
            <tr><th>Statement Date</th><th>Bank Account</th><th class="num">Ending Balance</th><th>Status</th><th class="center">Actions</th></tr>
          </thead>
          <tbody>
            <tr
              v-for="record in reconciliations"
              :key="record.id"
              :class="{ selected: detail && String(detail.id) === String(record.id) }"
            >
              <td>{{ text(record.statement_date) }}</td>
              <td class="bold">{{ record.bank_account_name || bankAccountLabel(record.bank_account_id) }}</td>
              <td class="num">{{ money(record.ending_balance) }}</td>
              <td><span class="status" :class="`status--${statusClass(record.status)}`">{{ statusOf(record.status) }}</span></td>
              <td class="center">
                <button class="btn" type="button" @click="openDetail(record)">Open</button>
                <button class="btn" type="button" @click="removeReconciliation(record)">Delete</button>
              </td>
            </tr>
            <tr v-if="!reconciliations.length && !loading">
              <td class="center" colspan="5">No reconciliations yet. Use New Reconciliation to begin.</td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>

    <p v-if="detailLoading" class="hint">Loading reconciliation details…</p>
    <p v-else-if="!detail && !loading" class="hint">Choose a reconciliation above to review it.</p>

    <section v-if="detail" class="detail-card" style="margin-top: 10px">
      <h3>
        <NavIcon name="accounts" :size="14" />
        Reconciliation #{{ detail.id }} — {{ bankAccountLabel(detail.bank_account_id, detail.bank_account_name) }}
        <span class="spacer"></span>
        <span class="status" :class="`status--${statusClass(detail.status)}`">{{ statusOf(detail.status) }}</span>
        <button
          class="btn primary"
          type="button"
          :disabled="!isDraft || differenceNonzero || clearing || completing"
          @click="completeReconciliation"
        ><span class="btn-icon">✓</span> Complete</button>
      </h3>

      <p v-if="detailError" class="error-bar">{{ detailError }}</p>
      <p v-if="detailNotice" class="notice">{{ detailNotice }}</p>
      <p class="notice">Only draft reconciliations can be changed. Match the cleared balance to the statement balance before completing.</p>

      <div class="detail-row"><span class="label">Statement Date</span><span class="value">{{ text(detail.statement_date) }}</span></div>
      <div class="detail-row"><span class="label">Opening Balance</span><span class="value">{{ money(summary.opening_balance) }}</span></div>
      <div class="detail-row"><span class="label">Statement Balance</span><span class="value">{{ money(summary.statement_balance) }}</span></div>
      <div class="detail-row"><span class="label">Cleared Balance</span><span class="value">{{ money(summary.cleared_balance) }}</span></div>
      <div class="detail-row">
        <span class="label">
          Difference
          <span v-if="differenceNonzero" class="status status--overdue">Out of balance</span>
        </span>
        <span class="value" :class="{ negative: differenceNonzero, bold: differenceNonzero }">{{ money(summary.difference) }}</span>
      </div>
      <div v-if="text(detail.notes) !== '—'" class="detail-row"><span class="label">Notes</span><span class="value">{{ detail.notes }}</span></div>

      <div class="report-toolbar">
        <button class="btn" type="button" :disabled="!canChange || !selectedIds.length" @click="applySelected('clear')"><span class="btn-icon">✓</span> Clear selected</button>
        <button class="btn" type="button" :disabled="!canChange || !selectedIds.length" @click="applySelected('unclear')"><span class="btn-icon">↶</span> Unclear selected</button>
        <span class="hint">{{ selectedIds.length }} row(s) selected for bulk actions</span>
        <button class="btn" type="button" :disabled="detailLoading" @click="refreshDetailWithErrors"><span class="btn-icon">↻</span> Refresh Detail</button>
        <button class="btn" type="button" :disabled="!visibleTransactions.length" @click="exportDetail"><span class="btn-icon">⇩</span> Export CSV</button>
        <span class="toolbar-search"><label for="reconciliation-search">Search:</label><input id="reconciliation-search" v-model="search" type="text" placeholder="Find transaction…" /></span>
      </div>

      <div class="table-caption">
        <strong>{{ visibleTotals.count }}</strong> shown &nbsp;·&nbsp; {{ visibleTotals.cleared }} cleared
        &nbsp;·&nbsp; Total: <strong>{{ money(visibleTotals.amount) }}</strong>
        &nbsp;·&nbsp; Cleared total: <strong>{{ money(visibleTotals.clearedAmount) }}</strong>
      </div>
      <div class="table-wrap">
        <table class="data-table">
          <thead>
            <tr><th class="center">Cleared</th><th>Date</th><th>Type</th><th>Payee</th><th>Memo</th><th class="num">Amount</th></tr>
          </thead>
          <tbody>
            <tr
              v-for="tx in visibleTransactions"
              :key="tx.id"
              :class="{ selected: selectedIds.some((id) => String(id) === String(tx.id)) }"
              @click="toggleRowSelection(tx.id)"
            >
              <td class="center">
                <input
                  type="checkbox"
                  :checked="Boolean(tx.cleared)"
                  :disabled="!canChange"
                  :aria-label="`Cleared on ${tx.date || `transaction ${tx.id}`}`"
                  @click.stop
                  @change="toggleTransaction(tx, $event)"
                />
              </td>
              <td>{{ text(tx.date) }}</td>
              <td><span class="tag">{{ text(tx.type) }}</span></td>
              <td class="bold">{{ text(tx.payee) }}</td>
              <td>{{ text(tx.memo) }}</td>
              <td class="num">{{ money(tx.amount) }}</td>
            </tr>
            <tr v-if="!visibleTransactions.length">
              <td class="center" colspan="6">
                {{ transactionList.length ? 'No transactions match your search.' : 'No transactions in this reconciliation.' }}
              </td>
            </tr>
          </tbody>
          <tfoot v-if="visibleTransactions.length">
            <tr><th colspan="5" class="num">Totals ({{ visibleTotals.count }} shown)</th><th class="num">{{ money(visibleTotals.amount) }}</th></tr>
          </tfoot>
        </table>
      </div>
    </section>
  </QbdWindow>

  <QbdDialog title="New Reconciliation" icon="banking" :open="dialogOpen" @close="dialogOpen = false">
    <form id="reconciliation-form" class="field-grid" @submit.prevent="save">
      <div class="field full">
        <label class="required" for="reconciliation-account">Bank Account:</label>
        <div class="control">
          <select id="reconciliation-account" v-model="form.bank_account_id" required>
            <option value="">— Select account —</option>
            <option v-for="account in bankAccounts" :key="account.id" :value="String(account.id)">
              {{ account.name || account.account_name || `Account #${account.id}` }}
            </option>
          </select>
        </div>
      </div>
      <div class="field">
        <label class="required" for="reconciliation-date">Statement Date:</label>
        <div class="control"><input id="reconciliation-date" v-model="form.statement_date" type="date" required /></div>
      </div>
      <div class="field">
        <label class="required" for="reconciliation-balance">Ending Balance:</label>
        <div class="control"><input id="reconciliation-balance" v-model.number="form.ending_balance" type="number" step="0.01" required /></div>
      </div>
      <div class="field full">
        <label for="reconciliation-notes">Notes:</label>
        <div class="control"><input id="reconciliation-notes" v-model="form.notes" type="text" /></div>
      </div>
    </form>
    <p v-if="formError" class="error-bar">{{ formError }}</p>
    <template #footer>
      <button class="btn primary" type="submit" form="reconciliation-form" :disabled="saving">Save &amp; Close</button>
      <button class="btn" type="button" :disabled="saving" @click="dialogOpen = false">Cancel</button>
    </template>
  </QbdDialog>
</template>
