<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api'
import QbdWindow from '../components/QbdWindow.vue'
import QbdDialog from '../components/QbdDialog.vue'
import { downloadCsv } from '../utils/export'

const router = useRouter()
const codes = ref([])
const error = ref('')
const formError = ref('')
const search = ref('')
const selectedId = ref(null)
const dialogOpen = ref(false)
const busy = ref(false)

const asArray = (value) => (Array.isArray(value) ? value : [])
const num = (value) => Number(value ?? 0) || 0
const toPercent = (rate) => num(rate) * 100
const toDecimal = (percent) => num(percent) / 100
const percentText = (rate) => `${toPercent(rate).toFixed(2)}%`

const blank = () => ({ id: null, name: '', rate: 0, description: '', active: true })
const form = ref(blank())

const visible = computed(() => {
  const query = search.value.trim().toLowerCase()
  if (!query) return codes.value
  return codes.value.filter((code) =>
    [code?.id, code?.name, code?.rate, code?.description, percentText(code?.rate)]
      .some((value) => String(value ?? '').toLowerCase().includes(query)),
  )
})
const selected = computed(() => codes.value.find((code) => code.id === selectedId.value) || null)
const editing = computed(() => Boolean(form.value.id))

async function load() {
  error.value = ''
  try {
    codes.value = asArray(await api.get('/tax-codes'))
    if (!codes.value.some((code) => code.id === selectedId.value)) selectedId.value = null
  } catch (e) {
    error.value = e.message
  }
}

function openNew() {
  form.value = blank()
  formError.value = ''
  dialogOpen.value = true
}

function openEdit(row = selected.value) {
  if (!row?.id) return
  form.value = {
    id: row.id,
    name: row.name ?? '',
    rate: toPercent(row.rate),
    description: row.description ?? '',
    active: row.active !== false,
  }
  formError.value = ''
  dialogOpen.value = true
}

async function save() {
  formError.value = ''
  const name = String(form.value.name ?? '').trim()
  if (!name) {
    formError.value = 'Tax code name is required.'
    return
  }
  if (num(form.value.rate) < 0) {
    formError.value = 'Rate cannot be negative.'
    return
  }
  const payload = {
    name,
    rate: toDecimal(form.value.rate),
    description: String(form.value.description ?? '').trim(),
    active: Boolean(form.value.active),
  }
  busy.value = true
  try {
    if (editing.value) await api.put(`/tax-codes/${form.value.id}`, payload)
    else await api.post('/tax-codes', payload)
    dialogOpen.value = false
    await load()
  } catch (e) {
    formError.value = e.message
  } finally {
    busy.value = false
  }
}

async function remove() {
  const row = selected.value
  if (!row?.id || busy.value) return
  if (!window.confirm(`Delete tax code "${row.name || `#${row.id}`}"?`)) return
  busy.value = true
  error.value = ''
  try {
    await api.del(`/tax-codes/${row.id}`)
    selectedId.value = null
    await load()
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}

function exportList() {
  downloadCsv('tax-codes.csv', [
    { label: 'Name', key: 'name' },
    { label: 'Rate (%)', value: (row) => toPercent(row.rate).toFixed(2) },
    { label: 'Description', key: 'description' },
    { label: 'Active', value: (row) => (row.active === false ? 'No' : 'Yes') },
  ], visible.value)
}

onMounted(load)
</script>

<template>
  <QbdWindow title="Sales Tax Codes" subtitle="Tax Code List" icon="tax">
    <template #toolbar>
      <button class="btn primary" type="button" @click="openNew"><span class="btn-icon">✚</span> New Tax Code</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" :disabled="!selected || busy" @click="openEdit(selected)">Edit</button>
      <button class="btn" type="button" :disabled="!selected || busy" @click="remove"><span class="btn-icon">✕</span> Delete</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" :disabled="busy" @click="load"><span class="btn-icon">↻</span> Refresh</button>
      <button class="btn" type="button" @click="exportList"><span class="btn-icon">⇩</span> Export CSV</button>
      <span class="toolbar-sep"></span>
      <button class="btn primary" type="button" @click="router.push('/sales-tax-payments')"><span class="btn-icon">✓</span> Pay Sales Tax</button>
      <span class="toolbar-search"><label for="tax-search">Search:</label><input id="tax-search" v-model="search" type="text" placeholder="Find tax code…" /></span>
    </template>

    <p v-if="error" class="error-bar">{{ error }}</p>
    <p class="notice">Invoices can apply a sales tax code to calculate tax. Enter the rate as a percentage, for example 8.25 for 8.25%.</p>
    <div class="table-caption">
      <strong>{{ visible.length }}</strong> tax code(s)
      <span v-if="!codes.length && !error" class="hint">Use New Tax Code to add the first code.</span>
    </div>
    <div class="table-wrap">
      <table class="data-table">
        <thead>
          <tr><th>Name</th><th class="num">Rate</th><th>Description</th><th class="center">Active</th></tr>
        </thead>
        <tbody>
          <tr
            v-for="(code, index) in visible"
            :key="code.id ?? index"
            :class="{ selected: selectedId === code.id, 'row-link': true }"
            @click="selectedId = code.id"
            @dblclick="openEdit(code)"
          >
            <td class="bold">{{ code.name || '—' }}</td>
            <td class="num">{{ percentText(code.rate) }}</td>
            <td>{{ code.description || '—' }}</td>
            <td class="center"><span class="tag" :class="code.active === false ? 'muted' : 'positive'">{{ code.active === false ? 'No' : 'Yes' }}</span></td>
          </tr>
          <tr v-if="!visible.length"><td class="center" colspan="4">No tax codes found.</td></tr>
        </tbody>
      </table>
    </div>

    <QbdDialog
      :title="editing ? 'Edit Tax Code' : 'New Tax Code'"
      icon="tax"
      :open="dialogOpen"
      @close="dialogOpen = false"
    >
      <form id="tax-code-form" class="field-grid" @submit.prevent="save">
        <div class="field full">
          <label class="required" for="tax-name">Tax Code Name:</label>
          <div class="control"><input id="tax-name" v-model="form.name" type="text" required /></div>
        </div>
        <div class="field">
          <label class="required" for="tax-rate">Rate (%):</label>
          <div class="control"><input id="tax-rate" v-model.number="form.rate" type="number" min="0" step="0.01" required /></div>
        </div>
        <div class="field">
          <label for="tax-active">Active:</label>
          <div class="control"><input id="tax-active" v-model="form.active" type="checkbox" /></div>
        </div>
        <div class="field full">
          <label for="tax-description">Description:</label>
          <div class="control"><input id="tax-description" v-model="form.description" type="text" /></div>
        </div>
      </form>
      <p class="hint">Stored as a decimal (8.25% → 0.0825) and displayed as a percentage.</p>
      <p v-if="formError && dialogOpen" class="error-bar">{{ formError }}</p>
      <template #footer>
        <button class="btn primary" type="submit" form="tax-code-form" :disabled="busy">Save &amp; Close</button>
        <button class="btn" type="button" @click="dialogOpen = false">Cancel</button>
      </template>
    </QbdDialog>
  </QbdWindow>
</template>
