<script setup>
import { computed, onMounted, ref } from 'vue'
import { api } from '../api'
import QbdWindow from '../components/QbdWindow.vue'
import QbdDialog from '../components/QbdDialog.vue'
import { downloadCsv } from '../utils/export'

const items = ref([])
const accounts = ref([])
const error = ref('')
const formError = ref('')
const search = ref('')
const selected = ref(null)
const dialogOpen = ref(false)
const editingId = ref(null)
const saving = ref(false)

const blank = () => ({
  name: '',
  type: 'service',
  description: '',
  price: 0,
  cost: 0,
  income_account_id: '',
  sku: '',
  track_inventory: false,
  quantity_on_hand: 0,
  reorder_point: 0,
  inventory_account_id: '',
  preferred_vendor_id: '',
  active: true,
})
const form = ref(blank())

const asArray = (value) => (Array.isArray(value) ? value : [])
const toId = (value) => (value === '' || value == null ? null : Number(value))
const money = (value) => `$${Number(value ?? 0).toFixed(2)}`

const accountNames = computed(() =>
  Object.fromEntries(
    accounts.value.map((account) => [String(account.id), account.name || account.code || `#${account.id}`]),
  ),
)
const incomeAccountFor = (item) => accountNames.value[String(item.income_account_id)] || '—'

const visible = computed(() => {
  const query = search.value.trim().toLowerCase()
  if (!query) return items.value
  return items.value.filter((item) =>
    [
      item.name,
      item.type,
      item.description,
      incomeAccountFor(item),
      item.active ? 'active yes' : 'inactive no',
    ].some((value) => String(value ?? '').toLowerCase().includes(query)),
  )
})

async function load() {
  error.value = ''
  const previousId = selected.value?.id
  try {
    const [itemList, accountList] = await Promise.all([api.get('/items'), api.get('/accounts')])
    items.value = asArray(itemList).slice().sort((a, b) => String(a.name || '').localeCompare(String(b.name || '')))
    accounts.value = asArray(accountList)
    selected.value = items.value.find((item) => String(item.id) === String(previousId)) || null
  } catch (e) {
    error.value = e.message || 'Could not load items.'
  }
}

function openNew() {
  form.value = blank()
  editingId.value = null
  formError.value = ''
  dialogOpen.value = true
}

function openEdit(item = selected.value) {
  if (!item) return
  form.value = {
    name: item.name || '',
    type: item.type === 'product' ? 'product' : 'service',
    description: item.description || '',
    price: Number(item.price ?? 0),
    cost: Number(item.cost ?? 0),
    income_account_id: item.income_account_id == null ? '' : String(item.income_account_id),
    sku: item.sku || '',
    track_inventory: item.track_inventory === true,
    quantity_on_hand: Number(item.quantity_on_hand ?? 0),
    reorder_point: Number(item.reorder_point ?? 0),
    inventory_account_id: item.inventory_account_id == null ? '' : String(item.inventory_account_id),
    preferred_vendor_id: item.preferred_vendor_id == null ? '' : String(item.preferred_vendor_id),
    active: item.active !== false,
  }
  editingId.value = item.id
  formError.value = ''
  dialogOpen.value = true
}

async function save() {
  if (saving.value) return
  formError.value = ''
  const name = String(form.value.name || '').trim()
  if (!name) {
    formError.value = 'Enter an item name.'
    return
  }
  const price = Number(form.value.price)
  if (!Number.isFinite(price) || price < 0) {
    formError.value = 'Enter a valid price.'
    return
  }
  const cost = Number(form.value.cost)
  if (!Number.isFinite(cost) || cost < 0) {
    formError.value = 'Enter a valid cost.'
    return
  }
  const editing = items.value.find((item) => String(item.id) === String(editingId.value))
  const payload = {
    name,
    type: form.value.type,
    description: String(form.value.description || '').trim(),
    price,
    cost,
    income_account_id: toId(form.value.income_account_id),
    sku: String(form.value.sku || '').trim(),
    track_inventory: Boolean(form.value.track_inventory),
    quantity_on_hand: Number(form.value.quantity_on_hand) || 0,
    reorder_point: Number(form.value.reorder_point) || 0,
    inventory_account_id: toId(form.value.inventory_account_id),
    preferred_vendor_id: toId(form.value.preferred_vendor_id),
    active: Boolean(form.value.active),
  }
  if (editing) payload.created_at = editing.created_at

  saving.value = true
  try {
    if (editingId.value != null) await api.put(`/items/${editingId.value}`, payload)
    else await api.post('/items', payload)
    dialogOpen.value = false
    await load()
  } catch (e) {
    formError.value = e.message || 'Could not save item.'
  } finally {
    saving.value = false
  }
}

