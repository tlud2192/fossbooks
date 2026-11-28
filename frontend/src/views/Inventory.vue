<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { api } from '../api'
import QbdWindow from '../components/QbdWindow.vue'
import QbdDialog from '../components/QbdDialog.vue'
import { downloadCsv } from '../utils/export'

const valuation = ref([])
const items = ref([])
const transactions = ref([])
const itemFilter = ref('')
const error = ref('')
const notice = ref('')
const saving = ref(false)

const adjustmentOpen = ref(false)
const adjustmentForm = ref(blankAdjustment())

function today() {
  return new Date().toISOString().slice(0, 10)
}

function blankAdjustment() {
  return { item_id: '', date: today(), quantity: 0, unit_cost: 0, memo: '' }
}

const asArray = (value) => (Array.isArray(value) ? value : [])
const money = (value) => `$${Number(value ?? 0).toFixed(2)}`
const number = (value) => Number(value ?? 0)

const itemById = computed(() => Object.fromEntries(items.value.map((item) => [String(item.id), item])))

const totals = computed(() => ({
  quantity: valuation.value.reduce((sum, row) => sum + number(row.quantity), 0),
  value: valuation.value.reduce((sum, row) => sum + number(row.total_value), 0),
}))

const isLowStock = (row) => {
  const item = itemById.value[String(row.item_id)]
  if (!item) return false
  const reorderPoint = number(item.reorder_point)
  if (reorderPoint <= 0) return false
  const onHand = number(item.quantity_on_hand ?? row.quantity)
  return onHand <= reorderPoint
}

const itemName = (row) => row.item_name || itemById.value[String(row.item_id)]?.name || `Item #${row.item_id ?? '—'}`

// Sale rows store quantity as a negative draw-down; show COGS as a positive amount.
const cogsFor = (row) => String(row.type || '') === 'sale'
  ? Math.abs(number(row.quantity) * number(row.unit_cost))
  : 0

async function loadValuation() {
  const result = await api.get('/inventory/valuation')
  valuation.value = asArray(result?.rows)
}

async function loadItems() {
  items.value = asArray(await api.get('/items')).slice().sort((a, b) =>
    String(a.name || '').localeCompare(String(b.name || '')),
  )
}

async function loadTransactions() {
  const query = itemFilter.value ? `?item_id=${encodeURIComponent(itemFilter.value)}` : ''
  transactions.value = asArray(await api.get(`/inventory/transactions${query}`))
}

async function load() {
  error.value = ''
  try {
    await Promise.all([loadItems(), loadValuation(), loadTransactions()])
  } catch (e) {
    error.value = e.message || 'Could not load inventory.'
  }
}

async function refreshTransactions() {
  error.value = ''
  try {
    await loadTransactions()
  } catch (e) {
    transactions.value = []
    error.value = e.message || 'Could not load inventory transactions.'
  }
}

function openAdjustment() {
  notice.value = ''
  adjustmentForm.value = blankAdjustment()
  adjustmentOpen.value = true
}

