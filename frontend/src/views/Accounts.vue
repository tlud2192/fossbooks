<script setup>
import { computed, onMounted, ref } from 'vue'
import { api } from '../api'
import QbdWindow from '../components/QbdWindow.vue'
import QbdDialog from '../components/QbdDialog.vue'
import { downloadCsv } from '../utils/export'

const items = ref([])
const error = ref('')
const formError = ref('')
const search = ref('')
const selected = ref(null)
const dialogOpen = ref(false)
const editingId = ref(null)
const saving = ref(false)

const registerOpen = ref(false)
const registerAccount = ref(null)
const registerRows = ref([])
const registerError = ref('')
const registerLoading = ref(false)

const ACCOUNT_TYPES = ['asset', 'liability', 'equity', 'income', 'expense']
const blank = () => ({ code: '', name: '', type: 'asset', parent_id: '', description: '', active: true })
const form = ref(blank())

const asArray = (value) => (Array.isArray(value) ? value : [])
const toId = (value) => (value === '' || value == null ? null : Number(value))
const money = (value) => `$${Number(value ?? 0).toFixed(2)}`
const indentClass = (depth) => (depth > 0 ? `tree-indent-${Math.min(depth, 2)}` : '')

const treeRows = computed(() => {
  const children = new Map()
  for (const account of items.value) {
    const parent = account.parent_id == null || account.parent_id === '' ? '' : String(account.parent_id)
    if (!children.has(parent)) children.set(parent, [])
    children.get(parent).push(account)
  }
  const sorted = (list) =>
    [...list].sort(
      (a, b) =>
        String(a.code || '').localeCompare(String(b.code || ''), undefined, { numeric: true }) ||
        String(a.name || '').localeCompare(String(b.name || '')),
    )

  const result = []
  const seen = new Set()
  function visit(list, depth) {
    for (const account of sorted(list)) {
      const key = String(account.id)
      if (seen.has(key)) continue
      seen.add(key)
      result.push({ account, depth })
      visit(children.get(key) || [], depth + 1)
    }
  }

  visit(children.get('') || [], 0)
  // Accounts whose parent is missing (or part of a cycle) still get listed.
  for (const account of sorted(items.value)) {
    const key = String(account.id)
    if (seen.has(key)) continue
    seen.add(key)
    result.push({ account, depth: 0 })
    visit(children.get(key) || [], 1)
  }
  return result
})

const visible = computed(() => {
  const query = search.value.trim().toLowerCase()
  if (!query) return treeRows.value
  return treeRows.value.filter(({ account }) =>
    [account.code, account.name, account.type, account.description, account.active ? 'active yes' : 'inactive no']
      .some((value) => String(value ?? '').toLowerCase().includes(query)),
  )
})

const childWarning = computed(() => (selected.value && hasChildren(selected.value) ? 'This account has sub-accounts. Move or delete them before deleting this account.' : ''))

const registerDebits = computed(() => registerRows.value.reduce((sum, row) => sum + Number(row.debit ?? 0), 0))
const registerCredits = computed(() => registerRows.value.reduce((sum, row) => sum + Number(row.credit ?? 0), 0))

function hasChildren(account) {
  if (!account) return false
  return items.value.some(
    (item) => item.parent_id != null && item.parent_id !== '' && String(item.parent_id) === String(account.id),
  )
}

function excludedParentIds(id) {
  const excluded = new Set()
  if (id == null) return excluded
  excluded.add(String(id))
  let changed = true
  while (changed) {
    changed = false
    for (const account of items.value) {
      const parent = account.parent_id == null || account.parent_id === '' ? '' : String(account.parent_id)
      if (excluded.has(parent) && !excluded.has(String(account.id))) {
        excluded.add(String(account.id))
        changed = true
      }
    }
  }
  return excluded
}

const availableParents = computed(() => {
  const excluded = excludedParentIds(editingId.value)
  return items.value.filter((account) => !excluded.has(String(account.id)))
})

async function load() {
  error.value = ''
  const previousId = selected.value?.id
  const registerId = registerAccount.value?.id
  try {
    items.value = asArray(await api.get('/accounts'))
    selected.value = items.value.find((account) => String(account.id) === String(previousId)) || null
    const current = items.value.find((account) => String(account.id) === String(registerId))
    if (current) registerAccount.value = current
    else closeRegister()
  } catch (e) {
    error.value = e.message || 'Could not load accounts.'
  }
}

function openNew() {
  form.value = blank()
  editingId.value = null
  formError.value = ''
  dialogOpen.value = true
}

