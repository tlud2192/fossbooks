<script setup>
import { computed, onMounted, ref } from 'vue'
import { api } from '../api'
import QbdWindow from '../components/QbdWindow.vue'
import QbdDialog from '../components/QbdDialog.vue'
import NavIcon from '../components/NavIcon.vue'
import { downloadCsv } from '../utils/export'

const connections = ref([])
const bankAccounts = ref([])
const accounts = ref([])
const stagedRows = ref([])
const registerTransactions = ref([])

const connectionSearch = ref('')
const rowSearch = ref('')
const selectedId = ref(null)
const selectedRowId = ref(null)

const error = ref('')
const notice = ref('')
const loading = ref(false)
const saving = ref(false)

const connectionDialog = ref(false)
const connectionEditingId = ref(null)
const connectionForm = ref(blankConnection())
const connectionError = ref('')

const importDialog = ref(false)
const importContent = ref('')
const importError = ref('')
const importNotice = ref('')
const importing = ref(false)

const addDialog = ref(false)
const addRowId = ref(null)
const addForm = ref(blankAdd())
const addError = ref('')
const adding = ref(false)

const matchDialog = ref(false)
const matchRowId = ref(null)
const matchForm = ref({ bank_transaction_id: '' })
const matchError = ref('')
const matchLoading = ref(false)
const matching = ref(false)

const CONNECTION_STATUSES = ['connected', 'disconnected']
const ROW_STATUSES = ['new', 'added', 'matched', 'ignored']
const TRANSACTION_TYPES = ['deposit', 'check', 'transfer', 'adjustment']
const EXAMPLE_CSV = [
  'date,payee,memo,amount,type',
  '2026-01-05,Coffee Shop,"Weekly coffee",-4.75,debit',
  '2026-01-06,Employer Inc,"Paycheck",1250.00,credit',
  '2026-01-07,Office Supply Store,"Printer paper",-32.99,debit',
].join('\n')

function blankConnection() {
  return {
    name: '',
    institution: '',
    bank_account_id: '',
    account_mask: '',
    status: 'connected',
  }
}

function blankAdd() {
  return {
    bank_account_id: '',
    type: 'deposit',
    account_id: '',
    cleared: false,
  }
}

const asArray = (value) => {
  if (Array.isArray(value)) return value
  if (!value || typeof value !== 'object') return []
  for (const key of ['items', 'results', 'rows', 'transactions', 'connections', 'data']) {
    if (Array.isArray(value[key])) return value[key]
  }
  return value.data && typeof value.data === 'object' ? asArray(value.data) : []
}
const toId = (value) => (value === '' || value == null ? null : Number(value))
const money = (value) => `$${Number(value ?? 0).toFixed(2)}`
const text = (value) => (value === '' || value == null ? '—' : String(value))
const connectionStatus = (value) => (CONNECTION_STATUSES.includes(value) ? value : 'disconnected')
const rowStatus = (value) => (ROW_STATUSES.includes(value) ? value : 'new')
const accountLabel = (account) =>
  account ? (account.name || account.code ? `${account.code ? `${account.code} — ` : ''}${account.name || ''}` : `#${account.id}`) : '—'
const bankAccountLabel = (id) => {
  if (id === '' || id == null) return '—'
  const match = bankAccounts.value.find((item) => String(item.id) === String(id))
  return match ? accountLabel(match) : `#${id}`
}
const timestamp = (value) => {
  if (!value) return '—'
  return String(value).replace('T', ' ').slice(0, 16)
}
const registerLabel = (tx) =>
  `${tx?.date || '—'} · ${tx?.payee || tx?.memo || '—'} · ${money(tx?.amount)}`

