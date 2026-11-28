<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api'
import QbdWindow from '../components/QbdWindow.vue'
import QbdDialog from '../components/QbdDialog.vue'
import { downloadCsv } from '../utils/export'

const router = useRouter()
const orders = ref([])
const error = ref('')
const notice = ref('')
const search = ref('')
const selectedId = ref(null)
const saving = ref(false)

const receiveOpen = ref(false)
const receiveForm = ref({ bill: true, date: today() })

const STATUSES = ['draft', 'sent', 'received', 'closed']

function today() {
  return new Date().toISOString().slice(0, 10)
}

const asArray = (value) => (Array.isArray(value) ? value : [])
const money = (value) => `$${Number(value ?? 0).toFixed(2)}`
const vendorName = (order) => order?.vendor_name || (order?.vendor_id ? `Vendor #${order.vendor_id}` : 'Unassigned')
const statusFor = (order) => (STATUSES.includes(order?.status) ? order.status : 'draft')

const visible = computed(() => {
  const query = search.value.trim().toLowerCase()
  if (!query) return orders.value
  return orders.value.filter((order) =>
    [order.id, vendorName(order), order.po_date, order.expected_date, statusFor(order), order.memo]
      .some((value) => String(value ?? '').toLowerCase().includes(query)),
  )
})

const selected = computed(() => orders.value.find((order) => order.id === selectedId.value) || null)

const totals = computed(() => ({
  count: visible.value.length,
  total: visible.value.reduce((sum, order) => sum + Number(order.total ?? 0), 0),
}))

async function load() {
  error.value = ''
  try {
    orders.value = asArray(await api.get('/purchase-orders'))
    if (!orders.value.some((order) => order.id === selectedId.value)) selectedId.value = null
  } catch (e) {
    error.value = e.message || 'Could not load purchase orders.'
  }
}

function newOrder() {
  router.push('/purchase-orders/new')
}

function editOrder(row = selected.value) {
  if (!row?.id) return
  router.push(`/purchase-orders/${row.id}/edit`)
}

function openReceive() {
  if (!selected.value) return
  notice.value = ''
  receiveForm.value = { bill: true, date: today() }
  receiveOpen.value = true
}

async function receive() {
  const order = selected.value
  if (!order || saving.value) return
  if (!receiveForm.value.date) {
    error.value = 'Choose a receive date.'
    return
  }
  saving.value = true
  error.value = ''
  try {
    const result = await api.post(`/purchase-orders/${order.id}/receive`, {
      bill: Boolean(receiveForm.value.bill),
      date: receiveForm.value.date,
    })
    receiveOpen.value = false
    const billNumber = result?.bill?.id
    notice.value = `Purchase order #${order.id} was received${billNumber ? ` and bill #${billNumber} was created` : ''}.`
    await load()
  } catch (e) {
    error.value = e.message || 'Could not receive this purchase order.'
  } finally {
    saving.value = false
  }
}

async function remove() {
  const row = selected.value
  if (!row) return
  if (!window.confirm(`Delete purchase order #${row.id}?`)) return
  notice.value = ''
  error.value = ''
  try {
    await api.del(`/purchase-orders/${row.id}`)
    selectedId.value = null
    await load()
  } catch (e) {
    error.value = e.message || 'Could not delete the purchase order.'
  }
}

function exportList() {
  downloadCsv('purchase-orders.csv', [
    { label: 'PO #', key: 'id' },
    { label: 'Vendor', value: vendorName },
    { label: 'PO Date', key: 'po_date' },
    { label: 'Expected', key: 'expected_date' },
    { label: 'Status', value: statusFor },
    { label: 'Total', key: 'total' },
  ], visible.value)
}

function printList() {
  window.print()
}

onMounted(load)
</script>

<template>
  <QbdWindow title="Purchase Orders" subtitle="Create Purchase Orders" icon="purchase-orders">
    <template #toolbar>
      <button class="btn primary" type="button" @click="newOrder"><span class="btn-icon">✚</span> New PO</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" :disabled="!selected" @click="editOrder(selected)">Edit</button>
      <button class="btn" type="button" :disabled="!selected || ['received', 'closed'].includes(statusFor(selected))" @click="openReceive">Receive</button>
      <button class="btn" type="button" :disabled="!selected" @click="remove"><span class="btn-icon">✕</span> Delete</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" @click="load"><span class="btn-icon">↻</span> Refresh</button>
      <button class="btn" type="button" @click="exportList"><span class="btn-icon">⇩</span> Export CSV</button>
      <button class="btn" type="button" @click="printList"><span class="btn-icon">🖨</span> Print</button>
      <span class="toolbar-search"><label for="po-search">Search:</label><input id="po-search" v-model="search" type="text" placeholder="Find purchase order…" /></span>
    </template>

    <p v-if="error" class="error-bar">{{ error }}</p>
    <p v-if="notice" class="notice">{{ notice }}</p>
    <div class="table-caption">
      <strong>{{ visible.length }}</strong> purchase order(s) &nbsp;·&nbsp; Total: <strong>{{ money(totals.total) }}</strong>
      <span v-if="!orders.length && !error" class="hint">Use New PO to create the first purchase order.</span>
    </div>
    <div class="table-wrap">
      <table class="data-table">
        <thead>
          <tr>
            <th class="center">#</th><th>Vendor</th><th>Date</th><th>Expected</th><th>Status</th><th class="num">Total</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="order in visible"
            :key="order.id"
            :class="{ selected: selectedId === order.id, 'row-link': true }"
            @click="selectedId = order.id"
            @dblclick="editOrder(order)"
          >
            <td class="center">{{ order.id }}</td>
            <td class="bold">{{ vendorName(order) }}</td>
            <td>{{ order.po_date || '—' }}</td>
            <td>{{ order.expected_date || '—' }}</td>
            <td><span class="tag" :class="`status--${statusFor(order)}`">{{ statusFor(order) }}</span></td>
            <td class="num">{{ money(order.total) }}</td>
          </tr>
          <tr v-if="!visible.length"><td class="center" colspan="6">No purchase orders found.</td></tr>
        </tbody>
        <tfoot v-if="visible.length">
          <tr><th colspan="5" class="num">Total</th><th class="num">{{ money(totals.total) }}</th></tr>
        </tfoot>
      </table>
    </div>
  </QbdWindow>

  <QbdDialog
    title="Receive Items"
    icon="purchase-orders"
    :open="receiveOpen"
    @close="receiveOpen = false"
  >
    <p class="notice">Receiving this purchase order adds the ordered items to inventory.</p>
    <form id="receive-po-form" class="field-grid" @submit.prevent="receive">
      <div class="field full">
        <label>PO #:</label>
        <div class="control"><input type="text" :value="selected ? `#${selected.id} — ${vendorName(selected)}` : ''" readonly /></div>
      </div>
      <div class="field">
        <label for="receive-date">Receive Date:</label>
        <div class="control"><input id="receive-date" v-model="receiveForm.date" type="date" required /></div>
      </div>
      <div class="field check">
        <label for="receive-bill">Create bill</label>
        <div class="control"><input id="receive-bill" v-model="receiveForm.bill" type="checkbox" /></div>
      </div>
    </form>
    <p v-if="error" class="error-bar">{{ error }}</p>
    <template #footer>
      <button class="btn primary" type="submit" form="receive-po-form" :disabled="saving">Receive</button>
      <button class="btn" type="button" :disabled="saving" @click="receiveOpen = false">Cancel</button>
    </template>
  </QbdDialog>
</template>