function openEdit(account = selected.value) {
  if (!account) return
  form.value = {
    code: account.code || '',
    name: account.name || '',
    type: account.type || 'asset',
    parent_id: account.parent_id == null || account.parent_id === '' ? '' : String(account.parent_id),
    description: account.description || '',
    active: account.active !== false,
  }
  editingId.value = account.id
  formError.value = ''
  dialogOpen.value = true
}

async function save() {
  if (saving.value) return
  formError.value = ''
  const name = String(form.value.name || '').trim()
  if (!name) {
    formError.value = 'Enter an account name.'
    return
  }
  if (form.value.parent_id !== '' && excludedParentIds(editingId.value).has(String(form.value.parent_id))) {
    formError.value = 'An account cannot be its own parent.'
    return
  }
  const editing = items.value.find((account) => String(account.id) === String(editingId.value))
  const payload = {
    code: String(form.value.code || '').trim(),
    name,
    type: form.value.type,
    parent_id: toId(form.value.parent_id),
    description: String(form.value.description || '').trim(),
    active: Boolean(form.value.active),
  }
  if (editing) payload.created_at = editing.created_at

  saving.value = true
  try {
    if (editingId.value != null) await api.put(`/accounts/${editingId.value}`, payload)
    else await api.post('/accounts', payload)
    dialogOpen.value = false
    await load()
  } catch (e) {
    formError.value = e.message || 'Could not save account.'
  } finally {
    saving.value = false
  }
}

