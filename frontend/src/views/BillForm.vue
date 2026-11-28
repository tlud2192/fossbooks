<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api'
import QbdWindow from '../components/QbdWindow.vue'

const route = useRoute()
const router = useRouter()

const vendors = ref([])
const catalog = ref([])
const accounts = ref([])
const amountPaid = ref(0)
const loading = ref(true)
const saving = ref(false)
const error = ref('')
const saveError = ref('')

const STATUSES = ['draft', 'open', 'paid', 'overdue']

function today() {
  return new Date().toISOString().slice(0, 10)
}

const asArray = (value) => (Array.isArray(value) ? value : [])
const money = (value) => `$${Number(value ?? 0).toFixed(2)}`

const newLine = () => ({ item_id: '', description: '', quantity: 1, unit_price: 0, amount: 0, expense_account_id: '' })
const blankForm = () => ({
  vendor_id: '',
  bill_date: today(),
  due_date: today(),
  status: 'open',
  memo: '',
  items: [newLine()],
})
const form = ref(blankForm())

const isEdit = computed(() => Boolean(route.params.id))

const vendorOptions = computed(() => {
  const options = [...vendors.value]
  const current = String(form.value.vendor_id ?? '')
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

const total = computed(() => form.value.items.reduce(
  (sum, line) => sum + (Number(line.quantity) || 0) * (Number(line.unit_price) || 0),
  0,
))

const balance = computed(() => Math.max(0, Number(total.value.toFixed(2)) - Number(amountPaid.value ?? 0)))

function recalc(line) {
  line.amount = Number(((Number(line.quantity) || 0) * (Number(line.unit_price) || 0)).toFixed(2))
}

function onItemChange(line) {
  const picked = catalog.value.find((item) => String(item.id) === String(line.item_id))
  if (picked) {
    line.description = picked.description || picked.name || ''
    line.unit_price = Number(picked.cost ?? picked.price ?? 0)
    if (picked.expense_account_id != null) line.expense_account_id = String(picked.expense_account_id)
  } else {
    line.description = ''
    line.unit_price = 0
  }
  recalc(line)
}

function addLine() {
  form.value.items.push(newLine())
}

function removeLine(index) {
  form.value.items.splice(index, 1)
  if (!form.value.items.length) form.value.items.push(newLine())
}

async function initialize() {
  loading.value = true
  error.value = ''
  saveError.value = ''
  form.value = blankForm()
  amountPaid.value = 0
  try {
    const [vendorList, itemList, accountList] = await Promise.all([
      api.get('/vendors'),
      api.get('/items'),
      api.get('/accounts'),
    ])
    vendors.value = asArray(vendorList).slice().sort((a, b) =>
      String(a.name || a.company_name || '').localeCompare(String(b.name || b.company_name || '')),
    )
    catalog.value = asArray(itemList)
    accounts.value = asArray(accountList)
    if (isEdit.value) {
      const bill = await api.get(`/bills/${route.params.id}`)
      amountPaid.value = Number(bill?.amount_paid ?? 0)
      form.value = {
        vendor_id: bill?.vendor_id ?? '',
        bill_date: bill?.bill_date || today(),
        due_date: bill?.due_date || today(),
        status: STATUSES.includes(bill?.status) ? bill.status : 'open',
        memo: bill?.memo ?? '',
        items: (Array.isArray(bill?.items) && bill.items.length ? bill.items : [newLine()]).map((line) => ({
          id: line?.id,
          bill_id: line?.bill_id,
          item_id: line?.item_id ?? '',
          description: line?.description ?? '',
          quantity: line?.quantity ?? 0,
          unit_price: line?.unit_price ?? 0,
          amount: line?.amount ?? 0,
          expense_account_id: line?.expense_account_id == null ? '' : String(line.expense_account_id),
        })),
      }
      form.value.items.forEach(recalc)
    } else if (route.query.vendor_id) {
      form.value.vendor_id = String(route.query.vendor_id)
    }
  } catch (e) {
    error.value = e.message || 'Could not load the bill.'
  } finally {
    loading.value = false
  }
}

function payloadItems() {
  return form.value.items.map((line) => {
    const item = {
      description: String(line.description ?? '').trim(),
      quantity: Number(line.quantity) || 0,
      unit_price: Number(line.unit_price) || 0,
      amount: Number(((Number(line.quantity) || 0) * (Number(line.unit_price) || 0)).toFixed(2)),
      expense_account_id: line.expense_account_id === '' || line.expense_account_id == null
        ? null
        : Number(line.expense_account_id),
    }
    if (line.item_id !== '' && line.item_id != null) item.item_id = Number(line.item_id)
    if (line.id) item.id = line.id
    if (line.bill_id) item.bill_id = line.bill_id
    return item
  })
}

async function save(mode) {
  if (saving.value) return
  saveError.value = ''
  if (!form.value.vendor_id) {
    saveError.value = 'Select a vendor before saving.'
    return
  }
  if (!form.value.bill_date || !form.value.due_date) {
    saveError.value = 'Bill date and due date are required.'
    return
  }
  if (!payloadItems().some((line) => line.description)) {
    saveError.value = 'Add at least one line item with a description.'
    return
  }

  const payload = {
    vendor_id: Number(form.value.vendor_id),
    bill_date: form.value.bill_date,
    due_date: form.value.due_date,
    status: form.value.status,
    memo: String(form.value.memo ?? ''),
    amount_paid: Number(amountPaid.value ?? 0),
    items: payloadItems(),
  }
  if (isEdit.value) payload.id = Number(route.params.id)

  saving.value = true
  try {
    if (isEdit.value) await api.put(`/bills/${route.params.id}`, payload)
    else await api.post('/bills', payload)
    if (mode === 'new') {
      const vendorId = form.value.vendor_id
      const target = {
        path: '/bills/new',
        query: vendorId ? { vendor_id: String(vendorId) } : {},
      }
      if (route.fullPath === router.resolve(target).fullPath) await initialize()
      else await router.push(target)
    } else {
      await router.push('/bills')
    }
  } catch (e) {
    saveError.value = e.message || 'Could not save the bill.'
  } finally {
    saving.value = false
  }
}

async function remove() {
  if (!isEdit.value || saving.value) return
  if (!window.confirm(`Delete bill #${route.params.id}?`)) return
  saveError.value = ''
  saving.value = true
  try {
    await api.del(`/bills/${route.params.id}`)
    await router.push('/bills')
  } catch (e) {
    saveError.value = e.message || 'Could not delete the bill.'
  } finally {
    saving.value = false
  }
}

function cancel() {
  router.push('/bills')
}

let alive = true
onBeforeUnmount(() => { alive = false })
watch(
  () => `${route.params.id ?? ''}|${route.query.vendor_id ?? ''}`,
  () => {
    if (alive && (route.path === '/bills/new' || String(route.params.id ?? ''))) initialize()
  },
)
onMounted(initialize)
</script>

<template>
  <QbdWindow
    title="Bill"
    :subtitle="isEdit ? `Edit Bill #${route.params.id}` : 'New Bill'"
    icon="bills"
  >
    <template #toolbar>
      <button class="btn primary" type="button" :disabled="loading || saving" @click="save('close')">Save &amp; Close</button>
      <button class="btn" type="button" :disabled="loading || saving" @click="save('new')">Save &amp; New</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" :disabled="saving" @click="cancel">Cancel</button>
      <button class="btn" type="button" :disabled="!isEdit || loading || saving" @click="remove"><span class="btn-icon">✕</span> Delete</button>
    </template>

    <p v-if="error" class="error-bar">{{ error }}</p>
    <p v-if="saveError" class="error-bar">{{ saveError }}</p>
    <div v-if="loading" class="notice">Loading bill…</div>
    <template v-else>
      <div class="field-grid">
        <div class="field full">
          <label class="required" for="bill-vendor">Vendor:</label>
          <div class="control">
            <select id="bill-vendor" v-model="form.vendor_id" required>
              <option value="" disabled>Select vendor…</option>
              <option v-for="vendor in vendorOptions" :key="vendor.id" :value="vendor.id">
                {{ vendor.name || vendor.company_name || `#${vendor.id}` }}
              </option>
            </select>
          </div>
        </div>
        <div class="field">
          <label class="required" for="bill-date">Bill Date:</label>
          <div class="control"><input id="bill-date" v-model="form.bill_date" type="date" required /></div>
        </div>
        <div class="field">
          <label class="required" for="bill-due">Due Date:</label>
          <div class="control"><input id="bill-due" v-model="form.due_date" type="date" required /></div>
        </div>
        <div class="field">
          <label for="bill-status">Status:</label>
          <div class="control">
            <select id="bill-status" v-model="form.status">
              <option v-for="status in STATUSES" :key="status">{{ status }}</option>
            </select>
          </div>
        </div>
        <div class="field">
          <label for="bill-memo">Memo:</label>
          <div class="control"><input id="bill-memo" v-model="form.memo" type="text" /></div>
        </div>
      </div>
      <p v-if="!vendors.length" class="notice">
        No vendors yet. <RouterLink to="/vendors">Create a vendor</RouterLink> before saving this bill.
      </p>
      <p v-if="!matchedExpenseAccounts.length && accounts.length" class="hint">
        No expense accounts found; all accounts are available in the line item account column.
      </p>

      <div class="table-caption">
        <strong>Line Items</strong>
        <button class="btn" type="button" :disabled="saving" @click="addLine"><span class="btn-icon">✚</span> Add Line</button>
        <span class="hint">Item cost is used as the default unit price.</span>
      </div>
      <div class="table-wrap">
        <table class="line-items">
          <thead>
            <tr>
              <th>Item</th><th>Description</th><th class="num">Qty</th><th class="num">Unit Price</th>
              <th class="num">Amount</th><th>Expense Account</th><th class="center">Remove</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(line, index) in form.items" :key="index">
              <td>
                <select v-model="line.item_id" :aria-label="`Item for line ${index + 1}`" @change="onItemChange(line)">
                  <option value="">— No item —</option>
                  <option v-for="item in catalog" :key="item.id" :value="item.id">{{ item.name }}</option>
                </select>
              </td>
              <td><input v-model="line.description" type="text" :aria-label="`Description for line ${index + 1}`" /></td>
              <td class="num"><input v-model.number="line.quantity" type="number" min="0" step="0.01" :aria-label="`Quantity for line ${index + 1}`" @input="recalc(line)" /></td>
              <td class="num"><input v-model.number="line.unit_price" type="number" min="0" step="0.01" :aria-label="`Unit price for line ${index + 1}`" @input="recalc(line)" /></td>
              <td class="num"><input :value="money(line.amount)" type="text" readonly tabindex="-1" :aria-label="`Amount for line ${index + 1}`" /></td>
              <td>
                <select v-model="line.expense_account_id" :aria-label="`Expense account for line ${index + 1}`">
                  <option value="">— No account —</option>
                  <option v-for="account in expenseAccounts" :key="account.id" :value="String(account.id)">
                    {{ account.code ? `${account.code} — ` : '' }}{{ account.name || `#${account.id}` }}
                  </option>
                </select>
              </td>
              <td class="center"><button class="row-remove" type="button" title="Remove line" :disabled="saving" @click="removeLine(index)">✕</button></td>
            </tr>
            <tr v-if="!form.items.length"><td class="center" colspan="7">No line items. Use Add Line to add one.</td></tr>
          </tbody>
          <tfoot>
            <tr>
              <th colspan="4" class="num">Total</th><th class="num">{{ money(total) }}</th><th class="num">Balance: {{ money(balance) }}</th><th></th>
            </tr>
          </tfoot>
        </table>
      </div>
      <p v-if="isEdit && amountPaid > 0" class="hint">Previously paid: {{ money(amountPaid) }} — retained when you save.</p>
    </template>
  </QbdWindow>
</template>
