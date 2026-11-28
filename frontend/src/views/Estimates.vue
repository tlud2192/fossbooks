<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api'
import QbdWindow from '../components/QbdWindow.vue'
import { downloadCsv } from '../utils/export'

const router = useRouter()
const estimates = ref([])
const error = ref('')
const notice = ref('')
const search = ref('')
const selectedId = ref(null)
const busy = ref(false)

const asArray = (value) => (Array.isArray(value) ? value : [])
const money = (value) => `$${Number(value ?? 0).toFixed(2)}`

const customerName = (estimate) =>
  estimate?.customer_name || (estimate?.customer_id ? `Customer #${estimate.customer_id}` : 'Unassigned')

const statusLabels = {
  draft: 'Draft',
  sent: 'Sent',
  accepted: 'Accepted',
  rejected: 'Rejected',
  converted: 'Converted',
}
const statusStyles = {
  draft: { background: '#f1f2f4', borderColor: '#c5cdd5', color: '#5c6874' },
  sent: { background: '#e6f0fb', borderColor: '#a9c8e8', color: '#245c94' },
  accepted: { background: '#e4f3e9', borderColor: '#a3cfb0', color: '#26653a' },
  rejected: { background: '#fdeae7', borderColor: '#e5b0a9', color: '#9c3427' },
  converted: { background: '#e4f3e9', borderColor: '#a3cfb0', color: '#26653a' },
}
const statusKey = (status) => {
  const key = String(status ?? '').toLowerCase()
  return key in statusStyles ? key : 'draft'
}
const statusLabel = (status) => statusLabels[statusKey(status)]
const statusClass = (status) => `status--${statusKey(status)}`
const statusStyle = (status) => statusStyles[statusKey(status)]

const visible = computed(() => {
  const query = search.value.trim().toLowerCase()
  if (!query) return estimates.value
  return estimates.value.filter((estimate) =>
    [estimate.id, customerName(estimate), estimate.estimate_date, estimate.expiration_date,
      estimate.status, estimate.memo, estimate.message, estimate.total]
      .some((value) => String(value ?? '').toLowerCase().includes(query)),
  )
})
const selected = computed(() => estimates.value.find((estimate) => estimate.id === selectedId.value) || null)
const totals = computed(() => visible.value.reduce(
  (sum, estimate) => sum + Number(estimate?.total ?? 0),
  0,
))
const canAccept = computed(() => Boolean(selected.value) && !['accepted', 'converted'].includes(statusKey(selected.value.status)))

async function load() {
  error.value = ''
  try {
    estimates.value = asArray(await api.get('/estimates'))
    if (!estimates.value.some((estimate) => estimate.id === selectedId.value)) selectedId.value = null
  } catch (e) {
    error.value = e.message
  }
}

function newEstimate() {
  router.push('/estimates/new')
}

function editEstimate(row) {
  if (!row?.id) return
  router.push(`/estimates/${row.id}/edit`)
}

async function accept() {
  const row = selected.value
  if (!row?.id || busy.value) return
  if (!window.confirm(`Accept estimate #${row.id} for ${customerName(row)}?`)) return
  busy.value = true
  error.value = ''
  notice.value = ''
  try {
    await api.post(`/estimates/${row.id}/accept`)
    notice.value = `Estimate #${row.id} accepted.`
    await load()
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}

async function convert() {
  const row = selected.value
  if (!row?.id || busy.value) return
  if (!window.confirm(`Convert estimate #${row.id} to an invoice?`)) return
  busy.value = true
  error.value = ''
  notice.value = ''
  try {
    const result = await api.post(`/estimates/${row.id}/convert`)
    const invoiceId = result?.invoice?.id ?? result?.id
    notice.value = invoiceId
      ? `Estimate #${row.id} converted to invoice #${invoiceId}.`
      : `Estimate #${row.id} converted to an invoice.`
    await load()
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}

async function remove() {
  const row = selected.value
  if (!row?.id || busy.value) return
  if (!window.confirm(`Delete estimate #${row.id}?`)) return
  busy.value = true
  error.value = ''
  try {
    await api.del(`/estimates/${row.id}`)
    selectedId.value = null
    await load()
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}

function exportList() {
  downloadCsv('estimates.csv', [
    { label: 'Estimate #', key: 'id' },
    { label: 'Customer', value: (row) => customerName(row) },
    { label: 'Date', key: 'estimate_date' },
    { label: 'Expires', key: 'expiration_date' },
    { label: 'Status', value: (row) => statusLabel(row.status) },
    { label: 'Total', key: 'total' },
    { label: 'Memo', key: 'memo' },
  ], visible.value)
}

function printList() {
  window.print()
}

onMounted(load)
</script>

<template>
  <QbdWindow title="Estimates" subtitle="Create Estimates" icon="estimates">
    <template #toolbar>
      <button class="btn primary" type="button" @click="newEstimate"><span class="btn-icon">✚</span> New Estimate</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" :disabled="!selected || busy" @click="editEstimate(selected)">Edit</button>
      <button class="btn" type="button" :disabled="!canAccept || busy" title="Accept this estimate" @click="accept"><span class="btn-icon">✓</span> Accept</button>
      <button class="btn" type="button" :disabled="!selected || busy" @click="convert"><span class="btn-icon">⇄</span> Convert to Invoice</button>
      <button class="btn" type="button" :disabled="!selected || busy" @click="remove"><span class="btn-icon">✕</span> Delete</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" :disabled="busy" @click="load"><span class="btn-icon">↻</span> Refresh</button>
      <button class="btn" type="button" @click="exportList"><span class="btn-icon">⇩</span> Export CSV</button>
      <button class="btn" type="button" @click="printList"><span class="btn-icon">🖨</span> Print</button>
      <span class="toolbar-search"><label for="estimate-search">Search:</label><input id="estimate-search" v-model="search" type="text" placeholder="Find estimate…" /></span>
    </template>

    <p v-if="error" class="error-bar">{{ error }}</p>
    <p v-if="notice" class="notice">{{ notice }}</p>
    <div class="table-caption">
      <strong>{{ visible.length }}</strong> estimate(s) &nbsp;·&nbsp; Total: <strong>{{ money(totals) }}</strong>
      <span v-if="!estimates.length && !error" class="hint">Use New Estimate to create the first estimate.</span>
    </div>
    <div class="table-wrap">
      <table class="data-table">
        <thead>
          <tr>
            <th class="center">#</th><th>Customer</th><th>Date</th><th>Expires</th><th>Status</th><th class="num">Total</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="(estimate, index) in visible"
            :key="estimate.id ?? index"
            :class="{ selected: selectedId === estimate.id, 'row-link': true }"
            @click="selectedId = estimate.id"
            @dblclick="editEstimate(estimate)"
          >
            <td class="center">{{ estimate.id }}</td>
            <td class="bold">{{ customerName(estimate) }}</td>
            <td>{{ estimate.estimate_date || '—' }}</td>
            <td>{{ estimate.expiration_date || '—' }}</td>
            <td>
              <span class="tag" :class="statusClass(estimate.status)" :style="statusStyle(estimate.status)">
                {{ statusLabel(estimate.status) }}
              </span>
            </td>
            <td class="num">{{ money(estimate.total) }}</td>
          </tr>
          <tr v-if="!visible.length"><td class="center" colspan="6">No estimates found.</td></tr>
        </tbody>
        <tfoot v-if="visible.length">
          <tr>
            <th colspan="5" class="num">Total</th>
            <th class="num">{{ money(totals) }}</th>
          </tr>
        </tfoot>
      </table>
    </div>
  </QbdWindow>
</template>