const selected = computed(() =>
  connections.value.find((item) => String(item.id) === String(selectedId.value)) || null,
)
const visibleConnections = computed(() => {
  const query = connectionSearch.value.trim().toLowerCase()
  if (!query) return connections.value
  return connections.value.filter((item) =>
    [item.name, item.institution, item.account_mask, connectionStatus(item.status), bankAccountLabel(item.bank_account_id)]
      .some((value) => String(value ?? '').toLowerCase().includes(query)),
  )
})
const visibleRows = computed(() => {
  const query = rowSearch.value.trim().toLowerCase()
  if (!query) return stagedRows.value
  return stagedRows.value.filter((row) =>
    [row.id, row.external_id, row.date, row.payee, row.memo, row.amount, row.type, rowStatus(row.status)]
      .some((value) => String(value ?? '').toLowerCase().includes(query)),
  )
})
const newRows = computed(() => visibleRows.value.filter((row) => rowStatus(row.status) === 'new'))
const newTotal = computed(() => newRows.value.reduce((sum, row) => sum + Number(row.amount ?? 0), 0))
const allTotal = computed(() => visibleRows.value.reduce((sum, row) => sum + Number(row.amount ?? 0), 0))
const addRow = computed(() => stagedRows.value.find((row) => String(row.id) === String(addRowId.value)) || null)
const matchRow = computed(() => stagedRows.value.find((row) => String(row.id) === String(matchRowId.value)) || null)

function normalizeImportResult(result) {
  const root = result && typeof result === 'object' && !Array.isArray(result) && result.data && typeof result.data === 'object'
    ? result.data
    : result
  if (Array.isArray(root)) return { imported: root.length, duplicates: 0, rows: root }
  const rows = asArray(root?.rows ?? root?.transactions)
  const imported = Number(root?.imported ?? rows.length)
  const duplicates = Number(root?.duplicates ?? 0)
  return {
    imported: Number.isFinite(imported) ? imported : 0,
    duplicates: Number.isFinite(duplicates) ? duplicates : 0,
    rows,
  }
}

async function loadRows() {
  if (selectedId.value == null) {
    stagedRows.value = []
    selectedRowId.value = null
    return
  }
  try {
    const result = await api.get(`/bank-feeds/${selectedId.value}/transactions`)
    stagedRows.value = asArray(result)
    if (!stagedRows.value.some((row) => String(row.id) === String(selectedRowId.value))) selectedRowId.value = null
  } catch (e) {
    error.value = e.message || 'Could not load staged transactions.'
  }
}

async function load() {
  error.value = ''
  loading.value = true
  try {
    const [feedList, bankList, accountList] = await Promise.all([
      api.get('/bank-feeds'),
      api.get('/bank-accounts'),
      api.get('/accounts'),
    ])
    connections.value = asArray(feedList)
    bankAccounts.value = asArray(bankList)
    accounts.value = asArray(accountList)
    if (!connections.value.some((item) => String(item.id) === String(selectedId.value))) {
      selectedId.value = null
      selectedRowId.value = null
      stagedRows.value = []
    }
    if (selectedId.value != null) await loadRows()
  } catch (e) {
    error.value = e.message || 'Could not load bank feeds.'
  } finally {
    loading.value = false
  }
}

function selectConnection(connection) {
  if (selectedId.value === connection.id) return
  selectedId.value = connection.id
  selectedRowId.value = null
  rowSearch.value = ''
  notice.value = ''
  loadRows()
}

function openConnectionDialog(connection = null) {
  notice.value = ''
  connectionError.value = ''
  connectionEditingId.value = connection?.id ?? null
  connectionForm.value = connection
    ? {
        name: connection.name || '',
        institution: connection.institution || '',
        bank_account_id: connection.bank_account_id == null ? '' : String(connection.bank_account_id),
        account_mask: connection.account_mask || '',
        status: connectionStatus(connection.status),
      }
    : blankConnection()
  connectionDialog.value = true
}

