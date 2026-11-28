<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api'
import QbdWindow from '../components/QbdWindow.vue'
import QbdDialog from '../components/QbdDialog.vue'
import { downloadCsv } from '../utils/export'

const router = useRouter()
const bankAccounts = ref([])
const cashAccounts = ref([])
const error = ref('')
const formError = ref('')
const search = ref('')
const selected = ref(null)
const dialogOpen = ref(false)
const editingId = ref(null)
const saving = ref(false)

const ACCOUNT_TYPES = ['Checking', 'Savings', 'Money Market', 'Cash']
const blank = () => ({
  name: '',
  bank_name: '',
  account_number: '',
  type: 'Checking',
  opening_balance: 0,
  cash_account_id: '',
})
const form = ref(blank())

const asArray = (value) => (Array.isArray(value) ? value : [])
const toId = (value) => (value === '' || value == null ? null : Number(value))
const money = (value) => `$${Number(value ?? 0).toFixed(2)}`
const mask = (value) => {
  const text = String(value ?? '')
  if (!text) return '—'
  if (text.length <= 4) return text
  return `${'•'.repeat(Math.min(text.length - 4, 12))}${text.slice(-4)}`
}
const accountLabel = (account) =>
  account ? (account.name || account.code ? `${account.code ? `${account.code} — ` : ''}${account.name || ''}` : `#${account.id}`) : '—'

const visible = computed(() => {
  const query = search.value.trim().toLowerCase()
  if (!query) return bankAccounts.value
  return bankAccounts.value.filter((account) =>
    [account.name, account.bank_name, account.account_number, account.type, mask(account.account_number)]
      .some((value) => String(value ?? '').toLowerCase().includes(query)),
  )
})
const totalCash = computed(() => visible.value.reduce((sum, account) => sum + Number(account.current_balance ?? 0), 0))

