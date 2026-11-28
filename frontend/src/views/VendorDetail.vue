<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api'
import NavIcon from '../components/NavIcon.vue'
import QbdWindow from '../components/QbdWindow.vue'
import QbdDialog from '../components/QbdDialog.vue'

const route = useRoute()
const router = useRouter()
const vendorId = computed(() => route.params.id)

const vendor = ref(null)
const loading = ref(true)
const error = ref('')
const formError = ref('')
const activeTab = ref('overview')
const editOpen = ref(false)

const blankContact = () => ({
  name: '', company_name: '', email: '', phone: '', address: '', city: '', state: '', zip: '',
})
const form = ref(blankContact())

const tabs = [
  { id: 'overview', label: 'Overview' },
  { id: 'expenses', label: 'Expenses' },
  { id: 'transactions', label: 'Transactions' },
]

const expenses = computed(() => (Array.isArray(vendor.value?.expenses) ? vendor.value.expenses : []))
const transactions = computed(() => (Array.isArray(vendor.value?.transactions) ? vendor.value.transactions : []))
const expenseTotal = computed(() => expenses.value.reduce((sum, row) => sum + Number(row?.amount ?? 0), 0))
const addressLine = computed(() => {
  const source = vendor.value || {}
  const cityLine = [source.city, source.state, source.zip].filter((part) => String(part ?? '').trim()).join(' ')
  return [source.address, cityLine].filter((part) => String(part ?? '').trim()).join(', ')
})

const money = (value) => `$${Number(value ?? 0).toFixed(2)}`
const txDate = (row) => row?.date || row?.expense_date || row?.transaction_date || row?.created_at || '—'
const txType = (row) => row?.type || row?.kind || 'Transaction'
const txDescription = (row) => row?.description || row?.memo || row?.detail || '—'
const txAmount = (row) => row?.amount ?? row?.total ?? 0

async function load() {
  loading.value = true
  error.value = ''
  try {
    vendor.value = await api.get(`/vendors/${vendorId.value}`)
  } catch (e) {
    vendor.value = null
    error.value = e.message
  } finally {
    loading.value = false
  }
}

function openEdit() {
  const source = vendor.value || {}
  form.value = {
    id: source.id,
    name: source.name ?? '',
    company_name: source.company_name ?? '',
    email: source.email ?? '',
    phone: source.phone ?? '',
    address: source.address ?? '',
    city: source.city ?? '',
    state: source.state ?? '',
    zip: source.zip ?? '',
  }
  formError.value = ''
  editOpen.value = true
}

async function saveEdit() {
  formError.value = ''
  if (!String(form.value.name ?? '').trim()) {
    formError.value = 'Vendor name is required.'
    return
  }
  try {
    await api.put(`/vendors/${vendorId.value}`, {
      name: String(form.value.name).trim(),
      company_name: form.value.company_name ?? '',
      email: form.value.email ?? '',
      phone: form.value.phone ?? '',
      address: form.value.address ?? '',
      city: form.value.city ?? '',
      state: form.value.state ?? '',
      zip: form.value.zip ?? '',
    })
    editOpen.value = false
    await load()
  } catch (e) {
    formError.value = e.message
  }
}

function enterExpense() {
  router.push({ path: '/expenses', query: { vendor_id: String(vendorId.value) } })
}

watch(() => route.params.id, (id) => { if (id) load() })
onMounted(load)
</script>

