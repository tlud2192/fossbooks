<script setup>
import { onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api'
import QbdWindow from '../components/QbdWindow.vue'
import QbdDialog from '../components/QbdDialog.vue'
import NavIcon from '../components/NavIcon.vue'
import { downloadCsv } from '../utils/export'
import { changePassword } from '../auth'

const route = useRoute()
const router = useRouter()
const tab = ref('info')
const error = ref('')
const saved = ref(false)
const loading = ref(true)

const blank = () => ({
  name: 'Sample Company, Inc.',
  address: '',
  city: '',
  state: '',
  zip: '',
  phone: '',
  email: '',
  fiscal_year_start: '01-01',
})
const company = ref(blank())

const preferences = ref({
  date_format: 'MM/DD/YYYY',
  negative_in_red: true,
  warn_on_delete: true,
  show_home_flow: true,
})

const users = ref([])
const usersLoading = ref(false)
const usersError = ref('')
const userDialog = ref(false)
const editingUserId = ref(null)
const userForm = ref(blankUser())
const userError = ref('')
const passwordDialog = ref(false)
const passwordForm = ref({ current: '', next: '', confirm: '' })
const passwordError = ref('')
const passwordSaved = ref(false)

function openPasswordDialog() {
  passwordForm.value = { current: '', next: '', confirm: '' }
  passwordError.value = ''
  passwordSaved.value = false
  passwordDialog.value = true
}

async function savePassword() {
  passwordError.value = ''
  if (passwordForm.value.next !== passwordForm.value.confirm) {
    passwordError.value = 'New passwords do not match.'
    return
  }
  try {
    await changePassword(passwordForm.value.current, passwordForm.value.next)
    passwordSaved.value = true
    setTimeout(() => { passwordDialog.value = false }, 700)
  } catch (e) {
    passwordError.value = e.message
  }
}

function blankUser() {
  return { username: '', full_name: '', role: 'bookkeeper', active: true, password: '' }
}

const roles = ['admin', 'bookkeeper', 'readonly']

const fiscalYears = [
  { value: '01-01', label: 'January' }, { value: '02-01', label: 'February' }, { value: '03-01', label: 'March' },
  { value: '04-01', label: 'April' }, { value: '05-01', label: 'May' }, { value: '06-01', label: 'June' },
  { value: '07-01', label: 'July' }, { value: '08-01', label: 'August' }, { value: '09-01', label: 'September' },
  { value: '10-01', label: 'October' }, { value: '11-01', label: 'November' }, { value: '12-01', label: 'December' },
]

function loadPreferences() {
  try {
    const stored = JSON.parse(localStorage.getItem('fossboooks-preferences') || '{}')
    preferences.value = { ...preferences.value, ...stored }
  } catch {
    // keep defaults
  }
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    const data = await api.get('/company')
    if (data) company.value = { ...blank(), ...data }
  } catch (e) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}

async function save() {
  error.value = ''
  saved.value = false
  try {
    const data = await api.put('/company', company.value)
    if (data) company.value = { ...company.value, ...data }
    saved.value = true
  } catch (e) {
    error.value = e.message
  }
}

function savePreferences() {
  localStorage.setItem('fossboooks-preferences', JSON.stringify(preferences.value))
  saved.value = true
}

function switchTab(next) {
  tab.value = next
  router.replace({ path: '/company', query: next === 'info' ? {} : { tab: next } })
}

async function loadUsers() {
  usersLoading.value = true
  usersError.value = ''
  try {
    const data = await api.get('/users')
    users.value = Array.isArray(data) ? data : []
  } catch (e) {
    usersError.value = e.message
    users.value = []
  } finally {
    usersLoading.value = false
  }
}

function openNewUser() {
  editingUserId.value = null
  userForm.value = blankUser()
  userError.value = ''
  userDialog.value = true
}

function openEditUser(user) {
  editingUserId.value = user.id
  userForm.value = {
    username: user.username || '',
    full_name: user.full_name || '',
    role: user.role || 'bookkeeper',
    active: user.active !== false,
    password: '',
  }
  userError.value = ''
  userDialog.value = true
}

async function saveUser() {
  userError.value = ''
  try {
    if (editingUserId.value != null) await api.put(`/users/${editingUserId.value}`, userForm.value)
    else await api.post('/users', userForm.value)
    userDialog.value = false
    await loadUsers()
  } catch (e) {
    userError.value = e.message
  }
}

async function deleteUser(user) {
  if (!window.confirm(`Delete user "${user.username}"?`)) return
  try {
    await api.del(`/users/${user.id}`)
    await loadUsers()
  } catch (e) {
    usersError.value = e.message
  }
}

function exportUsers() {
  downloadCsv('users.csv', [
    { label: 'Username', key: 'username' }, { label: 'Full Name', key: 'full_name' },
    { label: 'Role', key: 'role' }, { label: 'Active', key: 'active' },
  ], users.value)
}

