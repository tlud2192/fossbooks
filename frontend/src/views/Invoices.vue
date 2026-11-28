<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api'
import QbdWindow from '../components/QbdWindow.vue'
import { downloadCsv } from '../utils/export'

const router = useRouter()
const invoices = ref([])
const error = ref('')
const search = ref('')
const selectedId = ref(null)

const visible = computed(() => {
  const query = search.value.trim().toLowerCase()
  if (!query) return invoices.value
  return invoices.value.filter((invoice) =>
    [invoice.id, invoice.customer_name, invoice.status, invoice.issue_date, invoice.due_date, invoice.memo]
      .some((value) => String(value ?? '').toLowerCase().includes(query)),
  )
})
const selected = computed(() => invoices.value.find((invoice) => invoice.id === selectedId.value) || null)
const totals = computed(() => visible.value.reduce((acc, invoice) => ({
  total: acc.total + Number(invoice.total ?? 0),
  paid: acc.paid + Number(invoice.amount_paid ?? 0),
  balance: acc.balance + Number(invoice.balance ?? 0),
}), { total: 0, paid: 0, balance: 0 }))
const money = (value) => `$${Number(value ?? 0).toFixed(2)}`
const customerName = (invoice) => invoice.customer_name || (invoice.customer_id ? `Customer #${invoice.customer_id}` : 'Unassigned')

async function load() {
  error.value = ''
  try {
    invoices.value = await api.get('/invoices')
    if (!invoices.value.some((invoice) => invoice.id === selectedId.value)) selectedId.value = null
  } catch (e) {
    error.value = e.message
  }
}

function newInvoice() {
  router.push('/invoices/new')
}

function editInvoice(row) {
  if (!row?.id) return
  router.push(`/invoices/${row.id}/edit`)
}

async function remove() {
  const row = selected.value
  if (!row) return
  if (!window.confirm(`Delete invoice #${row.id}?`)) return
  error.value = ''
  try {
    await api.del(`/invoices/${row.id}`)
    selectedId.value = null
    await load()
  } catch (e) {
    error.value = e.message
  }
}

function exportList() {
  downloadCsv('invoices.csv', [
    { label: 'Invoice #', key: 'id' },
    { label: 'Customer', value: customerName },
    { label: 'Issue Date', key: 'issue_date' },
    { label: 'Due Date', key: 'due_date' },
    { label: 'Status', key: 'status' },
    { label: 'Total', key: 'total' },
    { label: 'Paid', key: 'amount_paid' },
    { label: 'Balance', key: 'balance' },
  ], visible.value)
}

function printList() {
  window.print()
}

onMounted(load)
</script>

<template>
  <QbdWindow title="Invoices" subtitle="Create Invoices" icon="invoices">
    <template #toolbar>
      <button class="btn primary" type="button" @click="newInvoice"><span class="btn-icon">✚</span> New Invoice</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" :disabled="!selected" @click="editInvoice(selected)">Edit</button>
      <button class="btn" type="button" :disabled="!selected" @click="router.push({ path: '/receive-payments', query: { invoice_id: selected.id } })">Receive Payment</button>
      <button class="btn" type="button" :disabled="!selected" @click="remove"><span class="btn-icon">✕</span> Delete</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" @click="load"><span class="btn-icon">↻</span> Refresh</button>
      <button class="btn" type="button" @click="exportList"><span class="btn-icon">⇩</span> Export CSV</button>
      <button class="btn" type="button" @click="printList"><span class="btn-icon">🖨</span> Print</button>
      <span class="toolbar-search"><label for="invoice-search">Search:</label><input id="invoice-search" v-model="search" type="text" placeholder="Find invoice…" /></span>
    </template>

    <p v-if="error" class="error-bar">{{ error }}</p>
    <div class="table-caption">
      <strong>{{ visible.length }}</strong> invoice(s) &nbsp;·&nbsp; Total: <strong>{{ money(totals.total) }}</strong>
      &nbsp;·&nbsp; Paid: <strong>{{ money(totals.paid) }}</strong>
      &nbsp;·&nbsp; Balance: <strong>{{ money(totals.balance) }}</strong>
      <span v-if="!invoices.length && !error" class="hint">Use New Invoice to create the first invoice.</span>
    </div>
    <div class="table-wrap">
      <table class="data-table">
        <thead>
          <tr>
            <th class="center">#</th><th>Customer</th><th>Issue</th><th>Due</th><th>Status</th>
            <th class="num">Total</th><th class="num">Paid</th><th class="num">Balance</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="invoice in visible"
            :key="invoice.id"
            :class="{ selected: selectedId === invoice.id, 'row-link': true }"
            @click="selectedId = invoice.id"
            @dblclick="editInvoice(invoice)"
          >
            <td class="center">{{ invoice.id }}</td>
            <td>{{ customerName(invoice) }}</td>
            <td>{{ invoice.issue_date || '—' }}</td>
            <td>{{ invoice.due_date || '—' }}</td>
            <td><span class="status" :class="`status--${invoice.status || 'draft'}`">{{ invoice.status || 'draft' }}</span></td>
            <td class="num">{{ money(invoice.total) }}</td>
            <td class="num">{{ money(invoice.amount_paid) }}</td>
            <td class="num" :class="{ negative: Number(invoice.balance ?? 0) > 0 }">{{ money(invoice.balance) }}</td>
          </tr>
          <tr v-if="!visible.length"><td class="center" colspan="8">No invoices found.</td></tr>
        </tbody>
        <tfoot v-if="visible.length">
          <tr>
            <th colspan="5" class="num">Total</th>
            <th class="num">{{ money(totals.total) }}</th>
            <th class="num">{{ money(totals.paid) }}</th>
            <th class="num">{{ money(totals.balance) }}</th>
          </tr>
        </tfoot>
      </table>
    </div>
  </QbdWindow>
</template>
