<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api'
import QbdWindow from '../components/QbdWindow.vue'
import QbdDialog from '../components/QbdDialog.vue'
import { downloadCsv } from '../utils/export'

const router = useRouter()
const items = ref([])
const error = ref('')
const formError = ref('')
const search = ref('')
const selectedId = ref(null)
const dialogOpen = ref(false)

const blank = () => ({
  name: '',
  company_name: '',
  email: '',
  phone: '',
  address: '',
  city: '',
  state: '',
  zip: '',
})
const form = ref(blank())

const visible = computed(() => {
  const query = search.value.trim().toLowerCase()
  if (!query) return items.value
  return items.value.filter((item) =>
    [item.name, item.company_name, item.email, item.phone]
      .some((value) => String(value ?? '').toLowerCase().includes(query)),
  )
})
const selected = computed(() => items.value.find((item) => item.id === selectedId.value) || null)
const editing = computed(() => Boolean(form.value.id))
const totalBalance = computed(() => visible.value.reduce((sum, item) => sum + Number(item.balance ?? 0), 0))
const money = (value) => `$${Number(value ?? 0).toFixed(2)}`

async function load() {
  error.value = ''
  try {
    items.value = await api.get('/customers')
    if (!items.value.some((item) => item.id === selectedId.value)) selectedId.value = null
  } catch (e) {
    error.value = e.message
  }
}

function openNew() {
  form.value = blank()
  formError.value = ''
  dialogOpen.value = true
}

function openQuickEdit() {
  const row = selected.value
  if (!row) return
  form.value = {
    id: row.id,
    name: row.name ?? '',
    company_name: row.company_name ?? '',
    email: row.email ?? '',
    phone: row.phone ?? '',
    address: row.address ?? '',
    city: row.city ?? '',
    state: row.state ?? '',
    zip: row.zip ?? '',
  }
  formError.value = ''
  dialogOpen.value = true
}

function openDetail(row) {
  if (!row?.id) return
  router.push(`/customers/${row.id}`)
}

async function save() {
  formError.value = ''
  if (!String(form.value.name ?? '').trim()) {
    formError.value = 'Customer name is required.'
    return
  }
  const payload = {
    name: String(form.value.name).trim(),
    company_name: form.value.company_name ?? '',
    email: form.value.email ?? '',
    phone: form.value.phone ?? '',
    address: form.value.address ?? '',
    city: form.value.city ?? '',
    state: form.value.state ?? '',
    zip: form.value.zip ?? '',
  }
  try {
    if (editing.value) await api.put(`/customers/${form.value.id}`, payload)
    else await api.post('/customers', payload)
    dialogOpen.value = false
    await load()
  } catch (e) {
    formError.value = e.message
  }
}

