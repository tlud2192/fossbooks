<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { api } from '../api'
import QbdWindow from '../components/QbdWindow.vue'
import QbdDialog from '../components/QbdDialog.vue'
import { downloadCsv } from '../utils/export'

const route = useRoute()
const accountId = computed(() => String(route.params.id ?? ''))
const bankAccounts = ref([])
const categoryAccounts = ref([])
const transactions = ref([])
const error = ref('')
const formError = ref('')
const selected = ref(null)
const dialogOpen = ref(false)
const editingId = ref(null)
const saving = ref(false)
const dialogMode = ref('deposit')

const TRANSACTION_TYPES = ['deposit', 'check', 'transfer', 'adjustment']
const blank = () => ({
  date: new Date().toISOString().slice(0, 10),
  type: 'deposit',
  payee: '',
  memo: '',
  amount: 0,
  account_id: '',
  cleared: false,
  bank_account_id: '',
  check_number: '',
  from_bank_account_id: '',
  to_bank_account_id: '',
})
const form = ref(blank())

const asArray = (value) => (Array.isArray(value) ? value : [])
const toId = (value) => (value === '' || value == null ? null : Number(value))
const money = (value) => `$${Number(value ?? 0).toFixed(2)}`
const today = () => new Date().toISOString().slice(0, 10)
const bankAccountLabel = (account) => {
  if (!account) return '—'
  return (account.name || account.code)
    ? `${account.code ? `${account.code} — ` : ''}${account.name || ''}`
    : `#${account.id}`
}

const account = computed(() => bankAccounts.value.find((item) => String(item.id) === accountId.value) || null)
const categoryNames = computed(() =>
  Object.fromEntries(
    categoryAccounts.value.map((item) => [String(item.id), item.name || item.code || `#${item.id}`]),
  ),
)
const categoryFor = (tx) =>
  categoryNames.value[String(tx.account_id)] || (tx.account_id != null ? `#${tx.account_id}` : '—')

// Pair information can come from the transaction itself or from the other side,
// which may be present when the backend returns both legs of a transfer.
const pairedAccountId = (tx) => {
  if (!tx) return ''
  const direct = [
    tx.to_bank_account_id,
    tx.transfer_to_bank_account_id,
    tx.other_bank_account_id,
    tx.counterpart_bank_account_id,
  ].find((value) => value != null && value !== '')
  if (direct !== undefined) return String(direct)
  if (tx.transfer_pair_id != null && tx.transfer_pair_id !== '') {
    const pair = transactions.value.find(
      (item) =>
        String(item.transfer_pair_id) === String(tx.transfer_pair_id) && String(item.id) !== String(tx.id),
    )
    if (pair?.bank_account_id != null) return String(pair.bank_account_id)
  }
  return ''
}
const transferAccount = (tx) => {
  const id = pairedAccountId(tx)
  return id ? bankAccounts.value.find((item) => String(item.id) === id) || null : null
}
const transferLabel = (tx) => {
  if (!tx || (tx.transfer_pair_id == null && tx.type !== 'transfer')) return ''
  const other = transferAccount(tx)
  return other ? `Transfer → ${bankAccountLabel(other)}` : 'Transfer'
}
const transferTitle = (tx) => {
  const other = transferAccount(tx)
  return other ? `Transfer to ${bankAccountLabel(other)}${tx.memo ? ` — ${tx.memo}` : ''}` : tx.memo || 'Transfer'
}

const ordered = computed(() =>
  transactions.value.slice().sort((a, b) => {
    const byDate = String(a.date || '').localeCompare(String(b.date || ''))
    return byDate || Number(a.id || 0) - Number(b.id || 0)
  }),
)
const rows = computed(() => {
  let balance = Number(account.value?.opening_balance ?? 0)
  return ordered.value.map((tx) => {
    const amount = Number(tx.amount ?? 0)
    const deposit = tx.type === 'deposit' ? amount : 0
    const payment = tx.type === 'deposit' ? 0 : amount
    balance += deposit - payment
    return { ...tx, deposit, payment, balance }
  })
})
const totalDeposits = computed(() => rows.value.reduce((sum, row) => sum + row.deposit, 0))
const totalPayments = computed(() => rows.value.reduce((sum, row) => sum + row.payment, 0))
const endingBalance = computed(() =>
  rows.value.length ? rows.value[rows.value.length - 1].balance : Number(account.value?.opening_balance ?? 0),
)
const displayedBalance = computed(() => {
  const current = account.value?.current_balance
  return current == null ? endingBalance.value : Number(current)
})
const isTransferEdit = computed(() => dialogMode.value === 'transfer' && editingId.value != null)
const formDisabled = computed(() => saving.value || isTransferEdit.value)
const dialogTitle = computed(() => {
  if (dialogMode.value === 'transfer') return editingId.value != null ? 'Transfer Details' : 'New Transfer'
  if (dialogMode.value === 'check') return editingId.value != null ? 'Edit Check' : 'Write Check'
  return editingId.value != null ? 'Edit Bank Transaction' : 'Make Deposit'
})

