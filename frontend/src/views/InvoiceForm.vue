<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api'
import QbdWindow from '../components/QbdWindow.vue'

const route = useRoute()
const router = useRouter()

const customers = ref([])
const catalog = ref([])
const taxCodes = ref([])
const loading = ref(true)
const saving = ref(false)
const error = ref('')
const saveError = ref('')

const today = () => new Date().toISOString().slice(0, 10)
const newLine = () => ({ item_id: '', description: '', quantity: 1, unit_price: 0, amount: 0 })
const blankForm = () => ({
  customer_id: '',
  issue_date: today(),
  due_date: today(),
  status: 'draft',
  memo: '',
  tax_code_id: '',
  tax_amount: 0,
  items: [newLine()],
})
const form = ref(blankForm())

const isEdit = computed(() => Boolean(route.params.id))
const statuses = ['draft', 'sent', 'paid', 'overdue']
const money = (value) => `$${Number(value ?? 0).toFixed(2)}`

const costByItemId = computed(() => Object.fromEntries(
  catalog.value.map((item) => [String(item.id), Number(item.cost ?? 0)]),
))
const unitCostFor = (line) => costByItemId.value[String(line.item_id ?? '')] ?? 0
const estimatedCogs = (line) => Number(((Number(line.quantity) || 0) * unitCostFor(line)).toFixed(2))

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

const selectedTaxCode = computed(() => taxCodes.value.find(
  (code) => String(code.id) === String(form.value.tax_code_id ?? ''),
) || null)

const taxAmount = computed(() => Number((
  total.value * Number(selectedTaxCode.value?.rate ?? 0)
).toFixed(2)))

function recalc(line) {
  line.amount = Number(((Number(line.quantity) || 0) * (Number(line.unit_price) || 0)).toFixed(2))
}

function onItemChange(line) {
  const picked = catalog.value.find((item) => String(item.id) === String(line.item_id))
  if (picked) {
    line.description = picked.description || picked.name || ''
    line.unit_price = Number(picked.price ?? 0)
  } else {
    line.description = ''
    line.unit_price = 0
  }
  recalc(line)
}

function addLine() {
  form.value.items.push(newLine())
}

function removeLine(index) {
  form.value.items.splice(index, 1)
  if (!form.value.items.length) form.value.items.push(newLine())
}