async function saveAdjustment() {
  if (saving.value) return
  error.value = ''
  const form = adjustmentForm.value
  if (!form.item_id) {
    error.value = 'Select an item to adjust.'
    return
  }
  if (!form.date) {
    error.value = 'Choose an adjustment date.'
    return
  }
  const quantity = Number(form.quantity)
  if (!Number.isFinite(quantity) || quantity === 0) {
    error.value = 'Enter a non-zero quantity (+ to increase, − to decrease).'
    return
  }
  const unitCost = Number(form.unit_cost)
  if (!Number.isFinite(unitCost) || unitCost < 0) {
    error.value = 'Enter a valid unit cost.'
    return
  }

  saving.value = true
  try {
    const result = await api.post('/inventory/adjustments', {
      item_id: Number(form.item_id),
      date: form.date,
      quantity,
      unit_cost: unitCost,
      memo: String(form.memo || '').trim(),
    })
    adjustmentOpen.value = false
    notice.value = `Inventory adjustment recorded${result?.id ? ` (#${result.id})` : ''}.`
    await load()
  } catch (e) {
    error.value = e.message || 'Could not save the inventory adjustment.'
  } finally {
    saving.value = false
  }
}

function exportList() {
  downloadCsv('inventory-valuation.csv', [
    { label: 'Item', value: itemName },
    { label: 'SKU', key: 'sku' },
    { label: 'Qty on Hand', key: 'quantity' },
    { label: 'Unit Cost', key: 'cost' },
    { label: 'Total Value', key: 'total_value' },
    { label: 'Low Stock', value: (row) => (isLowStock(row) ? 'Yes' : 'No') },
  ], valuation.value)
}

function printList() {
  window.print()
}

watch(itemFilter, refreshTransactions)
onMounted(load)
</script>

<template>
  <QbdWindow title="Inventory" subtitle="Valuation and Transactions" icon="inventory">
    <template #toolbar>
      <button class="btn primary" type="button" @click="openAdjustment"><span class="btn-icon">✚</span> New Adjustment</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" @click="load"><span class="btn-icon">↻</span> Refresh</button>
      <button class="btn" type="button" @click="exportList"><span class="btn-icon">⇩</span> Export CSV</button>
      <button class="btn" type="button" @click="printList"><span class="btn-icon">🖨</span> Print</button>
    </template>

    <p v-if="error" class="error-bar">{{ error }}</p>
    <p v-if="notice" class="notice">{{ notice }}</p>
    <p class="notice">Receiving a purchase order adds the received items to inventory automatically.</p>

    <div class="table-caption">
      <strong>{{ valuation.length }}</strong> item(s) &nbsp;·&nbsp; Qty on hand: <strong>{{ totals.quantity }}</strong>
      &nbsp;·&nbsp; Total value: <strong>{{ money(totals.value) }}</strong>
      <span v-if="!valuation.length && !error" class="hint">Inventory appears after items have costs and stock transactions.</span>
    </div>
    <div class="table-wrap">
      <table class="data-table">
        <thead>
          <tr><th>Item</th><th>SKU</th><th class="num">Qty on Hand</th><th class="num">Unit Cost</th><th class="num">Total Value</th><th class="center">Stock</th></tr>
        </thead>
        <tbody>
          <tr v-for="row in valuation" :key="row.item_id">
            <td class="bold">{{ itemName(row) }}</td>
            <td>{{ row.sku || itemById[String(row.item_id)]?.sku || '—' }}</td>
            <td class="num" :class="{ negative: isLowStock(row) }">{{ number(row.quantity) }}</td>
            <td class="num">{{ money(row.cost) }}</td>
            <td class="num">{{ money(row.total_value) }}</td>
            <td class="center"><span v-if="isLowStock(row)" class="tag negative">Low stock</span><span v-else class="tag">OK</span></td>
          </tr>
          <tr v-if="!valuation.length"><td class="center" colspan="6">No inventory valuation records.</td></tr>
        </tbody>
        <tfoot v-if="valuation.length">
          <tr>
            <th colspan="2" class="num">Total</th>
            <th class="num">{{ totals.quantity }}</th>
            <th></th>
            <th class="num">{{ money(totals.value) }}</th>
            <th></th>
          </tr>
        </tfoot>
      </table>
    </div>

    <div class="table-caption" style="margin-top: 10px"><strong>Inventory Transactions</strong></div>
    <div class="report-toolbar">
      <label for="inventory-item-filter">Item:</label>
      <select id="inventory-item-filter" v-model="itemFilter">
        <option value="">— All items —</option>
        <option v-for="item in items" :key="item.id" :value="String(item.id)">{{ item.name || `Item #${item.id}` }}</option>
      </select>
      <span class="hint">{{ transactions.length }} transaction(s)</span>
    </div>
    <div class="table-wrap">
      <table class="data-table">
        <thead>
          <tr><th>Date</th><th>Item</th><th>Type</th><th class="num">Qty</th><th class="num">Unit Cost</th><th class="num">COGS</th><th>Reference</th><th>Memo</th></tr>
        </thead>
        <tbody>
          <tr v-for="transaction in transactions" :key="transaction.id">
            <td>{{ transaction.date || '—' }}</td>
            <td>{{ transaction.item_name || itemById[String(transaction.item_id)]?.name || (transaction.item_id ? `Item #${transaction.item_id}` : '—') }}</td>
            <td><span class="tag">{{ transaction.type || '—' }}</span></td>
            <td class="num" :class="number(transaction.quantity) < 0 ? 'negative' : ''">{{ number(transaction.quantity) }}</td>
            <td class="num">{{ money(transaction.unit_cost) }}</td>
            <td class="num">{{ money(cogsFor(transaction)) }}</td>
            <td>{{ transaction.reference || '—' }}</td>
            <td>{{ transaction.memo || '—' }}</td>
          </tr>
          <tr v-if="!transactions.length"><td class="center" colspan="8">No inventory transactions found.</td></tr>
        </tbody>
      </table>
    </div>
  </QbdWindow>

  <QbdDialog title="New Inventory Adjustment" icon="inventory" :open="adjustmentOpen" @close="adjustmentOpen = false">
    <form id="inventory-adjustment-form" class="field-grid" @submit.prevent="saveAdjustment">
      <div class="field full">
        <label class="required" for="adjust-item">Item:</label>
        <div class="control">
          <select id="adjust-item" v-model="adjustmentForm.item_id" required>
            <option value="" disabled>Select item…</option>
            <option v-for="item in items" :key="item.id" :value="String(item.id)">{{ item.name || `Item #${item.id}` }}</option>
          </select>
        </div>
      </div>
      <div class="field">
        <label class="required" for="adjust-date">Date:</label>
        <div class="control"><input id="adjust-date" v-model="adjustmentForm.date" type="date" required /></div>
      </div>
      <div class="field">
        <label class="required" for="adjust-quantity">Quantity:</label>
        <div class="control"><input id="adjust-quantity" v-model.number="adjustmentForm.quantity" type="number" step="1" required /></div>
      </div>
      <div class="field">
        <label for="adjust-cost">Unit Cost:</label>
        <div class="control"><input id="adjust-cost" v-model.number="adjustmentForm.unit_cost" type="number" min="0" step="0.01" /></div>
      </div>
      <div class="field">
        <label for="adjust-memo">Memo:</label>
        <div class="control"><input id="adjust-memo" v-model="adjustmentForm.memo" type="text" /></div>
      </div>
    </form>
    <p class="hint">Use a positive quantity to increase stock and a negative quantity to decrease it.</p>
    <p v-if="error" class="error-bar">{{ error }}</p>
    <template #footer>
      <button class="btn primary" type="submit" form="inventory-adjustment-form" :disabled="saving">Save Adjustment</button>
      <button class="btn" type="button" :disabled="saving" @click="adjustmentOpen = false">Cancel</button>
    </template>
  </QbdDialog>
</template>