async function load() {
  error.value = ''
  const previousId = selected.value?.id
  try {
    const [bankList, txList, accountList] = await Promise.all([
      api.get('/bank-accounts'),
      api.get(`/bank-transactions?bank_account_id=${encodeURIComponent(accountId.value)}`),
      api.get('/accounts'),
    ])
    bankAccounts.value = asArray(bankList)
    transactions.value = asArray(txList)
    categoryAccounts.value = asArray(accountList)
    selected.value = transactions.value.find((tx) => String(tx.id) === String(previousId)) || null
  } catch (e) {
    error.value = e.message || 'Could not load the bank register.'
  }
}

function openNew(mode = 'deposit') {
  const nextMode = ['deposit', 'check', 'transfer'].includes(mode) ? mode : 'deposit'
  const other = bankAccounts.value.find((item) => String(item.id) !== accountId.value)
  form.value = {
    ...blank(),
    type: nextMode === 'check' ? 'check' : 'deposit',
    date: today(),
    bank_account_id: accountId.value,
    from_bank_account_id: accountId.value,
    to_bank_account_id: other ? String(other.id) : '',
  }
  dialogMode.value = nextMode
  editingId.value = null
  formError.value = ''
  dialogOpen.value = true
}

function openEdit(tx = selected.value) {
  if (!tx) return
  const type = TRANSACTION_TYPES.includes(tx.type) ? tx.type : 'deposit'
  const hasCheck = tx.check_number != null && String(tx.check_number).trim() !== ''
  if (tx.transfer_pair_id != null || type === 'transfer') dialogMode.value = 'transfer'
  else if (type === 'check' || hasCheck) dialogMode.value = 'check'
  else dialogMode.value = 'deposit'
  form.value = {
    ...blank(),
    date: tx.date || today(),
    type,
    payee: tx.payee || '',
    memo: tx.memo || '',
    amount: Number(tx.amount ?? 0),
    account_id: tx.account_id == null ? '' : String(tx.account_id),
    cleared: Boolean(tx.cleared),
    bank_account_id: tx.bank_account_id == null ? accountId.value : String(tx.bank_account_id),
    check_number: hasCheck ? String(tx.check_number) : '',
    from_bank_account_id: tx.bank_account_id == null ? accountId.value : String(tx.bank_account_id),
    to_bank_account_id: pairedAccountId(tx),
  }
  editingId.value = tx.id
  formError.value = ''
  dialogOpen.value = true
}