async function initialize() {
  loading.value = true
  error.value = ''
  saveError.value = ''
  form.value = blankForm()
  try {
    const [customerList, itemList, taxList] = await Promise.all([
      api.get('/customers'),
      api.get('/items'),
      api.get('/tax-codes').catch(() => []),
    ])
    customers.value = Array.isArray(customerList) ? customerList : []
    catalog.value = Array.isArray(itemList) ? itemList : []
    taxCodes.value = Array.isArray(taxList) ? taxList : []
    if (isEdit.value) {
      const invoice = await api.get(`/invoices/${route.params.id}`)
      form.value = {
        customer_id: invoice?.customer_id ?? '',
        issue_date: invoice?.issue_date || today(),
        due_date: invoice?.due_date || today(),
        status: invoice?.status || 'draft',
        memo: invoice?.memo ?? '',
        tax_code_id: invoice?.tax_code_id != null ? String(invoice.tax_code_id) : '',
        tax_amount: Number(invoice?.tax_amount ?? 0),
        items: (Array.isArray(invoice?.items) && invoice.items.length ? invoice.items : [newLine()]).map((line) => ({
          id: line?.id,
          invoice_id: line?.invoice_id,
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
  return form.value.items.map((line) => {
    const item = {
      description: String(line.description ?? '').trim(),
      quantity: Number(line.quantity) || 0,
      unit_price: Number(line.unit_price) || 0,
      amount: Number(((Number(line.quantity) || 0) * (Number(line.unit_price) || 0)).toFixed(2)),
    }
    if (line.item_id !== '' && line.item_id != null) item.item_id = Number(line.item_id)
    if (line.id) item.id = line.id
    if (line.invoice_id) item.invoice_id = line.invoice_id
    return item
  })
}

async function save(mode) {
  saveError.value = ''
  if (!form.value.customer_id) {
    saveError.value = 'Select a customer before saving.'
    return
  }
  if (!form.value.issue_date || !form.value.due_date) {
    saveError.value = 'Issue date and due date are required.'
    return
  }
  if (!payloadItems().some((line) => line.description)) {
    saveError.value = 'Add at least one line item with a description.'
    return
  }

  const payload = {
    customer_id: Number(form.value.customer_id),
    issue_date: form.value.issue_date,
    due_date: form.value.due_date,
    status: form.value.status,
    memo: form.value.memo ?? '',
    tax_code_id: form.value.tax_code_id === '' ? null : Number(form.value.tax_code_id),
    tax_amount: taxAmount.value,
    items: payloadItems(),
  }
  if (isEdit.value) payload.id = Number(route.params.id)

  saving.value = true
  try {
    if (isEdit.value) await api.put(`/invoices/${route.params.id}`, payload)
    else await api.post('/invoices', payload)
    if (mode === 'new') {
      const customerId = form.value.customer_id
      const target = {
        path: '/invoices/new',
        query: customerId ? { customer_id: String(customerId) } : {},
      }
      if (route.fullPath === router.resolve(target).fullPath) {
        await initialize()
      } else {
        await router.push(target)
      }
    } else {
      await router.push('/invoices')
    }
  } catch (e) {
    saveError.value = e.message
  } finally {
    saving.value = false
  }
}

async function remove() {
  if (!isEdit.value) return
  if (!window.confirm(`Delete invoice #${route.params.id}?`)) return
  saveError.value = ''
  try {
    await api.del(`/invoices/${route.params.id}`)
    await router.push('/invoices')
  } catch (e) {
    saveError.value = e.message
  }
}

function cancel() {
  router.push('/invoices')
}

let alive = true
onBeforeUnmount(() => { alive = false })
watch(
  () => `${route.params.id ?? ''}|${route.query.customer_id ?? ''}`,
  () => {
    if (alive && (route.path === '/invoices/new' || String(route.params.id ?? ''))) initialize()
  },
)
onMounted(initialize)
</script>

<template>
  <QbdWindow
    title="Invoice"
    :subtitle="isEdit ? `Edit Invoice #${route.params.id}` : 'New Invoice'"
    icon="invoices"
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
    <div v-if="loading" class="notice">Loading invoice…</div>
    <template v-else>
      <div class="field-grid">
        <div class="field full">
          <label class="required" for="invoice-customer">Customer:</label>
          <div class="control">
            <select id="invoice-customer" v-model="form.customer_id" required>
              <option value="" disabled>Select customer…</option>
              <option v-for="customer in customerOptions" :key="customer.id" :value="customer.id">{{ customer.name }}</option>
            </select>
          </div>
        </div>
        <div class="field">
          <label class="required" for="invoice-issue">Issue Date:</label>
          <div class="control"><input id="invoice-issue" v-model="form.issue_date" type="date" required /></div>
        </div>
        <div class="field">
          <label class="required" for="invoice-due">Due Date:</label>
          <div class="control"><input id="invoice-due" v-model="form.due_date" type="date" required /></div>
        </div>
        <div class="field">
          <label for="invoice-status">Status:</label>
          <div class="control">
            <select id="invoice-status" v-model="form.status">
              <option v-for="status in statuses" :key="status">{{ status }}</option>
            </select>
          </div>
        </div>
        <div class="field">
          <label for="invoice-tax-code">Tax Code:</label>
          <div class="control">
            <select id="invoice-tax-code" v-model="form.tax_code_id">
              <option value="">— None —</option>
              <option v-for="code in taxCodes" :key="code.id" :value="String(code.id)">
                {{ code.name }} ({{ (Number(code.rate ?? 0) * 100).toFixed(2) }}%)
              </option>
            </select>
          </div>
        </div>
        <div class="field">
          <label>Tax:</label>
          <div class="control"><input :value="money(taxAmount)" type="text" readonly tabindex="-1" /></div>
        </div>
        <div class="field full">
          <label for="invoice-memo">Memo:</label>
          <div class="control"><input id="invoice-memo" v-model="form.memo" type="text" /></div>
        </div>
      </div>
      <p v-if="!customers.length" class="notice">
        No customers yet. <RouterLink to="/customers">Create a customer</RouterLink> before saving this invoice.
      </p>

      <div class="table-caption">
        <strong>Line Items</strong>
        <button class="btn" type="button" :disabled="saving" @click="addLine"><span class="btn-icon">✚</span> Add Line</button>
      </div>
      <div class="table-wrap">
        <table class="line-items">
          <thead>
            <tr>
              <th>Item</th><th>Description</th><th class="num">Qty</th><th class="num">Unit Price</th>
              <th class="num">Unit Cost</th><th class="num">Est. COGS</th>
              <th class="num">Amount</th><th class="center">Remove</th>
            </tr>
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
              <td class="num"><input :value="money(unitCostFor(line))" type="text" readonly tabindex="-1" :aria-label="`Unit cost for line ${index + 1}`" /></td>
              <td class="num"><input :value="money(estimatedCogs(line))" type="text" readonly tabindex="-1" :aria-label="`Estimated COGS for line ${index + 1}`" /></td>
              <td class="num"><input :value="money(line.amount)" type="text" readonly tabindex="-1" :aria-label="`Amount for line ${index + 1}`" /></td>
              <td class="center"><button class="row-remove" type="button" title="Remove line" :disabled="saving" @click="removeLine(index)">✕</button></td>
            </tr>
            <tr v-if="!form.items.length"><td class="center" colspan="8">No line items. Use Add Line to add one.</td></tr>
          </tbody>
          <tfoot>
            <tr><th colspan="6" class="num">Subtotal</th><th class="num">{{ money(total) }}</th><th></th></tr>
            <tr><th colspan="6" class="num">Tax</th><th class="num">{{ money(taxAmount) }}</th><th></th></tr>
            <tr><th colspan="6" class="num">Total</th><th class="num">{{ money(total + taxAmount) }}</th><th></th></tr>
          </tfoot>
        </table>
      </div>
    </template>
  </QbdWindow>
</template>