async function saveConnection() {
  if (saving.value) return
  connectionError.value = ''
  const name = String(connectionForm.value.name || '').trim()
  if (!name) {
    connectionError.value = 'Enter a connection name.'
    return
  }
  saving.value = true
  const payload = {
    name,
    institution: String(connectionForm.value.institution || '').trim(),
    bank_account_id: toId(connectionForm.value.bank_account_id),
    account_mask: String(connectionForm.value.account_mask || '').trim(),
    status: connectionStatus(connectionForm.value.status),
  }
  try {
    if (connectionEditingId.value != null) await api.put(`/bank-feeds/${connectionEditingId.value}`, payload)
    else await api.post('/bank-feeds', payload)
    connectionDialog.value = false
    await load()
    notice.value = connectionEditingId.value != null ? 'Connection updated.' : 'Connection created.'
  } catch (e) {
    connectionError.value = e.message || 'Could not save the connection.'
  } finally {
    saving.value = false
  }
}

async function deleteConnection() {
  const connection = selected.value
  if (!connection) return
  if (!window.confirm(`Delete bank feed connection "${connection.name || `#${connection.id}`}"?`)) return
  error.value = ''
  try {
    await api.del(`/bank-feeds/${connection.id}`)
    selectedId.value = null
    selectedRowId.value = null
    stagedRows.value = []
    await load()
    notice.value = 'Connection deleted.'
  } catch (e) {
    error.value = e.message || 'Could not delete the connection.'
  }
}

function openImportDialog() {
  if (!selected.value) return
  importContent.value = ''
  importError.value = ''
  importNotice.value = ''
  importDialog.value = true
}

function fillExampleCsv() {
  importContent.value = EXAMPLE_CSV
  importError.value = ''
  importNotice.value = ''
}

async function runImport() {
  if (importing.value || !selected.value) return
  const content = String(importContent.value || '').trim()
  if (!content) {
    importError.value = 'Paste OFX or CSV content first, or insert the example CSV.'
    return
  }
  importing.value = true
  importError.value = ''
  importNotice.value = ''
  try {
    const result = await api.post(`/bank-feeds/${selected.value.id}/download`, { content })
    const summary = normalizeImportResult(result)
    importNotice.value = `Imported ${summary.imported} transaction(s); ${summary.duplicates} duplicate(s) skipped.`
    notice.value = importNotice.value
    await load()
  } catch (e) {
    importError.value = e.message || 'Could not import the downloaded transactions.'
  } finally {
    importing.value = false
  }
}

function openAddDialog(row) {
  if (!row) return
  notice.value = ''
  addRowId.value = row.id
  const preferred = selected.value?.bank_account_id ?? bankAccounts.value[0]?.id ?? ''
  addForm.value = {
    bank_account_id: preferred === '' || preferred == null ? '' : String(preferred),
    type: Number(row.amount ?? 0) >= 0 ? 'deposit' : 'check',
    account_id: '',
    cleared: false,
  }
  addError.value = ''
  addDialog.value = true
}

async function saveAdd() {
  if (adding.value) return
  addError.value = ''
  if (addForm.value.bank_account_id === '') {
    addError.value = 'Choose a bank account for the register.'
    return
  }
  adding.value = true
  try {
    await api.post(`/bank-feeds/transactions/${addRowId.value}/add`, {
      bank_account_id: toId(addForm.value.bank_account_id),
      type: addForm.value.type,
      account_id: toId(addForm.value.account_id),
      cleared: Boolean(addForm.value.cleared),
    })
    addDialog.value = false
    notice.value = 'Transaction added to the register.'
    await loadRows()
  } catch (e) {
    addError.value = e.message || 'Could not add the transaction to the register.'
  } finally {
    adding.value = false
  }
}

async function openMatchDialog(row) {
  if (!row) return
  notice.value = ''
  matchRowId.value = row.id
  matchForm.value = { bank_transaction_id: '' }
  matchError.value = ''
  registerTransactions.value = []
  matchLoading.value = true
  matchDialog.value = true
  try {
    const accountId = selected.value?.bank_account_id
    const path = accountId === '' || accountId == null
      ? '/bank-transactions'
      : `/bank-transactions?bank_account_id=${encodeURIComponent(accountId)}`
    registerTransactions.value = asArray(await api.get(path))
    if (!registerTransactions.value.length) matchError.value = 'No register transactions found for this bank account.'
  } catch (e) {
    matchError.value = e.message || 'Could not load register transactions.'
  } finally {
    matchLoading.value = false
  }
}

async function saveMatch() {
  if (matching.value) return
  matchError.value = ''
  if (matchForm.value.bank_transaction_id === '') {
    matchError.value = 'Choose a register transaction to match.'
    return
  }
  matching.value = true
  try {
    await api.post(`/bank-feeds/transactions/${matchRowId.value}/match`, {
      bank_transaction_id: toId(matchForm.value.bank_transaction_id),
    })
    matchDialog.value = false
    notice.value = 'Transaction matched to the register.'
    await loadRows()
  } catch (e) {
    matchError.value = e.message || 'Could not match the transaction.'
  } finally {
    matching.value = false
  }
}

async function ignoreRow(row) {
  if (!row) return
  error.value = ''
  try {
    await api.post(`/bank-feeds/transactions/${row.id}/ignore`)
    selectedRowId.value = null
    notice.value = 'Transaction ignored.'
    await loadRows()
  } catch (e) {
    error.value = e.message || 'Could not ignore the transaction.'
  }
}

async function deleteRow(row) {
  if (!row) return
  if (!window.confirm(`Delete staged transaction ${row.date || ''} ${row.payee || ''}?`.trim())) return
  error.value = ''
  try {
    await api.del(`/bank-feeds/transactions/${row.id}`)
    selectedRowId.value = null
    notice.value = 'Staged transaction deleted.'
    await loadRows()
  } catch (e) {
    error.value = e.message || 'Could not delete the staged transaction.'
  }
}

function exportRows() {
  downloadCsv(`bank-feeds-${selectedId.value || 'all'}.csv`, [
    { label: 'Date', key: 'date' },
    { label: 'Payee', key: 'payee' },
    { label: 'Memo', key: 'memo' },
    { label: 'Type', key: 'type' },
    { label: 'Status', value: (row) => rowStatus(row.status) },
    { label: 'Amount', key: 'amount' },
    { label: 'External ID', key: 'external_id' },
  ], visibleRows.value)
}

onMounted(load)
</script>

<template>
  <QbdWindow title="Bank Feeds" subtitle="Download &amp; Match Transactions" icon="banking">
    <template #toolbar>
      <button class="btn primary" type="button" @click="openConnectionDialog()"><span class="btn-icon">✚</span> New Connection</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" :disabled="!selected" @click="openConnectionDialog(selected)">Edit</button>
      <button class="btn" type="button" :disabled="!selected" @click="deleteConnection"><span class="btn-icon">✕</span> Delete</button>
      <button class="btn" type="button" :disabled="!selected" @click="openImportDialog"><span class="btn-icon">⇩</span> Download / Import</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" @click="load"><span class="btn-icon">↻</span> Refresh</button>
      <button class="btn" type="button" :disabled="!visibleRows.length" @click="exportRows"><span class="btn-icon">⇩</span> Export CSV</button>
      <span class="toolbar-search"><label for="feed-search">Connections:</label><input id="feed-search" v-model="connectionSearch" type="text" placeholder="Find connection…" /></span>
    </template>

    <p v-if="error" class="error-bar">{{ error }}</p>
    <p v-if="notice" class="notice">{{ notice }}</p>
    <p v-if="loading" class="hint">Loading bank feeds…</p>

    <section class="detail-card">
      <h3>
        <NavIcon name="banking" :size="14" />
        Connections
        <span class="spacer"></span>
        <span class="tag">{{ visibleConnections.length }}</span>
      </h3>
      <div class="table-caption">
        Online bank feed connections &nbsp;·&nbsp; Select one to review staged transactions.
        <span v-if="!connections.length && !loading" class="hint">Use New Connection to link a bank account.</span>
      </div>
      <div class="table-wrap">
        <table class="data-table">
          <thead>
            <tr><th>Connection</th><th>Institution</th><th>Bank Account</th><th>Mask</th><th>Status</th><th>Last Sync</th></tr>
          </thead>
          <tbody>
            <tr
              v-for="connection in visibleConnections"
              :key="connection.id"
              :class="{ selected: selected && String(selected.id) === String(connection.id) }"
              @click="selectConnection(connection)"
            >
              <td class="bold clickable">{{ connection.name || '—' }}</td>
              <td>{{ text(connection.institution) }}</td>
              <td>{{ bankAccountLabel(connection.bank_account_id) }}</td>
              <td>{{ text(connection.account_mask) }}</td>
              <td><span class="status" :class="`status--${connectionStatus(connection.status)}`">{{ connectionStatus(connection.status) }}</span></td>
              <td>{{ timestamp(connection.last_sync_at) }}</td>
            </tr>
            <tr v-if="!visibleConnections.length">
              <td class="center" colspan="6">
                {{ connections.length ? 'No connections match your search.' : 'No bank feed connections yet. Create one to start downloading transactions.' }}
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>

    <section class="detail-card">
      <h3>
        <NavIcon name="accounts" :size="14" />
        Staged Transactions
        <span class="spacer"></span>
        <span class="tag">{{ selected ? selected.name || `#${selected.id}` : 'No connection selected' }}</span>
      </h3>
      <div class="report-toolbar">
        <span class="toolbar-search"><label for="staged-search">Search:</label><input id="staged-search" v-model="rowSearch" type="text" placeholder="Find staged transaction…" /></span>
        <span class="hint">{{ visibleRows.length }} shown &nbsp;·&nbsp; {{ newRows.length }} new &nbsp;·&nbsp; Total {{ money(allTotal) }}</span>
      </div>
      <div v-if="!selected" class="empty-state">Select a connection above to view its downloaded transactions.</div>
      <div v-else-if="!stagedRows.length && !loading" class="empty-state">
        No staged transactions. Use Download / Import to paste OFX or CSV content, or insert the example CSV to try it out.
      </div>
      <div v-else class="table-wrap">
        <table class="data-table">
          <thead>
            <tr>
              <th>Date</th><th>Payee</th><th>Memo</th><th>Type</th><th>Status</th>
              <th class="num">Amount</th><th>External ID</th><th class="center">Actions</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="row in visibleRows"
              :key="row.id"
              :class="{ selected: selectedRowId && String(selectedRowId) === String(row.id) }"
              @click="selectedRowId = row.id"
            >
              <td>{{ row.date || '—' }}</td>
              <td class="bold">{{ row.payee || '—' }}</td>
              <td>{{ row.memo || '—' }}</td>
              <td><span class="tag">{{ row.type || '—' }}</span></td>
              <td><span class="status" :class="`status--${rowStatus(row.status)}`">{{ rowStatus(row.status) }}</span></td>
              <td class="num" :class="{ negative: Number(row.amount ?? 0) < 0 }">{{ money(row.amount) }}</td>
              <td>{{ text(row.external_id) }}</td>
              <td class="center">
                <button class="btn" type="button" :disabled="rowStatus(row.status) !== 'new'" @click.stop="openAddDialog(row)">Add to Register</button>
                <button class="btn" type="button" :disabled="rowStatus(row.status) !== 'new'" @click.stop="openMatchDialog(row)">Match</button>
                <button class="btn" type="button" :disabled="rowStatus(row.status) !== 'new'" @click.stop="ignoreRow(row)">Ignore</button>
                <button class="btn" type="button" @click.stop="deleteRow(row)">Delete</button>
              </td>
            </tr>
            <tr v-if="!visibleRows.length"><td class="center" colspan="8">No staged transactions match your search.</td></tr>
          </tbody>
          <tfoot v-if="visibleRows.length">
            <tr>
              <th colspan="5" class="num">New ({{ newRows.length }})</th>
              <th class="num">{{ money(newTotal) }}</th>
              <th colspan="2" class="num">All: {{ money(allTotal) }}</th>
            </tr>
          </tfoot>
        </table>
      </div>
    </section>
  </QbdWindow>

  <QbdDialog
    :title="connectionEditingId != null ? 'Edit Bank Feed Connection' : 'New Bank Feed Connection'"
    icon="banking"
    :open="connectionDialog"
    @close="connectionDialog = false"
  >
    <form id="feed-connection-form" class="field-grid" @submit.prevent="saveConnection">
      <div class="field full">
        <label class="required" for="feed-name">Connection Name:</label>
        <div class="control"><input id="feed-name" v-model="connectionForm.name" type="text" required /></div>
      </div>
      <div class="field">
        <label for="feed-institution">Institution:</label>
        <div class="control"><input id="feed-institution" v-model="connectionForm.institution" type="text" /></div>
      </div>
      <div class="field">
        <label for="feed-mask">Account Mask:</label>
        <div class="control"><input id="feed-mask" v-model="connectionForm.account_mask" type="text" placeholder="e.g. 1234" /></div>
      </div>
      <div class="field">
        <label for="feed-bank-account">Bank Account:</label>
        <div class="control">
          <select id="feed-bank-account" v-model="connectionForm.bank_account_id">
            <option value="">— None —</option>
            <option v-for="account in bankAccounts" :key="account.id" :value="String(account.id)">{{ accountLabel(account) }}</option>
          </select>
        </div>
      </div>
      <div class="field">
        <label for="feed-status">Status:</label>
        <div class="control">
          <select id="feed-status" v-model="connectionForm.status">
            <option v-for="status in CONNECTION_STATUSES" :key="status" :value="status">{{ status }}</option>
          </select>
        </div>
      </div>
      <div v-if="connectionEditingId != null" class="field full">
        <label for="feed-last-sync">Last Sync:</label>
        <div class="control">
          <input
            id="feed-last-sync"
            :value="timestamp(connections.find((item) => String(item.id) === String(connectionEditingId))?.last_sync_at)"
            type="text"
            readonly
          />
        </div>
      </div>
    </form>
    <p v-if="connectionError" class="error-bar">{{ connectionError }}</p>
    <p v-if="!bankAccounts.length" class="notice">
      No bank accounts yet. <RouterLink to="/banking">Create a bank account</RouterLink> to link this feed to a register.
    </p>
    <template #footer>
      <button class="btn primary" type="submit" form="feed-connection-form" :disabled="saving">Save &amp; Close</button>
      <button class="btn" type="button" @click="connectionDialog = false">Cancel</button>
    </template>
  </QbdDialog>

  <QbdDialog
    :title="`Download Transactions — ${selected?.name || 'Connection'}`"
    icon="banking"
    :open="importDialog"
    wide
    @close="importDialog = false"
  >
    <form id="feed-import-form" @submit.prevent="runImport">
      <p class="hint">
        Paste OFX or CSV text from your bank. CSV should include a header row:
        <strong>date,payee,memo,amount,type</strong>.
      </p>
      <div class="field full">
        <label for="feed-content">File Content:</label>
        <div class="control">
          <textarea id="feed-content" v-model="importContent" rows="12" placeholder="Paste OFX or CSV content here…"></textarea>
        </div>
      </div>
      <div class="report-toolbar">
        <button class="btn" type="button" @click="fillExampleCsv"><span class="btn-icon">✎</span> Example CSV</button>
        <button class="btn" type="button" :disabled="!importContent" @click="importContent = ''; importError = ''; importNotice = ''">Clear</button>
      </div>
    </form>
    <p v-if="importError" class="error-bar">{{ importError }}</p>
    <p v-if="importNotice" class="notice">{{ importNotice }}</p>
    <template #footer>
      <button class="btn primary" type="submit" form="feed-import-form" :disabled="importing">Import</button>
      <button class="btn" type="button" :disabled="importing" @click="importDialog = false">Close</button>
    </template>
  </QbdDialog>

  <QbdDialog title="Add to Register" icon="banking" :open="addDialog" @close="addDialog = false">
    <form id="feed-add-form" class="field-grid" @submit.prevent="saveAdd">
      <div class="field full">
        <label for="add-payee">Staged Transaction:</label>
        <div class="control">
          <input
            id="add-payee"
            :value="addRow ? `${addRow.date || ''} ${addRow.payee || ''} — ${money(addRow.amount)}` : ''"
            type="text"
            readonly
          />
        </div>
      </div>
      <div class="field">
        <label class="required" for="add-bank-account">Bank Account:</label>
        <div class="control">
          <select id="add-bank-account" v-model="addForm.bank_account_id" required>
            <option value="">— Select —</option>
            <option v-for="account in bankAccounts" :key="account.id" :value="String(account.id)">{{ accountLabel(account) }}</option>
          </select>
        </div>
      </div>
      <div class="field">
        <label for="add-type">Type:</label>
        <div class="control">
          <select id="add-type" v-model="addForm.type">
            <option v-for="type in TRANSACTION_TYPES" :key="type" :value="type">{{ type }}</option>
          </select>
        </div>
      </div>
      <div class="field full">
        <label for="add-category">Account / Category:</label>
        <div class="control">
          <select id="add-category" v-model="addForm.account_id">
            <option value="">— Uncategorized —</option>
            <option v-for="account in accounts" :key="account.id" :value="String(account.id)">
              {{ account.code ? `${account.code} — ` : '' }}{{ account.name || `#${account.id}` }}
            </option>
          </select>
        </div>
      </div>
      <div class="field check">
        <label for="add-cleared">Cleared</label>
        <div class="control"><input id="add-cleared" v-model="addForm.cleared" type="checkbox" /></div>
      </div>
    </form>
    <p v-if="addError" class="error-bar">{{ addError }}</p>
    <template #footer>
      <button class="btn primary" type="submit" form="feed-add-form" :disabled="adding">Add to Register</button>
      <button class="btn" type="button" @click="addDialog = false">Cancel</button>
    </template>
  </QbdDialog>

  <QbdDialog title="Match to Register Transaction" icon="banking" :open="matchDialog" @close="matchDialog = false">
    <form id="feed-match-form" class="field-grid" @submit.prevent="saveMatch">
      <div class="field full">
        <label for="match-payee">Staged Transaction:</label>
        <div class="control">
          <input
            id="match-payee"
            :value="matchRow ? `${matchRow.date || ''} ${matchRow.payee || ''} — ${money(matchRow.amount)}` : ''"
            type="text"
            readonly
          />
        </div>
      </div>
      <div class="field full">
        <label class="required" for="match-transaction">Register Transaction:</label>
        <div class="control">
          <select id="match-transaction" v-model="matchForm.bank_transaction_id" :disabled="matchLoading" required>
            <option value="">— Select —</option>
            <option v-for="tx in registerTransactions" :key="tx.id" :value="String(tx.id)">{{ registerLabel(tx) }}</option>
          </select>
        </div>
      </div>
    </form>
    <p v-if="matchLoading" class="hint">Loading register transactions…</p>
    <p v-if="matchError" class="error-bar">{{ matchError }}</p>
    <template #footer>
      <button class="btn primary" type="submit" form="feed-match-form" :disabled="matching || matchLoading">Match</button>
      <button class="btn" type="button" @click="matchDialog = false">Cancel</button>
    </template>
  </QbdDialog>
</template>