async function save() {
  if (saving.value || isTransferEdit.value) return
  formError.value = ''
  if (!form.value.date) {
    formError.value = 'Choose a transaction date.'
    return
  }
  const amount = Number(form.value.amount)
  if (!Number.isFinite(amount) || amount <= 0) {
    formError.value = 'Enter an amount greater than zero.'
    return
  }
  const editing = transactions.value.find((tx) => String(tx.id) === String(editingId.value))
  const isEdit = editingId.value != null
  const memo = String(form.value.memo || '').trim()
  const payee = String(form.value.payee || '').trim()

  if (dialogMode.value === 'transfer') {
    const from = toId(form.value.from_bank_account_id)
    const to = toId(form.value.to_bank_account_id)
    if (from == null || to == null) {
      formError.value = 'Choose both bank accounts for the transfer.'
      return
    }
    if (from === to) {
      formError.value = 'Choose two different bank accounts for the transfer.'
      return
    }
    saving.value = true
    try {
      await api.post('/bank-transfers', {
        date: form.value.date,
        from_bank_account_id: from,
        to_bank_account_id: to,
        amount,
        memo,
      })
      dialogOpen.value = false
      await load()
    } catch (e) {
      formError.value = e.message || 'Could not save transfer.'
    } finally {
      saving.value = false
    }
    return
  }

  if (dialogMode.value === 'check') {
    const bankAccountId = toId(form.value.bank_account_id)
    if (bankAccountId == null) {
      formError.value = 'Choose a bank account for the check.'
      return
    }
    const payload = {
      bank_account_id: bankAccountId,
      date: form.value.date,
      payee,
      amount,
      check_number: String(form.value.check_number ?? '').trim(),
      memo,
      cleared: Boolean(form.value.cleared),
    }
    if (isEdit) {
      payload.type = TRANSACTION_TYPES.includes(form.value.type) ? form.value.type : 'check'
      payload.account_id = toId(form.value.account_id)
      if (editing) payload.created_at = editing.created_at
    }
    saving.value = true
    try {
      if (isEdit) await api.put(`/bank-transactions/${editingId.value}`, payload)
      else await api.post('/bank-checks', payload)
      dialogOpen.value = false
      await load()
    } catch (e) {
      formError.value = e.message || 'Could not save check.'
    } finally {
      saving.value = false
    }
    return
  }

  const payload = {
    bank_account_id: toId(accountId.value),
    date: form.value.date,
    type: form.value.type,
    payee,
    memo,
    amount,
    account_id: toId(form.value.account_id),
    cleared: Boolean(form.value.cleared),
  }
  if (editing) payload.created_at = editing.created_at

  saving.value = true
  try {
    if (isEdit) await api.put(`/bank-transactions/${editingId.value}`, payload)
    else await api.post('/bank-transactions', payload)
    dialogOpen.value = false
    await load()
  } catch (e) {
    formError.value = e.message || 'Could not save transaction.'
  } finally {
    saving.value = false
  }
}

async function toggleCleared(tx, event) {
  const cleared = event.target.checked
  const original = transactions.value.find((item) => String(item.id) === String(tx.id)) || tx
  const payload = {
    ...original,
    bank_account_id: original.bank_account_id ?? toId(accountId.value),
    amount: Number(original.amount ?? 0),
    cleared,
  }
  error.value = ''
  try {
    await api.put(`/bank-transactions/${tx.id}`, payload)
    await load()
  } catch (e) {
    event.target.checked = !cleared
    error.value = e.message || 'Could not update the cleared status.'
  }
}

async function removeSelected() {
  if (!selected.value) return
  if (!window.confirm(`Delete this ${selected.value.type || 'bank'} transaction?`)) return
  error.value = ''
  try {
    await api.del(`/bank-transactions/${selected.value.id}`)
    selected.value = null
    await load()
  } catch (e) {
    error.value = e.message || 'Could not delete transaction.'
  }
}

function exportList() {
  downloadCsv(
    `bank-register-${accountId.value}.csv`,
    [
      { label: 'Date', key: 'date' },
      { label: 'Type', key: 'type' },
      { label: 'Payee', key: 'payee' },
      { label: 'Memo', key: 'memo' },
      { label: 'Check #', key: 'check_number' },
      { label: 'Transfer', value: (row) => transferLabel(row) },
      { label: 'Account', value: (row) => categoryFor(row) },
      { label: 'Payment', value: (row) => row.payment },
      { label: 'Deposit', value: (row) => row.deposit },
      { label: 'Cleared', value: (row) => (row.cleared ? 'Yes' : 'No') },
      { label: 'Balance', value: (row) => row.balance },
    ],
    rows.value,
  )
}

function printList() {
  window.print()
}

onMounted(load)
</script>