async function load() {
  error.value = ''
  const previousId = selected.value?.id
  try {
    const [bankList, accountList] = await Promise.all([api.get('/bank-accounts'), api.get('/accounts')])
    bankAccounts.value = asArray(bankList).slice().sort((a, b) => String(a.name || '').localeCompare(String(b.name || '')))
    cashAccounts.value = asArray(accountList).slice().sort((a, b) => String(a.name || '').localeCompare(String(b.name || '')))
    selected.value = bankAccounts.value.find((account) => String(account.id) === String(previousId)) || null
  } catch (e) {
    error.value = e.message || 'Could not load bank accounts.'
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
    name: account.name || '',
    bank_name: account.bank_name || '',
    account_number: account.account_number || '',
    type: account.type || 'Checking',
    opening_balance: Number(account.opening_balance ?? 0),
    cash_account_id: account.cash_account_id == null ? '' : String(account.cash_account_id),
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
  const openingBalance = Number(form.value.opening_balance)
  if (!Number.isFinite(openingBalance)) {
    formError.value = 'Enter a valid opening balance.'
    return
  }
  const editing = bankAccounts.value.find((account) => String(account.id) === String(editingId.value))
  const payload = {
    name,
    bank_name: String(form.value.bank_name || '').trim(),
    account_number: String(form.value.account_number || '').trim(),
    type: form.value.type,
    opening_balance: openingBalance,
    cash_account_id: toId(form.value.cash_account_id),
  }
  if (editing) payload.created_at = editing.created_at

  saving.value = true
  try {
    if (editingId.value != null) await api.put(`/bank-accounts/${editingId.value}`, payload)
    else await api.post('/bank-accounts', payload)
    dialogOpen.value = false
    await load()
  } catch (e) {
    formError.value = e.message || 'Could not save bank account.'
  } finally {
    saving.value = false
  }
}

async function removeSelected() {
  if (!selected.value) return
  if (!window.confirm(`Delete bank account "${selected.value.name || `#${selected.value.id}`}"?`)) return
  error.value = ''
  try {
    await api.del(`/bank-accounts/${selected.value.id}`)
    selected.value = null
    await load()
  } catch (e) {
    error.value = e.message || 'Could not delete bank account.'
  }
}

function openRegister(account = selected.value) {
  if (!account) return
  router.push(`/banking/${account.id}`)
}

function exportList() {
  downloadCsv(
    'bank-accounts.csv',
    [
      { label: 'Name', key: 'name' },
      { label: 'Bank', key: 'bank_name' },
      { label: 'Account Number', key: 'account_number' },
      { label: 'Type', key: 'type' },
      { label: 'Opening Balance', key: 'opening_balance' },
      { label: 'Current Balance', key: 'current_balance' },
    ],
    visible.value,
  )
}

onMounted(load)
</script>

<template>
  <QbdWindow title="Bank Accounts" subtitle="Checkbook Register" icon="banking">
    <template #toolbar>
      <button class="btn primary" type="button" @click="openNew"><span class="btn-icon">✚</span> New Account</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" :disabled="!selected" @click="openEdit(selected)">Edit</button>
      <button class="btn" type="button" :disabled="!selected" @click="removeSelected">Delete</button>
      <button class="btn" type="button" :disabled="!selected" @click="openRegister(selected)">View Register</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" @click="load"><span class="btn-icon">↻</span> Refresh</button>
      <button class="btn" type="button" @click="exportList"><span class="btn-icon">⇩</span> Export CSV</button>
      <span class="toolbar-search"><label for="bank-search">Search:</label><input id="bank-search" v-model="search" type="text" placeholder="Find bank account…" /></span>
    </template>

    <p v-if="error" class="error-bar">{{ error }}</p>
    <div class="table-caption">
      <strong>{{ visible.length }}</strong> bank account(s) &nbsp;·&nbsp; Total cash: <strong>{{ money(totalCash) }}</strong>
      <span v-if="!cashAccounts.length" class="hint"><RouterLink to="/accounts">Set up accounts first.</RouterLink></span>
    </div>
    <div class="table-wrap">
      <table class="data-table">
        <thead>
          <tr><th>Account Name</th><th>Bank</th><th>Number</th><th>Type</th><th class="num">Opening</th><th class="num">Current</th></tr>
        </thead>
        <tbody>
          <tr
            v-for="account in visible"
            :key="account.id"
            :class="{ selected: selected && String(selected.id) === String(account.id) }"
            @click="selected = account"
            @dblclick="openRegister(account)"
          >
            <td class="bold clickable">{{ account.name || '—' }}</td>
            <td>{{ account.bank_name || '—' }}</td>
            <td>{{ mask(account.account_number) }}</td>
            <td><span class="tag">{{ account.type || 'Checking' }}</span></td>
            <td class="num">{{ money(account.opening_balance) }}</td>
            <td class="num bold">{{ money(account.current_balance) }}</td>
          </tr>
          <tr v-if="!visible.length"><td class="center" colspan="6">No bank accounts found. Create one to start a register.</td></tr>
        </tbody>
        <tfoot v-if="visible.length">
          <tr><th colspan="5" class="num">Total cash</th><th class="num">{{ money(totalCash) }}</th></tr>
        </tfoot>
      </table>
    </div>
  </QbdWindow>

  <QbdDialog :title="editingId != null ? 'Edit Bank Account' : 'New Bank Account'" icon="banking" :open="dialogOpen" @close="dialogOpen = false">
    <form id="bank-form" class="field-grid" @submit.prevent="save">
      <div class="field full">
        <label class="required" for="bank-account-name">Account Name:</label>
        <div class="control"><input id="bank-account-name" v-model="form.name" type="text" required /></div>
      </div>
      <div class="field">
        <label for="bank-name">Bank Name:</label>
        <div class="control"><input id="bank-name" v-model="form.bank_name" type="text" /></div>
      </div>
      <div class="field">
        <label for="bank-number">Account Number:</label>
        <div class="control"><input id="bank-number" v-model="form.account_number" type="text" /></div>
      </div>
      <div class="field">
        <label for="bank-type">Account Type:</label>
        <div class="control">
          <select id="bank-type" v-model="form.type">
            <option v-for="type in ACCOUNT_TYPES" :key="type" :value="type">{{ type }}</option>
          </select>
        </div>
      </div>
      <div class="field">
        <label for="bank-opening">Opening Balance:</label>
        <div class="control"><input id="bank-opening" v-model.number="form.opening_balance" type="number" step="0.01" /></div>
      </div>
      <div class="field full">
        <label for="bank-cash-account">Cash Account:</label>
        <div class="control">
          <select id="bank-cash-account" v-model="form.cash_account_id">
            <option value="">— None —</option>
            <option v-for="account in cashAccounts" :key="account.id" :value="String(account.id)">{{ accountLabel(account) }}</option>
          </select>
        </div>
      </div>
    </form>
    <p v-if="formError" class="error-bar">{{ formError }}</p>
    <template #footer>
      <button class="btn primary" type="submit" form="bank-form" :disabled="saving">Save &amp; Close</button>
      <button class="btn" type="button" @click="dialogOpen = false">Cancel</button>
    </template>
  </QbdDialog>
</template>
