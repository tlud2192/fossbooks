<script setup>
import { computed, onMounted, ref } from 'vue'
import { api } from '../api'
import QbdWindow from '../components/QbdWindow.vue'
import QbdDialog from '../components/QbdDialog.vue'
import NavIcon from '../components/NavIcon.vue'
import { downloadCsv } from '../utils/export'

const ENTITY_TYPES = [
  'customer',
  'vendor',
  'invoice',
  'estimate',
  'bill',
  'purchase_order',
  'item',
  'account',
  'employee',
  'paycheck',
  'bank_transaction',
  'company',
]

const attachments = ref([])
const error = ref('')
const notice = ref('')
const loading = ref(false)
const uploading = ref(false)
const search = ref('')

const filter = ref(blankFilter())
const applied = ref(blankFilter())

const uploadDialog = ref(false)
const uploadForm = ref(blankUpload())
const uploadError = ref('')
const fileInput = ref(null)

function blankFilter() {
  return { entity_type: '', entity_id: '' }
}

function blankUpload() {
  return { entity_type: '', entity_id: '' }
}

const asArray = (value) => {
  if (Array.isArray(value)) return value
  if (!value || typeof value !== 'object') return []
  for (const key of ['items', 'results', 'rows', 'attachments', 'data']) {
    if (Array.isArray(value[key])) return value[key]
  }
  return []
}
const first = (row, keys) => {
  for (const key of keys) {
    const value = row?.[key]
    if (value !== undefined && value !== null && value !== '') return value
  }
  return ''
}
const text = (value) => (value === '' || value == null ? '—' : String(value))
const attachmentId = (row) => first(row, ['id', 'attachment_id'])
const fileName = (row) => String(first(row, ['file_name', 'filename', 'name', 'original_name']) || row?.file?.name || '')
const entityOf = (row) => String(first(row, ['entity_type', 'entity', 'linked_entity', 'record_type']) || '')
const entityIdOf = (row) => {
  const value = first(row, ['entity_id', 'object_id', 'record_id'])
  return value === '' ? '' : String(value)
}
const mimeOf = (row) => String(first(row, ['mime_type', 'content_type', 'file_type', 'type']) || '')
const sizeOf = (row) => Number(first(row, ['size', 'file_size', 'bytes', 'size_bytes']) ?? 0) || 0
const uploaderOf = (row) => String(first(row, [
  'uploaded_by', 'uploaded_by_name', 'uploader', 'uploader_name', 'user_name', 'username', 'created_by',
]) || '')
const createdOf = (row) => {
  const value = first(row, ['created_at', 'uploaded_at', 'created'])
  return value ? String(value).replace('T', ' ').slice(0, 16) : ''
}
const typeSizeOf = (row) => [mimeOf(row), formatBytes(sizeOf(row))].filter(Boolean).join(' · ') || '—'

function formatBytes(value) {
  if (value === '' || value == null) return '—'
  const bytes = Number(value)
  if (!Number.isFinite(bytes)) return '—'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let amount = Math.max(0, bytes)
  let index = 0
  while (amount >= 1024 && index < units.length - 1) {
    amount /= 1024
    index += 1
  }
  return `${index === 0 ? amount.toFixed(0) : amount.toFixed(1)} ${units[index]}`
}

const visible = computed(() => {
  const query = search.value.trim().toLowerCase()
  const wantedType = applied.value.entity_type
  const parsedId = Number(applied.value.entity_id)
  const wantedId = applied.value.entity_id === '' || !Number.isInteger(parsedId) ? '' : String(parsedId)
  return attachments.value.filter((row) => {
    // If the API already applied the filter, keep rows whose metadata is not
    // present locally rather than dropping them from the displayed list.
    const rowType = entityOf(row).toLowerCase()
    if (wantedType && rowType && rowType !== wantedType.toLowerCase()) return false
    const rowId = entityIdOf(row)
    if (wantedId !== '' && rowId !== '' && rowId !== wantedId) return false
    if (!query) return true
    return [
      fileName(row), entityOf(row), entityIdOf(row), typeSizeOf(row), uploaderOf(row), createdOf(row),
    ].some((value) => String(value ?? '').toLowerCase().includes(query))
  })
})
const totalSize = computed(() => visible.value.reduce((sum, row) => sum + sizeOf(row), 0))

function listPath() {
  const params = new URLSearchParams()
  if (filter.value.entity_type) params.set('entity_type', filter.value.entity_type)
  const id = String(filter.value.entity_id ?? '').trim()
  if (id !== '') params.set('entity_id', id)
  const query = params.toString()
  return `/attachments${query ? `?${query}` : ''}`
}

async function load() {
  error.value = ''
  loading.value = true
  applied.value = blankFilter()
  applied.value.entity_type = ENTITY_TYPES.includes(filter.value.entity_type) ? filter.value.entity_type : ''
  applied.value.entity_id = String(filter.value.entity_id ?? '').trim()
  try {
    attachments.value = asArray(await api.get(listPath()))
  } catch (e) {
    attachments.value = []
    error.value = e.message || 'Could not load attachments.'
  } finally {
    loading.value = false
  }
}