<template>
  <QbdWindow title="Bank Register" :subtitle="account ? account.name : `Account #${accountId}`" icon="banking">
    <template #toolbar>
      <button class="btn primary" type="button" @click="openNew('deposit')"><span class="btn-icon">✚</span> New Deposit</button>
      <button class="btn" type="button" @click="openNew('check')"><span class="btn-icon">✎</span> Write Check</button>
      <button class="btn" type="button" @click="openNew('transfer')"><span class="btn-icon">⇄</span> New Transfer</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" :disabled="!selected" @click="openEdit(selected)">Edit</button>
      <button class="btn" type="button" :disabled="!selected" @click="removeSelected">Delete</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" @click="load"><span class="btn-icon">↻</span> Refresh</button>
      <button class="btn" type="button" @click="exportList"><span class="btn-icon">⇩</span> Export CSV</button>
      <button class="btn" type="button" @click="printList"><span class="btn-icon">🖨</span> Print</button>
    </template>

    <p v-if="error" class="error-bar">{{ error }}</p>
    <p v-if="!account && !error" class="notice">Bank account #{{ accountId }} was not found. <RouterLink to="/banking">Return to bank accounts</RouterLink> to choose another.</p>
    <div class="table-caption">
      <RouterLink to="/banking">Bank Accounts</RouterLink> › <strong>{{ account?.name || `#${accountId}` }}</strong>
      &nbsp;·&nbsp; <strong>{{ rows.length }}</strong> transaction(s)
      &nbsp;·&nbsp; Current balance: <strong>{{ money(displayedBalance) }}</strong>
    </div>
    <div class="table-wrap">
      <table class="data-table">
        <thead>
          <tr>
            <th>Date</th><th>Type</th><th>Payee</th><th>Memo</th><th>Account</th><th>Check #</th><th>Transfer</th>
            <th class="num">Payment</th><th class="num">Deposit</th><th class="center">Cleared</th><th class="num">Balance</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="row in rows"
            :key="row.id"
            :class="{ selected: selected && String(selected.id) === String(row.id) }"
            @click="selected = row"
            @dblclick="openEdit(row)"
          >
            <td>{{ row.date || '—' }}</td>
            <td><span class="tag">{{ row.type || '—' }}</span></td>
            <td>{{ row.payee || '—' }}</td>
            <td>{{ row.memo || '—' }}</td>
            <td>{{ categoryFor(row) }}</td>
            <td>{{ row.check_number || '—' }}</td>
            <td>
              <span v-if="row.transfer_pair_id != null || row.type === 'transfer'" class="tag" :title="transferTitle(row)">{{ transferLabel(row) }}</span>
              <span v-else>—</span>
            </td>
            <td class="num">{{ row.payment ? money(row.payment) : '—' }}</td>
            <td class="num">{{ row.deposit ? money(row.deposit) : '—' }}</td>
            <td class="center"><input type="checkbox" :checked="Boolean(row.cleared)" :aria-label="`Cleared on ${row.date || 'transaction'}`" @change="toggleCleared(row, $event)" @click.stop /></td>
            <td class="num bold">{{ money(row.balance) }}</td>
          </tr>
          <tr v-if="!rows.length"><td class="center" colspan="11">No transactions yet. Use New Deposit, Write Check, or New Transfer to begin.</td></tr>
        </tbody>
        <tfoot v-if="rows.length">
          <tr>
            <th colspan="7" class="num">Totals</th>
            <th class="num">{{ money(totalPayments) }}</th>
            <th class="num">{{ money(totalDeposits) }}</th>
            <th></th>
            <th class="num">{{ money(endingBalance) }}</th>
          </tr>
        </tfoot>
      </table>
    </div>
  </QbdWindow>

  <QbdDialog
    :title="dialogTitle"
    icon="banking"
    :open="dialogOpen"
    @close="dialogOpen = false"
  >
    <p v-if="isTransferEdit" class="notice">Transfers are created as a matched pair and cannot be edited here. Delete the transfer to reverse it.</p>
    <form id="bank-tx-form" class="field-grid" @submit.prevent="save">
      <div class="field">
        <label class="required" for="tx-date">Date:</label>
        <div class="control"><input id="tx-date" v-model="form.date" type="date" required :disabled="formDisabled" /></div>
      </div>

      <template v-if="dialogMode === 'deposit'">
        <div class="field">
          <label for="tx-type">Type:</label>
          <div class="control">
            <select id="tx-type" v-model="form.type" :disabled="formDisabled">
              <option v-for="type in TRANSACTION_TYPES" :key="type" :value="type">{{ type }}</option>
            </select>
          </div>
        </div>
        <div class="field full">
          <label for="tx-payee">Payee:</label>
          <div class="control"><input id="tx-payee" v-model="form.payee" type="text" :disabled="formDisabled" /></div>
        </div>
        <div class="field full">
          <label for="tx-account">Account / Category:</label>
          <div class="control">
            <select id="tx-account" v-model="form.account_id" :disabled="formDisabled">
              <option value="">— Uncategorized —</option>
              <option v-for="item in categoryAccounts" :key="item.id" :value="String(item.id)">
                {{ item.code ? `${item.code} — ` : '' }}{{ item.name || `#${item.id}` }}
              </option>
            </select>
          </div>
        </div>
        <div class="field">
          <label class="required" for="tx-amount">Amount:</label>
          <div class="control"><input id="tx-amount" v-model.number="form.amount" type="number" min="0.01" step="0.01" required :disabled="formDisabled" /></div>
        </div>
        <div class="field check">
          <label for="tx-cleared">Cleared</label>
          <div class="control"><input id="tx-cleared" v-model="form.cleared" type="checkbox" :disabled="formDisabled" /></div>
        </div>
        <div class="field full">
          <label for="tx-memo">Memo:</label>
          <div class="control"><input id="tx-memo" v-model="form.memo" type="text" :disabled="formDisabled" /></div>
        </div>
      </template>

      <template v-else-if="dialogMode === 'check'">
        <div class="field">
          <label class="required" for="tx-bank-account">Bank Account:</label>
          <div class="control">
            <select id="tx-bank-account" v-model="form.bank_account_id" required :disabled="formDisabled">
              <option value="">— Choose —</option>
              <option v-for="item in bankAccounts" :key="item.id" :value="String(item.id)">{{ bankAccountLabel(item) }}</option>
            </select>
          </div>
        </div>
        <div class="field full">
          <label for="tx-check-payee">Payee:</label>
          <div class="control"><input id="tx-check-payee" v-model="form.payee" type="text" :disabled="formDisabled" /></div>
        </div>
        <div class="field">
          <label for="tx-check-number">Check #:</label>
          <div class="control"><input id="tx-check-number" v-model="form.check_number" type="text" :disabled="formDisabled" /></div>
        </div>
        <div class="field">
          <label class="required" for="tx-check-amount">Amount:</label>
          <div class="control"><input id="tx-check-amount" v-model.number="form.amount" type="number" min="0.01" step="0.01" required :disabled="formDisabled" /></div>
        </div>
        <div class="field check">
          <label for="tx-check-cleared">Cleared</label>
          <div class="control"><input id="tx-check-cleared" v-model="form.cleared" type="checkbox" :disabled="formDisabled" /></div>
        </div>
        <div class="field full">
          <label for="tx-check-memo">Memo:</label>
          <div class="control"><input id="tx-check-memo" v-model="form.memo" type="text" :disabled="formDisabled" /></div>
        </div>
      </template>

      <template v-else>
        <div class="field">
          <label class="required" for="tx-from-bank">From Account:</label>
          <div class="control">
            <select id="tx-from-bank" v-model="form.from_bank_account_id" required :disabled="formDisabled">
              <option value="">— Choose —</option>
              <option v-for="item in bankAccounts" :key="item.id" :value="String(item.id)">{{ bankAccountLabel(item) }}</option>
            </select>
          </div>
        </div>
        <div class="field">
          <label class="required" for="tx-to-bank">To Account:</label>
          <div class="control">
            <select id="tx-to-bank" v-model="form.to_bank_account_id" required :disabled="formDisabled">
              <option value="">— Choose —</option>
              <option v-for="item in bankAccounts" :key="item.id" :value="String(item.id)">{{ bankAccountLabel(item) }}</option>
            </select>
          </div>
        </div>
        <div class="field">
          <label class="required" for="tx-transfer-amount">Amount:</label>
          <div class="control"><input id="tx-transfer-amount" v-model.number="form.amount" type="number" min="0.01" step="0.01" required :disabled="formDisabled" /></div>
        </div>
        <div class="field full">
          <label for="tx-transfer-memo">Memo:</label>
          <div class="control"><input id="tx-transfer-memo" v-model="form.memo" type="text" :disabled="formDisabled" /></div>
        </div>
      </template>
    </form>
    <p v-if="formError" class="error-bar">{{ formError }}</p>
    <template #footer>
      <button class="btn primary" type="submit" form="bank-tx-form" :disabled="formDisabled">
        {{ saving ? 'Saving…' : isTransferEdit ? 'Read Only' : 'Save & Close' }}
      </button>
      <button class="btn" type="button" @click="dialogOpen = false">Cancel</button>
    </template>
  </QbdDialog>
</template>
