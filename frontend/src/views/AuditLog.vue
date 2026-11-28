<script setup>
import { computed, onMounted, ref } from 'vue'
import { api } from '../api'
import QbdWindow from '../components/QbdWindow.vue'
import NavIcon from '../components/NavIcon.vue'
import { downloadCsv } from '../utils/export'

const LIMITS = [50, 100, 250, 500]

const entries = ref([])
const search = ref('')
const error = ref('')
const loading = ref(false)
const filters = ref({ entity: '', from: '', to: '', limit: '100' })

const asArray = (value) => (Array.isArray(value) ? value : [])
const first = (row, keys) => {
  for (const key of keys) {
    const value = row?.[key]
    if (value !== undefined && value !== null && value !== '') return value
  }
  return ''
}
const whenOf = (row) => {
  const value = first(row, ['created_at', 'created', 'timestamp'])
  return value ? String(value).replace('T', ' ').slice(0, 19) : '—'
}
const userOf = (row) => {
  const name = first(row, ['username', 'user_name', 'full_name', 'user_label'])
  if (name) return String(name)
  const id = row?.user_id
  return id === '' || id == null ? '—' : `#${id}`
}
const actionOf = (row) => String(first(row, ['action']) || '—')
const entityOf = (row) => String(first(row, ['entity']) || '—')
const entityIdOf = (row) => {
  const value = first(row, ['entity_id'])
  return value === '' ? '' : String(value)
}
const detailOf = (row) => String(first(row, ['detail', 'details']) || '—')
const text = (value) => (value === '' || value == null ? '—' : String(value))
const rowText = (row) => [whenOf(row), userOf(row), actionOf(row), entityOf(row), entityIdOf(row), detailOf(row)].join(' ')

const visible = computed(() => {
  const query = search.value.trim().toLowerCase()
  if (!query) return entries.value
  return entries.value.filter((row) => rowText(row).toLowerCase().includes(query))
})

function listPath() {
  const params = new URLSearchParams()
  const entity = String(filters.value.entity || '').trim()
  if (entity) params.set('entity', entity)
  if (filters.value.from) params.set('from', filters.value.from)
  if (filters.value.to) params.set('to', filters.value.to)
  params.set('limit', String(filters.value.limit))
  return `/audit-log?${params.toString()}`
}

async function load() {
  error.value = ''
  loading.value = true
  try {
    entries.value = asArray(await api.get(listPath()))
  } catch (e) {
    entries.value = []
    error.value = e.message || 'Could not load the audit log.'
  } finally {
    loading.value = false
  }
}

function exportList() {
  downloadCsv('audit-log.csv', [
    { label: 'When', value: whenOf },
    { label: 'User', value: userOf },
    { label: 'Action', value: actionOf },
    { label: 'Entity', value: entityOf },
    { label: 'ID', value: entityIdOf },
    { label: 'Details', value: detailOf },
  ], visible.value)
}

onMounted(load)
</script>

<template>
  <QbdWindow title="Audit Log" subtitle="Record Change Trail" icon="audit">
    <template #toolbar>
      <button class="btn" type="button" :disabled="loading" @click="load"><span class="btn-icon">↻</span> Refresh</button>
      <button class="btn" type="button" :disabled="!visible.length" @click="exportList"><span class="btn-icon">⇩</span> Export CSV</button>
      <span class="toolbar-sep"></span>
      <span class="toolbar-search"><label for="audit-search">Search:</label><input id="audit-search" v-model="search" type="text" placeholder="Find audit entry…" /></span>
    </template>

    <p v-if="error" class="error-bar">{{ error }}</p>
    <p v-if="loading" class="hint">Loading audit log…</p>

    <section class="detail-card">
      <h3>
        <NavIcon name="audit" :size="14" />
        Entries
        <span class="spacer"></span>
        <span class="tag">{{ visible.length }}</span>
      </h3>
      <form id="audit-filter-form" class="field-grid" @submit.prevent="load">
        <div class="field">
          <label for="audit-entity">Entity:</label>
          <div class="control"><input id="audit-entity" v-model="filters.entity" type="text" placeholder="e.g. invoice" /></div>
        </div>
        <div class="field">
          <label for="audit-from">From:</label>
          <div class="control"><input id="audit-from" v-model="filters.from" type="date" /></div>
        </div>
        <div class="field">
          <label for="audit-to">To:</label>
          <div class="control"><input id="audit-to" v-model="filters.to" type="date" /></div>
        </div>
        <div class="field">
          <label for="audit-limit">Limit:</label>
          <div class="control">
            <select id="audit-limit" v-model="filters.limit">
              <option v-for="limit in LIMITS" :key="limit" :value="String(limit)">{{ limit }}</option>
            </select>
          </div>
        </div>
        <div class="field">
          <label>&nbsp;</label>
          <div class="control"><button class="btn primary" type="submit" :disabled="loading">Apply</button></div>
        </div>
      </form>
      <p class="notice">Read-only trail of record changes. Use the filters above to narrow the list.</p>
      <div class="table-caption">
        <strong>{{ visible.length }}</strong> of <strong>{{ entries.length }}</strong> audit entr{{ visible.length === 1 ? 'y' : 'ies' }} shown
        <span v-if="!entries.length && !loading" class="hint">Changes to records will appear here.</span>
      </div>
      <div v-if="!entries.length && !loading" class="empty-state">
        No audit entries found. Try clearing the filters or check back after a record is created or changed.
      </div>
      <div v-else class="table-wrap">
        <table class="data-table">
          <thead>
            <tr><th>When</th><th>User</th><th>Action</th><th>Entity</th><th class="num">ID</th><th>Details</th></tr>
          </thead>
          <tbody>
            <tr v-for="row in visible" :key="row.id">
              <td>{{ whenOf(row) }}</td>
              <td>{{ userOf(row) }}</td>
              <td><span class="tag">{{ actionOf(row) }}</span></td>
              <td>{{ entityOf(row) }}</td>
              <td class="num">{{ text(entityIdOf(row)) }}</td>
              <td :title="detailOf(row)">{{ detailOf(row) }}</td>
            </tr>
            <tr v-if="!visible.length"><td class="center" colspan="6">No audit entries match your search.</td></tr>
          </tbody>
        </table>
      </div>
    </section>
  </QbdWindow>
</template>