async function removeSelected() {
  if (!selected.value) return
  if (!window.confirm(`Delete item "${selected.value.name || `#${selected.value.id}`}"?`)) return
  error.value = ''
  try {
    await api.del(`/items/${selected.value.id}`)
    selected.value = null
    await load()
  } catch (e) {
    error.value = e.message || 'Could not delete item.'
  }
}

function exportList() {
  downloadCsv(
    'items.csv',
    [
      { label: 'Name', key: 'name' },
      { label: 'Type', key: 'type' },
      { label: 'Description', key: 'description' },
      { label: 'Price', key: 'price' },
      { label: 'Cost', key: 'cost' },
      { label: 'Income Account', value: (row) => incomeAccountFor(row) },
      { label: 'Active', value: (row) => (row.active === false ? 'No' : 'Yes') },
    ],
    visible.value,
  )
}

function printList() {
  window.print()
}

onMounted(load)
</script>

<template>
  <QbdWindow title="Item List" subtitle="Items and Services" icon="items">
    <template #toolbar>
      <button class="btn primary" type="button" @click="openNew"><span class="btn-icon">✚</span> New Item</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" :disabled="!selected" @click="openEdit(selected)">Edit</button>
      <button class="btn" type="button" :disabled="!selected" @click="removeSelected">Delete</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" @click="load"><span class="btn-icon">↻</span> Refresh</button>
      <button class="btn" type="button" @click="exportList"><span class="btn-icon">⇩</span> Export CSV</button>
      <button class="btn" type="button" @click="printList"><span class="btn-icon">🖨</span> Print</button>
      <span class="toolbar-search"><label for="item-search">Search:</label><input id="item-search" v-model="search" type="text" placeholder="Find item…" /></span>
    </template>

    <p v-if="error" class="error-bar">{{ error }}</p>
    <div class="table-caption">
      <strong>{{ visible.length }}</strong> item(s)
      <span v-if="!accounts.length" class="hint"><RouterLink to="/accounts">Set up income accounts first.</RouterLink></span>
    </div>
    <div class="table-wrap">
      <table class="data-table">
        <thead>
          <tr><th>Name</th><th>Type</th><th>Description</th><th>Account</th><th class="num">Price</th><th class="num">Cost</th><th class="center">Active</th></tr>
        </thead>
        <tbody>
          <tr
            v-for="item in visible"
            :key="item.id"
            :class="{ selected: selected && String(selected.id) === String(item.id) }"
            @click="selected = item"
            @dblclick="openEdit(item)"
          >
            <td class="bold">{{ item.name || '—' }}</td>
            <td><span class="tag">{{ item.type || 'service' }}</span></td>
            <td>{{ item.description || '—' }}</td>
            <td>{{ incomeAccountFor(item) }}</td>
            <td class="num">{{ money(item.price) }}</td>
            <td class="num">{{ money(item.cost) }}</td>
            <td class="center" :class="item.active === false ? 'muted' : 'positive'">{{ item.active === false ? 'No' : 'Yes' }}</td>
          </tr>
          <tr v-if="!visible.length"><td class="center" colspan="7">No items found.</td></tr>
        </tbody>
      </table>
    </div>
  </QbdWindow>

  <QbdDialog :title="editingId != null ? 'Edit Item' : 'New Item'" icon="items" :open="dialogOpen" @close="dialogOpen = false">
    <form id="item-form" class="field-grid" @submit.prevent="save">
      <div class="field full">
        <label class="required" for="item-name">Item Name:</label>
        <div class="control"><input id="item-name" v-model="form.name" type="text" required /></div>
      </div>
      <div class="field">
        <label for="item-type">Type:</label>
        <div class="control">
          <select id="item-type" v-model="form.type">
            <option value="service">Service</option>
            <option value="product">Product</option>
          </select>
        </div>
      </div>
      <div class="field">
        <label class="required" for="item-price">Price:</label>
        <div class="control"><input id="item-price" v-model.number="form.price" type="number" min="0" step="0.01" required /></div>
      </div>
      <div class="field">
        <label for="item-cost">Cost:</label>
        <div class="control"><input id="item-cost" v-model.number="form.cost" type="number" min="0" step="0.01" /></div>
      </div>
      <div class="field full">
        <label for="item-income-account">Income Account:</label>
        <div class="control">
          <select id="item-income-account" v-model="form.income_account_id">
            <option value="">— No account —</option>
            <option v-for="account in accounts" :key="account.id" :value="String(account.id)">
              {{ account.code ? `${account.code} — ` : '' }}{{ account.name || `#${account.id}` }}
            </option>
          </select>
        </div>
      </div>
      <div class="field full">
        <label for="item-description">Description:</label>
        <div class="control"><input id="item-description" v-model="form.description" type="text" /></div>
      </div>
      <div class="field check full">
        <label for="item-active">Active</label>
        <div class="control"><input id="item-active" v-model="form.active" type="checkbox" /></div>
      </div>
    </form>
    <p v-if="formError" class="error-bar">{{ formError }}</p>
    <template #footer>
      <button class="btn primary" type="submit" form="item-form" :disabled="saving">Save &amp; Close</button>
      <button class="btn" type="button" @click="dialogOpen = false">Cancel</button>
    </template>
  </QbdDialog>
</template>
