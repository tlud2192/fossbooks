<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api'
import QbdWindow from '../components/QbdWindow.vue'
import NavIcon from '../components/NavIcon.vue'

const router = useRouter()
const today = new Date().toISOString().slice(0, 10)
const error = ref('')
const loading = ref(false)

const sections = ref([
  { key: 'bills', label: 'Bills Due', icon: 'bills', path: '/bills', rows: [] },
  { key: 'invoices', label: 'Overdue Invoices', icon: 'invoices', path: '/invoices', rows: [] },
  { key: 'estimates', label: 'Estimates Awaiting Action', icon: 'estimates', path: '/estimates', rows: [] },
  { key: 'stock', label: 'Low Stock Items', icon: 'inventory', path: '/inventory', rows: [] },
  { key: 'bank', label: 'Uncleared Transactions', icon: 'banking', path: '/banking', rows: [] },
])

const totalCount = computed(() => sections.value.reduce((sum, section) => sum + section.rows.length, 0))
const money = (value) => `$${Number(value ?? 0).toFixed(2)}`
const asArray = (value) => (Array.isArray(value) ? value : [])

async function load() {
  loading.value = true
  error.value = ''
  try {
    const [billList, invoiceList, estimateList, itemList, bankList] = await Promise.allSettled([
      api.get('/bills'),
      api.get('/invoices'),
      api.get('/estimates'),
      api.get('/items'),
      api.get('/bank-transactions'),
    ])
    const value = (result) => (result.status === 'fulfilled' ? asArray(result.value) : [])

    const bills = value(billList).filter((row) => row.status !== 'paid' && row.status !== 'draft')
    const invoices = value(invoiceList).filter((row) => (
      row.status === 'overdue' || (row.status !== 'paid' && row.status !== 'draft' && String(row.due_date || '') < today)
    ))
    const estimates = value(estimateList).filter((row) => ['draft', 'sent'].includes(row.status))
    const stock = value(itemList).filter((row) => (
      row.track_inventory && Number(row.reorder_point) > 0 && Number(row.quantity_on_hand) <= Number(row.reorder_point)
    ))
    const bank = value(bankList).filter((row) => row.cleared === false)

    sections.value = [
      { key: 'bills', label: 'Bills Due', icon: 'bills', path: '/bills', rows: bills.map((row) => ({ id: row.id, name: row.vendor_name || `Vendor #${row.vendor_id ?? ''}`, date: row.due_date || row.bill_date, amount: row.total })) },
      { key: 'invoices', label: 'Overdue Invoices', icon: 'invoices', path: '/invoices', rows: invoices.map((row) => ({ id: row.id, name: row.customer_name || `Customer #${row.customer_id ?? ''}`, date: row.due_date, amount: row.total })) },
      { key: 'estimates', label: 'Estimates Awaiting Action', icon: 'estimates', path: '/estimates', rows: estimates.map((row) => ({ id: row.id, name: row.customer_name || `Customer #${row.customer_id ?? ''}`, date: row.expiration_date || row.estimate_date, amount: row.total })) },
      { key: 'stock', label: 'Low Stock Items', icon: 'inventory', path: '/inventory', rows: stock.map((row) => ({ id: row.id, name: row.name, date: '', amount: row.quantity_on_hand })) },
      { key: 'bank', label: 'Uncleared Transactions', icon: 'banking', path: '/banking', rows: bank.map((row) => ({ id: row.id, name: row.payee || row.memo || row.type, date: row.date, amount: row.amount })) },
    ]
  } catch (e) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}

function printPage() {
  window.print()
}

onMounted(load)
</script>

<template>
  <QbdWindow title="Reminders" subtitle="Sample Company, Inc." icon="reports">
    <template #toolbar>
      <button class="btn" type="button" :disabled="loading" @click="load"><span class="btn-icon">↻</span> Refresh</button>
      <button class="btn" type="button" @click="router.push('/')"><span class="btn-icon">⌂</span> Home</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" @click="printPage"><span class="btn-icon">🖨</span> Print</button>
    </template>

    <p v-if="error" class="error-bar">{{ error }}</p>
    <p v-if="loading" class="hint">Checking for reminders…</p>
    <div v-else class="notice">{{ totalCount }} item{{ totalCount === 1 ? '' : 's' }} need your attention.</div>

    <div class="reminder-grid">
      <section v-for="section in sections" :key="section.key" class="detail-card reminder-card">
        <h3>
          <NavIcon :name="section.icon" :size="14" />
          {{ section.label }}
          <span class="spacer"></span>
          <span class="tag">{{ section.rows.length }}</span>
        </h3>
        <div v-for="row in section.rows.slice(0, 8)" :key="row.id" class="detail-row">
          <span class="label">{{ row.name }}<small v-if="row.date"> · {{ row.date }}</small></span>
          <span class="value">{{ section.key === 'stock' ? Number(row.amount ?? 0).toFixed(0) : money(row.amount) }}</span>
        </div>
        <p v-if="!section.rows.length" class="empty-state">Nothing to show.</p>
        <div class="detail-actions">
          <button class="btn" type="button" @click="router.push(section.path)">Open {{ section.label }}</button>
        </div>
      </section>
    </div>
  </QbdWindow>
</template>