function openUpload() {
  notice.value = ''
  uploadError.value = ''
  uploadForm.value = blankUpload()
  if (fileInput.value) fileInput.value.value = ''
  uploadDialog.value = true
}

// Local multipart helper: api.js only handles JSON bodies, so uploads use fetch.
async function postAttachment(body) {
  const res = await fetch('/api/attachments', {
    method: 'POST',
    headers: { Authorization: `Bearer ${localStorage.getItem('fossboooks-token') || ''}` },
    body,
  })
  const raw = await res.text()
  let data = null
  if (raw) {
    try {
      data = JSON.parse(raw)
    } catch {
      data = { error: raw }
    }
  }
  if (!res.ok) throw new Error(data?.error || res.statusText || 'Upload failed')
  return data
}

function normalizeUploadResult(result) {
  const root = result && typeof result === 'object' && !Array.isArray(result) && result.data && typeof result.data === 'object'
    ? result.data
    : result
  if (Array.isArray(root)) return { imported: root.length, errors: [] }
  const rawErrors = root?.errors ?? (root?.error ? [root.error] : [])
  const errors = (Array.isArray(rawErrors) ? rawErrors : [rawErrors])
    .map((entry) => (typeof entry === 'string' ? entry : entry?.error || entry?.message || ''))
    .filter(Boolean)
  const imported = Number(root?.imported ?? (root?.id ? 1 : 0))
  return { imported: Number.isFinite(imported) ? imported : 0, errors }
}

async function upload() {
  if (uploading.value) return
  uploadError.value = ''
  const entityType = String(uploadForm.value.entity_type || '')
  if (!ENTITY_TYPES.includes(entityType)) {
    uploadError.value = 'Choose an entity type.'
    return
  }
  const rawId = String(uploadForm.value.entity_id ?? '').trim()
  const entityId = Number(rawId)
  if (rawId === '' || !Number.isInteger(entityId) || entityId < 0 || (entityId === 0 && entityType !== 'company')) {
    uploadError.value = entityType === 'company'
      ? 'Enter a numeric entity ID (0 is allowed for company).'
      : 'Enter a numeric entity ID greater than zero.'
    return
  }
  const file = fileInput.value?.files?.[0]
  if (!file) {
    uploadError.value = 'Choose a file to upload.'
    return
  }

  const body = new FormData()
  body.append('entity_type', entityType)
  body.append('entity_id', String(entityId))
  body.append('file', file)

  uploading.value = true
  try {
    const summary = normalizeUploadResult(await postAttachment(body))
    if (summary.errors.length) uploadError.value = summary.errors.join('; ')
    if (summary.imported > 0) {
      notice.value = `Uploaded ${summary.imported} file(s).`
      uploadDialog.value = false
      await load()
    }
  } catch (e) {
    uploadError.value = e.message || 'Could not upload the file.'
  } finally {
    uploading.value = false
  }
}

async function download(row) {
  error.value = ''
  try {
    const res = await fetch(`/api/attachments/${attachmentId(row)}/download`, {
      headers: { Authorization: `Bearer ${localStorage.getItem('fossboooks-token') || ''}` },
    })
    if (!res.ok) {
      const raw = await res.text()
      let message = res.statusText || 'Download failed'
      if (raw) {
        try {
          message = JSON.parse(raw)?.error || message
        } catch {
          message = raw
        }
      }
      throw new Error(message)
    }
    const url = URL.createObjectURL(await res.blob())
    const link = document.createElement('a')
    link.href = url
    link.download = fileName(row) || `attachment-${attachmentId(row)}`
    document.body.appendChild(link)
    link.click()
    link.remove()
    URL.revokeObjectURL(url)
  } catch (e) {
    error.value = e.message || 'Could not download the attachment.'
  }
}