<template>
  <QbdWindow title="Vendor Center" :subtitle="vendor ? vendor.name : `Vendor #${vendorId}`" icon="vendors">
    <template #toolbar>
      <RouterLink class="btn" to="/vendors">← Vendors</RouterLink>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" :disabled="!vendor" @click="load"><span class="btn-icon">↻</span> Refresh</button>
      <button class="btn" type="button" :disabled="!vendor" @click="openEdit">Edit Vendor</button>
      <button class="btn primary" type="button" :disabled="!vendor" @click="enterExpense"><span class="btn-icon">✚</span> Enter Expense</button>
    </template>

    <p v-if="error" class="error-bar">{{ error }}</p>
    <div v-if="loading" class="notice">Loading vendor…</div>
    <div v-else-if="!vendor" class="empty-state">
      Vendor not found. <RouterLink to="/vendors">Back to Vendors</RouterLink>
    </div>
    <div v-else class="detail-layout">
      <div class="detail-card">
        <h3><NavIcon name="vendors" :size="14" /> Contact Information</h3>
        <div class="detail-row"><span class="label">Vendor:</span><span class="value">{{ vendor.name || '—' }}</span></div>
        <div class="detail-row"><span class="label">Company:</span><span class="value">{{ vendor.company_name || '—' }}</span></div>
        <div class="detail-row"><span class="label">Address:</span><span class="value">{{ addressLine || '—' }}</span></div>
        <div class="detail-row"><span class="label">Phone:</span><span class="value">{{ vendor.phone || '—' }}</span></div>
        <div class="detail-row"><span class="label">Email:</span><span class="value">{{ vendor.email || '—' }}</span></div>
        <div class="detail-row"><span class="label">Balance:</span><span class="value">{{ money(vendor.balance) }}</span></div>
        <div class="detail-actions">
          <button class="btn" type="button" @click="openEdit">Edit Contact</button>
          <button class="btn" type="button" @click="enterExpense">Enter Expense</button>
        </div>
      </div>

      <div class="detail-card">
        <div class="local-tabs">
          <button
            v-for="tab in tabs"
            :key="tab.id"
            type="button"
            class="local-tab"
            :class="{ active: activeTab === tab.id }"
            @click="activeTab = tab.id"
          >{{ tab.label }}</button>
        </div>
        <div class="local-panel">
          <div v-if="activeTab === 'overview'">
            <div class="detail-row"><span class="label">Vendor #</span><span class="value">{{ vendor.id }}</span></div>
            <div class="detail-row"><span class="label">Vendor Since</span><span class="value">{{ vendor.created_at || '—' }}</span></div>
            <div class="detail-row"><span class="label">Expenses</span><span class="value">{{ expenses.length }}</span></div>
            <div class="detail-row"><span class="label">Expense Total</span><span class="value">{{ money(expenseTotal) }}</span></div>
            <div class="detail-row"><span class="label">Balance</span><span class="value">{{ money(vendor.balance) }}</span></div>
          </div>

          <div v-else-if="activeTab === 'expenses'">
            <div class="table-wrap">
              <table class="data-table">
                <thead><tr><th class="center">#</th><th>Date</th><th>Description</th><th>Category</th><th class="num">Amount</th></tr></thead>
                <tbody>
                  <tr v-for="row in expenses" :key="row.id">
                    <td class="center">{{ row.id }}</td>
                    <td>{{ row.expense_date || row.date || '—' }}</td>
                    <td>{{ row.description || '—' }}</td>
                    <td>{{ row.category || '—' }}</td>
                    <td class="num negative">{{ money(row.amount) }}</td>
                  </tr>
                  <tr v-if="!expenses.length"><td class="center" colspan="5">No expenses for this vendor.</td></tr>
                </tbody>
                <tfoot v-if="expenses.length">
                  <tr><th colspan="4" class="num">Total</th><th class="num">{{ money(expenseTotal) }}</th></tr>
                </tfoot>
              </table>
            </div>
          </div>

          <div v-else>
            <div class="table-wrap">
              <table class="data-table">
                <thead><tr><th>Date</th><th>Type</th><th>Description</th><th class="num">Amount</th></tr></thead>
                <tbody>
                  <tr v-for="(row, index) in transactions" :key="row.id || `${txDate(row)}-${index}`">
                    <td>{{ txDate(row) }}</td>
                    <td><span class="tag">{{ txType(row) }}</span></td>
                    <td>{{ txDescription(row) }}</td>
                    <td class="num">{{ money(txAmount(row)) }}</td>
                  </tr>
                  <tr v-if="!transactions.length"><td class="center" colspan="4">No transactions for this vendor.</td></tr>
                </tbody>
              </table>
            </div>
          </div>
        </div>
      </div>
    </div>
  </QbdWindow>

  <QbdDialog title="Edit Vendor" icon="vendors" :open="editOpen" @close="editOpen = false">
    <form id="vendor-edit-form" class="field-grid" @submit.prevent="saveEdit">
      <div class="field full"><label class="required" for="edit-vendor-name">Vendor Name:</label><div class="control"><input id="edit-vendor-name" v-model="form.name" type="text" required /></div></div>
      <div class="field full"><label for="edit-vendor-company">Company:</label><div class="control"><input id="edit-vendor-company" v-model="form.company_name" type="text" /></div></div>
      <div class="field"><label for="edit-vendor-email">Email:</label><div class="control"><input id="edit-vendor-email" v-model="form.email" type="text" /></div></div>
      <div class="field"><label for="edit-vendor-phone">Phone:</label><div class="control"><input id="edit-vendor-phone" v-model="form.phone" type="text" /></div></div>
      <div class="field full"><label for="edit-vendor-address">Address:</label><div class="control"><input id="edit-vendor-address" v-model="form.address" type="text" /></div></div>
      <div class="field"><label for="edit-vendor-city">City:</label><div class="control"><input id="edit-vendor-city" v-model="form.city" type="text" /></div></div>
      <div class="field"><label for="edit-vendor-state">State:</label><div class="control"><input id="edit-vendor-state" v-model="form.state" type="text" /></div></div>
      <div class="field"><label for="edit-vendor-zip">Zip:</label><div class="control"><input id="edit-vendor-zip" v-model="form.zip" type="text" /></div></div>
    </form>
    <p v-if="formError" class="error-bar">{{ formError }}</p>
    <template #footer>
      <button class="btn primary" type="submit" form="vendor-edit-form">Save &amp; Close</button>
      <button class="btn" type="button" @click="editOpen = false">Cancel</button>
    </template>
  </QbdDialog>
</template>