watch(() => route.query.tab, (value) => {
  const next = String(value || 'info')
  tab.value = ['info', 'preferences', 'users'].includes(next) ? next : 'info'
}, { immediate: true })

watch(tab, (value) => {
  if (value === 'users' && !users.value.length && !usersLoading.value) loadUsers()
})

onMounted(() => {
  loadPreferences()
  load()
})
</script>

<template>
  <QbdWindow title="Company Information" subtitle="Sample Company, Inc." icon="company">
    <template #toolbar>
      <button v-if="tab === 'info'" class="btn primary" type="button" @click="save"><span class="btn-icon">✓</span> Save</button>
      <button v-else-if="tab === 'preferences'" class="btn primary" type="button" @click="savePreferences"><span class="btn-icon">✓</span> Save Preferences</button>
      <button v-else class="btn primary" type="button" @click="openNewUser"><span class="btn-icon">✚</span> New User</button>
      <button class="btn" type="button" @click="load"><span class="btn-icon">↻</span> Refresh</button>
      <button v-if="tab === 'preferences'" class="btn" type="button" @click="openPasswordDialog"><span class="btn-icon">⚿</span> Change Password</button>
      <span class="toolbar-sep"></span>
      <button v-if="tab === 'users'" class="btn" type="button" @click="exportUsers"><span class="btn-icon">⇩</span> Export</button>
      <button class="btn" type="button" @click="router.push('/accounts')">Chart of Accounts</button>
      <button class="btn" type="button" @click="router.push('/attachments')">Documents</button>
      <button class="btn" type="button" @click="router.push('/audit-log')">Audit Log</button>
      <button class="btn" type="button" @click="router.push('/reports?report=summary')">Company Snapshot</button>
    </template>

    <p v-if="error && tab === 'info'" class="error-bar">{{ error }}</p>
    <p v-else-if="saved" class="notice">Changes saved.</p>

    <div class="local-tabs">
      <button class="local-tab" :class="{ active: tab === 'info' }" type="button" @click="switchTab('info')">Company Information</button>
      <button class="local-tab" :class="{ active: tab === 'preferences' }" type="button" @click="switchTab('preferences')">Preferences</button>
      <button class="local-tab" :class="{ active: tab === 'users' }" type="button" @click="switchTab('users')">Users &amp; Permissions</button>
    </div>

    <div v-if="tab === 'info'" class="local-panel split-view">
      <form id="company-form" class="field-grid" @submit.prevent="save">
        <div class="field full"><label class="required" for="company-name">Company Name:</label><div class="control"><input id="company-name" v-model="company.name" type="text" required /></div></div>
        <div class="field full"><label for="company-address">Address:</label><div class="control"><input id="company-address" v-model="company.address" type="text" /></div></div>
        <div class="field"><label for="company-city">City:</label><div class="control"><input id="company-city" v-model="company.city" type="text" /></div></div>
        <div class="field"><label for="company-state">State:</label><div class="control"><input id="company-state" v-model="company.state" type="text" /></div></div>
        <div class="field"><label for="company-zip">ZIP Code:</label><div class="control"><input id="company-zip" v-model="company.zip" type="text" /></div></div>
        <div class="field"><label for="company-phone">Phone:</label><div class="control"><input id="company-phone" v-model="company.phone" type="text" /></div></div>
        <div class="field full"><label for="company-email">Email:</label><div class="control"><input id="company-email" v-model="company.email" type="text" /></div></div>
        <div class="field full">
          <label for="company-fiscal">Fiscal Year Starts:</label>
          <div class="control"><select id="company-fiscal" v-model="company.fiscal_year_start"><option v-for="month in fiscalYears" :key="month.value" :value="month.value">{{ month.label }}</option></select></div>
        </div>
      </form>

      <aside class="detail-card">
        <h3><NavIcon name="company" :size="14" /> Company Quick Links</h3>
        <div class="detail-actions">
          <button class="btn" type="button" @click="router.push('/customers')">Customers</button>
          <button class="btn" type="button" @click="router.push('/vendors')">Vendors</button>
          <button class="btn" type="button" @click="router.push('/items')">Items</button>
          <button class="btn" type="button" @click="router.push('/inventory')">Inventory</button>
          <button class="btn" type="button" @click="router.push('/banking')">Bank Accounts</button>
          <button class="btn" type="button" @click="router.push('/tax-codes')">Sales Tax</button>
          <button class="btn" type="button" @click="router.push('/budgets')">Budgets</button>
          <button class="btn" type="button" @click="router.push('/reports?report=profit-and-loss')">Profit &amp; Loss</button>
          <button class="btn" type="button" @click="router.push('/reports?report=balance-sheet')">Balance Sheet</button>
        </div>
        <div class="detail-row"><span class="label">Edition</span><span class="value">Desktop Clone</span></div>
        <div class="detail-row"><span class="label">Version</span><span class="value">0.3</span></div>
      </aside>
    </div>

    <div v-else-if="tab === 'preferences'" class="local-panel">
      <div class="detail-card" style="max-width: 620px">
        <h3><NavIcon name="company" :size="14" /> Application Preferences</h3>
        <div class="detail-row"><span class="label">Date format</span><span class="value"><select v-model="preferences.date_format"><option>MM/DD/YYYY</option><option>DD/MM/YYYY</option><option>YYYY-MM-DD</option></select></span></div>
        <div class="detail-row"><span class="label">Show negative amounts in red</span><span class="value"><input v-model="preferences.negative_in_red" type="checkbox" /></span></div>
        <div class="detail-row"><span class="label">Warn before deleting</span><span class="value"><input v-model="preferences.warn_on_delete" type="checkbox" /></span></div>
        <div class="detail-row"><span class="label">Show Home flow shortcuts</span><span class="value"><input v-model="preferences.show_home_flow" type="checkbox" /></span></div>
        <div class="detail-actions"><button class="btn primary" type="button" @click="savePreferences">Save Preferences</button></div>
      </div>
    </div>

    <div v-else class="local-panel">
      <p v-if="usersError" class="error-bar">{{ usersError }}</p>
      <p v-if="usersLoading" class="hint">Loading users…</p>
      <div class="notice">Roles are enforced by the API: administrators manage users and company settings, bookkeepers enter transactions, and readonly users can view lists and reports. New users need a password.</div>
      <div class="table-wrap">
        <table class="data-table">
          <thead><tr><th>Username</th><th>Full Name</th><th>Role</th><th class="center">Active</th><th class="center">Actions</th></tr></thead>
          <tbody>
            <tr v-for="user in users" :key="user.id">
              <td>{{ user.username }}</td>
              <td>{{ user.full_name || '' }}</td>
              <td><span class="tag">{{ user.role }}</span></td>
              <td class="center">{{ user.active === false ? 'No' : 'Yes' }}</td>
              <td class="center"><button class="btn" type="button" @click="openEditUser(user)">Edit</button> <button class="btn" type="button" @click="deleteUser(user)">Delete</button></td>
            </tr>
            <tr v-if="!users.length && !usersLoading"><td class="center" colspan="5">No users defined.</td></tr>
          </tbody>
        </table>
      </div>
      <div class="table-caption">{{ users.length }} user{{ users.length === 1 ? '' : 's' }}</div>
    </div>

    <QbdDialog :title="editingUserId != null ? 'Edit User' : 'New User'" icon="users" :open="userDialog" @close="userDialog = false">
      <form id="user-form" class="field-grid" @submit.prevent="saveUser">
        <div class="field full"><label class="required" for="user-username">Username:</label><div class="control"><input id="user-username" v-model="userForm.username" type="text" required /></div></div>
        <div class="field full"><label for="user-name">Full Name:</label><div class="control"><input id="user-name" v-model="userForm.full_name" type="text" /></div></div>
        <div class="field full">
          <label for="user-password">Password:</label>
          <div class="control">
            <input id="user-password" v-model="userForm.password" type="password" autocomplete="new-password"
              :placeholder="editingUserId != null ? 'Blank to keep current password' : 'At least 4 characters'" />
          </div>
        </div>
        <div class="field"><label for="user-role">Role:</label><div class="control"><select id="user-role" v-model="userForm.role"><option v-for="role in roles" :key="role" :value="role">{{ role }}</option></select></div></div>
        <div class="field check"><label for="user-active">Active</label><div class="control"><input id="user-active" v-model="userForm.active" type="checkbox" /></div></div>
      </form>
      <p v-if="userError" class="error-bar">{{ userError }}</p>
      <template #footer>
        <button class="btn primary" type="submit" form="user-form">Save &amp; Close</button>
        <button class="btn" type="button" @click="userDialog = false">Cancel</button>
      </template>
    </QbdDialog>

    <QbdDialog title="Change Password" icon="users" :open="passwordDialog" @close="passwordDialog = false">
      <form id="password-form" class="field-grid" @submit.prevent="savePassword">
        <div class="field full"><label class="required" for="password-current">Current Password:</label><div class="control"><input id="password-current" v-model="passwordForm.current" type="password" autocomplete="current-password" required /></div></div>
        <div class="field full"><label class="required" for="password-next">New Password:</label><div class="control"><input id="password-next" v-model="passwordForm.next" type="password" autocomplete="new-password" minlength="4" required /></div></div>
        <div class="field full"><label class="required" for="password-confirm">Confirm New Password:</label><div class="control"><input id="password-confirm" v-model="passwordForm.confirm" type="password" autocomplete="new-password" minlength="4" required /></div></div>
      </form>
      <p v-if="passwordError" class="error-bar">{{ passwordError }}</p>
      <p v-else-if="passwordSaved" class="notice">Password changed. Your session has been renewed.</p>
      <template #footer>
        <button class="btn primary" type="submit" form="password-form">Save &amp; Close</button>
        <button class="btn" type="button" @click="passwordDialog = false">Cancel</button>
      </template>
    </QbdDialog>
  </QbdWindow>
</template>