async function removeSelected() {
  if (!selected.value) return
  if (hasChildren(selected.value)) {
    error.value = childWarning.value
    return
  }
  if (!window.confirm(`Delete account "${selected.value.name || `#${selected.value.id}`}"?`)) return
  error.value = ''
  try {
    await api.del(`/accounts/${selected.value.id}`)
    selected.value = null
    await load()
  } catch (e) {
    error.value = e.message || 'Could not delete account.'
  }
}

async function openRegister(account = selected.value) {
  if (!account) return
  registerAccount.value = account
  registerOpen.value = true
  await loadRegister()
}

async function loadRegister() {
  if (!registerAccount.value) return
  registerLoading.value = true
  registerError.value = ''
  try {
    registerRows.value = asArray(await api.get(`/accounts/${registerAccount.value.id}/register`))
  } catch (e) {
    registerRows.value = []
    registerError.value = e.message || 'Could not load the register.'
  } finally {
    registerLoading.value = false
  }
}

function showList() {
  registerOpen.value = false
}

function closeRegister() {
  registerOpen.value = false
  registerAccount.value = null
  registerRows.value = []
  registerError.value = ''
}

function exportList() {
  downloadCsv(
    'accounts.csv',
    [
      { label: 'Code', key: 'code' },
      { label: 'Account Name', key: 'name' },
      { label: 'Type', key: 'type' },
      { label: 'Description', key: 'description' },
      { label: 'Active', value: (row) => (row.active === false ? 'No' : 'Yes') },
    ],
    visible.value.map((row) => row.account),
  )
}

function printList() {
  window.print()
}

onMounted(load)
</script>

<template>
  <QbdWindow title="Chart of Accounts" subtitle="Sample Company, Inc." icon="accounts">
    <template #toolbar>
      <button class="btn primary" type="button" @click="openNew"><span class="btn-icon">✚</span> New Account</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" :disabled="!selected" @click="openEdit(selected)">Edit</button>
      <button class="btn" type="button" :disabled="!selected || hasChildren(selected)" :title="hasChildren(selected) ? childWarning : ''" @click="removeSelected">Delete</button>
      <button class="btn" type="button" :disabled="!selected" @click="openRegister(selected)">Register</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" @click="load"><span class="btn-icon">↻</span> Refresh</button>
      <button class="btn" type="button" @click="exportList"><span class="btn-icon">⇩</span> Export CSV</button>
      <button class="btn" type="button" @click="printList"><span class="btn-icon">🖨</span> Print</button>
      <span class="toolbar-search"><label for="account-search">Search:</label><input id="account-search" v-model="search" type="text" placeholder="Find account…" /></span>
    </template>

    <p v-if="error" class="error-bar">{{ error }}</p>
    <p v-if="childWarning" class="notice">{{ childWarning }}</p>

    <template v-if="registerOpen">
      <div class="local-tabs">
        <button class="local-tab" type="button" @click="showList">Account List</button>
        <button class="local-tab active" type="button" @click="loadRegister">Register — {{ registerAccount?.name || `#${registerAccount?.id}` }}</button>
        <button class="local-tab" type="button" @click="closeRegister">Back to list</button>
      </div>
      <div class="local-panel">
        <p v-if="registerError" class="error-bar">{{ registerError }}</p>
        <div class="table-caption">
          <strong>{{ registerRows.length }}</strong> entry/entries in <strong>{{ registerAccount?.name || `#${registerAccount?.id}` }}</strong>
          <span v-if="registerLoading" class="hint">Loading register…</span>
        </div>
        <div class="table-wrap">
          <table class="data-table">
            <thead><tr><th>Date</th><th>Type</th><th>Description</th><th class="num">Debit</th><th class="num">Credit</th></tr></thead>
            <tbody>
              <tr v-for="(row, index) in registerRows" :key="row.id ?? index">
                <td>{{ row.date || '—' }}</td>
                <td>{{ row.type || '—' }}</td>
                <td>{{ row.description || '—' }}</td>
                <td class="num">{{ Number(row.debit) ? money(row.debit) : '—' }}</td>
                <td class="num">{{ Number(row.credit) ? money(row.credit) : '—' }}</td>
              </tr>
              <tr v-if="!registerRows.length && !registerLoading"><td class="center" colspan="5">No register entries for this account.</td></tr>
            </tbody>
            <tfoot v-if="registerRows.length">
              <tr>
                <th colspan="3" class="num">Totals</th>
                <th class="num">{{ money(registerDebits) }}</th>
                <th class="num">{{ money(registerCredits) }}</th>
              </tr>
            </tfoot>
          </table>
        </div>
        <div class="detail-actions"><button class="btn" type="button" @click="closeRegister">Back to list</button><button class="btn" type="button" @click="loadRegister">Refresh Register</button></div>
      </div>
    </template>

    <template v-else>
      <div class="table-caption"><strong>{{ visible.length }}</strong> account(s)</div>
      <div class="table-wrap">
        <table class="data-table">
          <thead><tr><th>Code</th><th>Account Name</th><th>Type</th><th>Description</th><th class="center">Active</th></tr></thead>
          <tbody>
            <tr
              v-for="row in visible"
              :key="row.account.id"
              :class="[indentClass(row.depth), { selected: selected && String(selected.id) === String(row.account.id) }]"
              @click="selected = row.account"
              @dblclick="openRegister(row.account)"
            >
              <td>{{ row.account.code || '—' }}</td>
              <td class="clickable">{{ row.account.name || '—' }}</td>
              <td><span class="tag">{{ row.account.type || '—' }}</span></td>
              <td>{{ row.account.description || '—' }}</td>
              <td class="center" :class="row.account.active === false ? 'muted' : 'positive'">{{ row.account.active === false ? 'No' : 'Yes' }}</td>
            </tr>
            <tr v-if="!visible.length"><td class="center" colspan="5">No accounts found.</td></tr>
          </tbody>
        </table>
      </div>
    </template>
  </QbdWindow>

  <QbdDialog :title="editingId != null ? 'Edit Account' : 'New Account'" icon="accounts" :open="dialogOpen" @close="dialogOpen = false">
    <form id="account-form" class="field-grid" @submit.prevent="save">
      <div class="field">
        <label for="account-code">Account #:</label>
        <div class="control"><input id="account-code" v-model="form.code" type="text" /></div>
      </div>
      <div class="field">
        <label class="required" for="account-type">Type:</label>
        <div class="control">
          <select id="account-type" v-model="form.type">
            <option v-for="type in ACCOUNT_TYPES" :key="type" :value="type">{{ type }}</option>
          </select>
        </div>
      </div>
      <div class="field full">
        <label class="required" for="account-name">Account Name:</label>
        <div class="control"><input id="account-name" v-model="form.name" type="text" required /></div>
      </div>
      <div class="field full">
        <label for="account-parent">Parent Account:</label>
        <div class="control">
          <select id="account-parent" v-model="form.parent_id">
            <option value="">— Top level —</option>
            <option v-for="account in availableParents" :key="account.id" :value="String(account.id)">
              {{ account.code ? `${account.code} — ` : '' }}{{ account.name || `#${account.id}` }}
            </option>
          </select>
        </div>
      </div>
      <div class="field full">
        <label for="account-description">Description:</label>
        <div class="control"><input id="account-description" v-model="form.description" type="text" /></div>
      </div>
      <div class="field check full">
        <label for="account-active">Active</label>
        <div class="control"><input id="account-active" v-model="form.active" type="checkbox" /></div>
      </div>
    </form>
    <p v-if="formError" class="error-bar">{{ formError }}</p>
    <template #footer>
      <button class="btn primary" type="submit" form="account-form" :disabled="saving">Save &amp; Close</button>
      <button class="btn" type="button" @click="dialogOpen = false">Cancel</button>
    </template>
  </QbdDialog>
</template>
