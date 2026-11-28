<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api'
import QbdWindow from '../components/QbdWindow.vue'

const route = useRoute()
const router = useRouter()

const customers = ref([])
const catalog = ref([])
const loading = ref(true)
const saving = ref(false)
const error = ref('')
const saveError = ref('')

const today = () => new Date().toISOString().slice(0, 10)
const asArray = (value) => (Array.isArray(value) ? value : [])
const newLine = () => ({ item_id: '', description: '', quantity: 1, unit_price: 0, amount: 0 })
const blankForm = () => ({
  customer_id: '',
  estimate_date: today(),
  expiration_date: today(),
  status: 'draft',
  message: '',
  items: [newLine()],
})
const form = ref(blankForm())

const isEdit = computed(() => Boolean(route.params.id))
const statuses = ['draft', 'sent', 'accepted', 'rejected', 'converted']
const money = (value) => `$${Number(value ?? 0).toFixed(2)}`

const customerOptions = computed(() => {
  const options = [...customers.value]
  const current = String(form.value.customer_id ?? '')
  if (current && !options.some((row) => String(row.id) === current)) {
    options.push({ id: current, name: `Customer #${current}` })
  }
  return options
})

const total = computed(() => form.value.items.reduce(
  (sum, line) => sum + (Number(line.quantity) || 0) * (Number(line.unit_price) || 0),
  0,
))

function recalc(line) {
  line.amount = Number(((Number(line.quantity) || 0) * (Number(line.unit_price) || 0)).toFixed(2))
}

function onItemChange(line) {
  const picked = catalog.value.find((item) => String(item.id) === String(line.item_id))
  line.description = picked ? (picked.description || picked.name || '') : ''
  line.unit_price = picked ? Number(picked.price ?? 0) : 0
  recalc(line)
}

function addLine() {
  form.value.items.push(newLine())
}

function removeLine(index) {
  form.value.items.splice(index, 1)
  if (!form.value.items.length) form.value.items.push(newLine())
}

function isBlankLine(line) {
  const hasItem = String(line?.item_id ?? '').trim() !== ''
  const hasDescription = String(line?.description ?? '').trim() !== ''
  return !hasItem && !hasDescription && Number(line?.amount ?? 0) === 0
}

async function initialize() {
  loading.value = true
  error.value = ''
  saveError.value = ''
  form.value = blankForm()
  try {
    const [customerList, itemList] = await Promise.all([
      api.get('/customers'),
      api.get('/items'),
    ])
    customers.value = asArray(customerList)
    catalog.value = asArray(itemList)
    if (isEdit.value) {
      const estimate = await api.get(`/estimates/${route.params.id}`)
      form.value = {
        customer_id: estimate?.customer_id ?? '',
        estimate_date: String(estimate?.estimate_date || today()).slice(0, 10),
        expiration_date: String(estimate?.expiration_date || today()).slice(0, 10),
        status: estimate?.status || 'draft',
        message: estimate?.message ?? '',
        items: (asArray(estimate?.items).length ? estimate.items : [newLine()]).map((line) => ({
          id: line?.id,
          estimate_id: line?.estimate_id,
          item_id: line?.item_id ?? '',
          description: line?.description ?? '',
          quantity: line?.quantity ?? 0,
          unit_price: line?.unit_price ?? 0,
          amount: line?.amount ?? 0,
        })),
      }
      form.value.items.forEach(recalc)
    } else if (route.query.customer_id) {
      form.value.customer_id = String(route.query.customer_id)
    }
  } catch (e) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}

function payloadItems() {
  return form.value.items
    .filter((line) => !isBlankLine(line))
    .map((line) => {
      const picked = catalog.value.find((item) => String(item.id) === String(line.item_id))
      const item = {
        description: String(line.description ?? '').trim() || picked?.name || '',
        quantity: Number(line.quantity) || 0,
        unit_price: Number(line.unit_price) || 0,
        amount: Number(((Number(line.quantity) || 0) * (Number(line.unit_price) || 0)).toFixed(2)),
      }
      if (line.item_id !== '' && line.item_id != null) item.item_id = Number(line.item_id)
      if (line.id) item.id = line.id
      if (line.estimate_id) item.estimate_id = line.estimate_id
      return item
    })
}

async function save(mode) {
  saveError.value = ''
  if (!form.value.customer_id) {
    saveError.value = 'Select a customer before saving.'
    return
  }
  if (!form.value.estimate_date || !form.value.expiration_date) {
    saveError.value = 'Estimate date and expiration date are required.'
    return
  }
  if (form.value.expiration_date < form.value.estimate_date) {
    saveError.value = 'Expiration date cannot be before the estimate date.'
    return
  }
  const lines = payloadItems()
  if (!lines.length) {
    saveError.value = 'Add at least one line item with an item or description.'
    return
  }
  if (lines.some((line) => !line.description)) {
    saveError.value = 'Each line needs an item or a description.'
    return
  }

  const payload = {
    customer_id: Number(form.value.customer_id),
    estimate_date: form.value.estimate_date,
    expiration_date: form.value.expiration_date,
    status: form.value.status,
    message: form.value.message ?? '',
    items: lines,
  }
  if (isEdit.value) payload.id = Number(route.params.id)

  saving.value = true
  try {
    if (isEdit.value) await api.put(`/estimates/${route.params.id}`, payload)
    else await api.post('/estimates', payload)
    if (mode === 'new') {
      const customerId = form.value.customer_id
      const target = {
        path: '/estimates/new',
        query: customerId ? { customer_id: String(customerId) } : {},
      }
      if (route.fullPath === router.resolve(target).fullPath) {
        await initialize()
      } else {
        await router.push(target)
      }
    } else {
      await router.push('/estimates')
    }
  } catch (e) {
    saveError.value = e.message
  } finally {
    saving.value = false
  }
}