async function remove() {
  const row = selected.value
  if (!row) return
  if (!window.confirm(`Delete customer "${row.name || `#${row.id}`}"?`)) return
  error.value = ''
  try {
    await api.del(`/customers/${row.id}`)
    selectedId.value = null
    await load()
  } catch (e) {
    error.value = e.message
  }
}

function exportList() {
  downloadCsv('customers.csv', [
    { label: 'Name', key: 'name' },
    { label: 'Company', key: 'company_name' },
    { label: 'Email', key: 'email' },
    { label: 'Phone', key: 'phone' },
    { label: 'Address', key: 'address' },
    { label: 'City', key: 'city' },
    { label: 'State', key: 'state' },
    { label: 'Zip', key: 'zip' },
    { label: 'Balance', key: 'balance' },
  ], visible.value)
}

function printList() {
  window.print()
}

onMounted(load)
</script>

<template>
  <QbdWindow title="Customers" subtitle="Customer List" icon="customers">
    <template #toolbar>
      <button class="btn primary" type="button" @click="openNew"><span class="btn-icon">✚</span> New Customer</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" :disabled="!selected" title="Open Customer Center" @click="openDetail(selected)">Edit</button>
      <button class="btn" type="button" :disabled="!selected" title="Edit in this list" @click="openQuickEdit">Quick Edit</button>
      <button class="btn" type="button" :disabled="!selected" @click="remove"><span class="btn-icon">✕</span> Delete</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" @click="load"><span class="btn-icon">↻</span> Refresh</button>
      <button class="btn" type="button" @click="exportList"><span class="btn-icon">⇩</span> Export CSV</button>
      <button class="btn" type="button" @click="printList"><span class="btn-icon">🖨</span> Print</button>
      <span class="toolbar-search"><label for="customer-search">Search:</label><input id="customer-search" v-model="search" type="text" placeholder="Find customer…" /></span>
    </template>

    <p v-if="error" class="error-bar">{{ error }}</p>
    <div class="table-caption">
      <strong>{{ visible.length }}</strong> customer(s) &nbsp;·&nbsp; Total balance: <strong>{{ money(totalBalance) }}</strong>
      <span v-if="!items.length && !error" class="hint">Use New Customer to add your first customer.</span>
    </div>
    <div class="table-wrap">
      <table class="data-table">
        <thead>
          <tr><th>Name</th><th>Company</th><th>Phone</th><th>Email</th><th class="num">Balance</th></tr>
        </thead>
        <tbody>
          <tr
            v-for="customer in visible"
            :key="customer.id"
            :class="{ selected: selectedId === customer.id, 'row-link': true }"
            @click="selectedId = customer.id"
            @dblclick="openDetail(customer)"
          >
            <td class="bold">{{ customer.name || '—' }}</td>
            <td>{{ customer.company_name || '—' }}</td>
            <td>{{ customer.phone || '—' }}</td>
            <td>{{ customer.email || '—' }}</td>
            <td class="num" :class="{ negative: Number(customer.balance ?? 0) > 0 }">{{ money(customer.balance) }}</td>
          </tr>
          <tr v-if="!visible.length"><td class="center" colspan="5">No customers found.</td></tr>
        </tbody>
        <tfoot v-if="visible.length">
          <tr><th colspan="4" class="num">Total</th><th class="num">{{ money(totalBalance) }}</th></tr>
        </tfoot>
      </table>
    </div>
  </QbdWindow>

  <QbdDialog
    :title="editing ? 'Edit Customer' : 'New Customer'"
    icon="customers"
    :open="dialogOpen"
    @close="dialogOpen = false"
  >
    <form id="customer-form" class="field-grid" @submit.prevent="save">
      <div class="field full"><label class="required" for="customer-name">Customer Name:</label><div class="control"><input id="customer-name" v-model="form.name" type="text" required /></div></div>
      <div class="field full"><label for="customer-company">Company:</label><div class="control"><input id="customer-company" v-model="form.company_name" type="text" /></div></div>
      <div class="field"><label for="customer-email">Email:</label><div class="control"><input id="customer-email" v-model="form.email" type="text" /></div></div>
      <div class="field"><label for="customer-phone">Phone:</label><div class="control"><input id="customer-phone" v-model="form.phone" type="text" /></div></div>
      <div class="field full"><label for="customer-address">Address:</label><div class="control"><input id="customer-address" v-model="form.address" type="text" /></div></div>
      <div class="field"><label for="customer-city">City:</label><div class="control"><input id="customer-city" v-model="form.city" type="text" /></div></div>
      <div class="field"><label for="customer-state">State:</label><div class="control"><input id="customer-state" v-model="form.state" type="text" /></div></div>
      <div class="field"><label for="customer-zip">Zip:</label><div class="control"><input id="customer-zip" v-model="form.zip" type="text" /></div></div>
    </form>
    <p v-if="formError" class="error-bar">{{ formError }}</p>
    <template #footer>
      <button class="btn primary" type="submit" form="customer-form">Save &amp; Close</button>
      <button class="btn" type="button" @click="dialogOpen = false">Cancel</button>
    </template>
  </QbdDialog>
</template>