async function remove(row) {
  const id = attachmentId(row)
  if (id === '' || id == null) return
  if (!window.confirm(`Delete attachment "${fileName(row) || `#${id}`}"?`)) return
  error.value = ''
  notice.value = ''
  try {
    await api.del(`/attachments/${id}`)
    notice.value = 'Attachment deleted.'
    await load()
  } catch (e) {
    error.value = e.message || 'Could not delete the attachment.'
  }
}

function exportList() {
  downloadCsv('attachments.csv', [
    { label: 'File Name', value: fileName },
    { label: 'Entity', value: entityOf },
    { label: 'Entity ID', value: entityIdOf },
    { label: 'Type / Size', value: typeSizeOf },
    { label: 'Uploaded By', value: uploaderOf },
    { label: 'Created', value: createdOf },
  ], visible.value)
}

onMounted(load)
</script>

<template>
  <QbdWindow title="Document Center" subtitle="Attachments" icon="attachments">
    <template #toolbar>
      <button class="btn primary" type="button" @click="openUpload"><span class="btn-icon">✚</span> Upload</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" :disabled="loading" @click="load"><span class="btn-icon">↻</span> Refresh</button>
      <button class="btn" type="button" :disabled="!visible.length" @click="exportList"><span class="btn-icon">⇩</span> Export CSV</button>
      <span class="toolbar-search"><label for="attachment-search">Search:</label><input id="attachment-search" v-model="search" type="text" placeholder="Find attachment…" /></span>
    </template>

    <p v-if="error" class="error-bar">{{ error }}</p>
    <p v-if="notice" class="notice">{{ notice }}</p>
    <p v-if="loading" class="hint">Loading attachments…</p>

    <section class="detail-card">
      <h3>
        <NavIcon name="attachments" :size="14" />
        Documents
        <span class="spacer"></span>
        <span class="tag">{{ visible.length }}</span>
      </h3>
      <form id="attachment-filter-form" class="field-grid" @submit.prevent="load">
        <div class="field">
          <label for="attachment-entity-type">Entity Type:</label>
          <div class="control">
            <select id="attachment-entity-type" v-model="filter.entity_type">
              <option value="">— All Types —</option>
              <option v-for="type in ENTITY_TYPES" :key="type" :value="type">{{ type }}</option>
            </select>
          </div>
        </div>
        <div class="field">
          <label for="attachment-entity-id">Entity ID:</label>
          <div class="control">
            <input id="attachment-entity-id" v-model="filter.entity_id" type="number" min="0" step="1" placeholder="All IDs" />
          </div>
        </div>
        <div class="field">
          <label>&nbsp;</label>
          <div class="control"><button class="btn primary" type="submit" :disabled="loading">Filter</button></div>
        </div>
      </form>
      <div class="table-caption">
        <strong>{{ visible.length }}</strong> of <strong>{{ attachments.length }}</strong> attachment(s)
        &nbsp;·&nbsp; Total size: <strong>{{ formatBytes(totalSize) }}</strong>
        <span v-if="!attachments.length && !loading" class="hint">Use Upload to attach a file to a record.</span>
      </div>
      <div v-if="!attachments.length && !loading" class="empty-state">
        No documents yet. Upload a file and link it to a customer, invoice, company, or another record.
      </div>
      <div v-else class="table-wrap">
        <table class="data-table">
          <thead>
            <tr>
              <th>File Name</th><th>Entity</th><th class="num">ID</th><th>Type / Size</th>
              <th>Uploaded By</th><th>Created</th><th class="center">Actions</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in visible" :key="attachmentId(row) || fileName(row)">
              <td class="bold">{{ fileName(row) || '—' }}</td>
              <td><span class="tag">{{ entityOf(row) || '—' }}</span></td>
              <td class="num">{{ text(entityIdOf(row)) }}</td>
              <td>{{ typeSizeOf(row) }}</td>
              <td>{{ text(uploaderOf(row)) }}</td>
              <td>{{ text(createdOf(row)) }}</td>
              <td class="center">
                <button class="btn" type="button" @click="download(row)"><span class="btn-icon">⇩</span> Download</button>
                <button class="btn" type="button" @click="remove(row)"><span class="btn-icon">✕</span> Delete</button>
              </td>
            </tr>
            <tr v-if="!visible.length"><td class="center" colspan="7">No attachments match your search or filter.</td></tr>
          </tbody>
        </table>
      </div>
    </section>

    <QbdDialog title="Upload Attachment" icon="attachments" :open="uploadDialog" @close="uploadDialog = false">
      <form id="attachment-upload-form" class="field-grid" @submit.prevent="upload">
        <div class="field">
          <label class="required" for="upload-entity-type">Entity Type:</label>
          <div class="control">
            <select id="upload-entity-type" v-model="uploadForm.entity_type" required>
              <option value="">— Select —</option>
              <option v-for="type in ENTITY_TYPES" :key="type" :value="type">{{ type }}</option>
            </select>
          </div>
        </div>
        <div class="field">
          <label class="required" for="upload-entity-id">Entity ID:</label>
          <div class="control">
            <input id="upload-entity-id" v-model="uploadForm.entity_id" type="number" min="0" step="1" required />
          </div>
        </div>
        <div class="field full">
          <label class="required" for="upload-file">File:</label>
          <div class="control"><input id="upload-file" ref="fileInput" type="file" required /></div>
        </div>
      </form>
      <p v-if="uploadError" class="error-bar">{{ uploadError }}</p>
      <p class="hint">Company documents use entity ID 0; all other records need a positive numeric ID.</p>
      <template #footer>
        <button class="btn primary" type="submit" form="attachment-upload-form" :disabled="uploading">Upload</button>
        <button class="btn" type="button" :disabled="uploading" @click="uploadDialog = false">Cancel</button>
      </template>
    </QbdDialog>
  </QbdWindow>
</template>