async function remove() {
  if (!isEdit.value) return
  if (!window.confirm(`Delete estimate #${route.params.id}?`)) return
  saveError.value = ''
  try {
    await api.del(`/estimates/${route.params.id}`)
    await router.push('/estimates')
  } catch (e) {
    saveError.value = e.message
  }
}

function cancel() {
  router.push('/estimates')
}

let alive = true
onBeforeUnmount(() => { alive = false })
watch(
  () => `${route.params.id ?? ''}|${route.query.customer_id ?? ''}`,
  () => {
    if (alive && (route.path === '/estimates/new' || String(route.params.id ?? ''))) initialize()
  },
)
onMounted(initialize)
</script>

<template>
  <QbdWindow
    title="Estimate"
    :subtitle="isEdit ? `Edit Estimate #${route.params.id}` : 'New Estimate'"
    icon="estimates"
  >
    <template #toolbar>
      <button class="btn primary" type="button" :disabled="loading || saving" @click="save('close')">Save &amp; Close</button>
      <button class="btn" type="button" :disabled="loading || saving" @click="save('new')">Save &amp; New</button>
      <span class="toolbar-sep"></span>
      <button class="btn" type="button" :disabled="saving" @click="cancel">Cancel</button>
      <button class="btn" type="button" :disabled="!isEdit || loading || saving" @click="remove"><span class="btn-icon">✕</span> Delete</button>
    </template>

    <p v-if="error" class="error-bar">{{ error }}</p>
    <p v-if="saveError" class="error-bar">{{ saveError }}</p>
    <div v-if="loading" class="notice">Loading estimate…</div>
    <template v-else>
      <div class="field-grid">
        <div class="field full">
          <label class="required" for="estimate-customer">Customer:</label>
          <div class="control">
            <select id="estimate-customer" v-model="form.customer_id" required>
              <option value="" disabled>Select customer…</option>
              <option v-for="customer in customerOptions" :key="customer.id" :value="customer.id">{{ customer.name }}</option>
            </select>
          </div>
        </div>
        <div class="field">
          <label class="required" for="estimate-date">Date:</label>
          <div class="control"><input id="estimate-date" v-model="form.estimate_date" type="date" required /></div>
        </div>
        <div class="field">
          <label class="required" for="estimate-expires">Expires:</label>
          <div class="control"><input id="estimate-expires" v-model="form.expiration_date" type="date" required /></div>
        </div>
        <div class="field">
          <label for="estimate-status">Status:</label>
          <div class="control">
            <select id="estimate-status" v-model="form.status">
              <option v-for="status in statuses" :key="status" :value="status">{{ status }}</option>
            </select>
          </div>
        </div>
        <div class="field">
          <label for="estimate-message">Message:</label>
          <div class="control"><input id="estimate-message" v-model="form.message" type="text" /></div>
        </div>
      </div>
      <p v-if="!customers.length" class="notice">
        No customers yet. <RouterLink to="/customers">Create a customer</RouterLink> before saving this estimate.
      </p>

      <div class="table-caption">
        <strong>Line Items</strong>
        <button class="btn" type="button" :disabled="saving" @click="addLine"><span class="btn-icon">✚</span> Add Line</button>
      </div>
      <div class="table-wrap">
        <table class="line-items">
          <thead>
            <tr><th>Item</th><th>Description</th><th class="num">Qty</th><th class="num">Unit Price</th><th class="num">Amount</th><th class="center">Remove</th></tr>
          </thead>
          <tbody>
            <tr v-for="(line, index) in form.items" :key="index">
              <td>
                <select v-model="line.item_id" :aria-label="`Item for line ${index + 1}`" @change="onItemChange(line)">
                  <option value="">— No item —</option>
                  <option v-for="item in catalog" :key="item.id" :value="item.id">{{ item.name }}</option>
                </select>
              </td>
              <td><input v-model="line.description" type="text" :aria-label="`Description for line ${index + 1}`" /></td>
              <td class="num"><input v-model.number="line.quantity" type="number" min="0" step="0.01" :aria-label="`Quantity for line ${index + 1}`" @input="recalc(line)" /></td>
              <td class="num"><input v-model.number="line.unit_price" type="number" min="0" step="0.01" :aria-label="`Unit price for line ${index + 1}`" @input="recalc(line)" /></td>
              <td class="num"><input :value="money(line.amount)" type="text" readonly tabindex="-1" :aria-label="`Amount for line ${index + 1}`" /></td>
              <td class="center"><button class="row-remove" type="button" title="Remove line" :disabled="saving" @click="removeLine(index)">✕</button></td>
            </tr>
            <tr v-if="!form.items.length"><td class="center" colspan="6">No line items. Use Add Line to add one.</td></tr>
          </tbody>
          <tfoot>
            <tr><th colspan="4" class="num">Total</th><th class="num">{{ money(total) }}</th><th></th></tr>
          </tfoot>
        </table>
      </div>
    </template>
  </QbdWindow>
</template>
