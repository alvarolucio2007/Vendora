<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import Button from 'primevue/button'
import Column from 'primevue/column'
import ConfirmDialog from 'primevue/confirmdialog'
import DataTable from 'primevue/datatable'
import Dialog from 'primevue/dialog'
import IconField from 'primevue/iconfield'
import InputIcon from 'primevue/inputicon'
import InputNumber from 'primevue/inputnumber'
import InputText from 'primevue/inputtext'
import Message from 'primevue/message'
import Select from 'primevue/select'
import Tab from 'primevue/tab'
import TabList from 'primevue/tablist'
import TabPanel from 'primevue/tabpanel'
import TabPanels from 'primevue/tabpanels'
import Tabs from 'primevue/tabs'
import Tag from 'primevue/tag'
import { useConfirm } from 'primevue/useconfirm'
import { addOrder, deleteOrder, editOrder, getOrderById, getOrdersUserId } from '@/client'
import { getAuthToken } from '@/auth/token'

interface OrderItem {
  id?: string
  product_id: string
  product_name: string
  sku: string
  quantity: number
  unit_price_cents: number
}

interface OrderRow {
  id: string
  user_id: string
  status: string
  total_cents: number
  items: OrderItem[]
  created_at?: string
}

interface OrderItemForm {
  product_id: string
  product_name: string
  sku: string
  quantity: number
  unit_price_cents: number
}

const ORDER_STATUSES = ['pending', 'processing', 'paid', 'shipped', 'delivered', 'cancelled']

const activeTab = ref<'search' | 'create' | 'edit'>('search')

const searchMode = ref<'user' | 'order'>('user')
const searchQuery = ref('')
const orders = ref<OrderRow[]>([])
const errorMessage = ref('')
const successMessage = ref('')
const hasSearched = ref(false)
const isSubmitting = ref(false)

const detailsVisible = ref(false)
const selectedOrder = ref<OrderRow | null>(null)

const isCreating = ref(false)
const createForm = reactive({
  user_id: '',
  status: 'PENDING',
  autoTotal: true,
  total_cents: 0,
  items: [
    {
      product_id: '',
      product_name: '',
      sku: '',
      quantity: 1,
      unit_price_cents: 0,
    },
  ] as OrderItemForm[],
})

const computedItemsTotalCents = computed(() =>
  createForm.items.reduce(
    (sum, item) => sum + (Number(item.quantity) || 0) * (Number(item.unit_price_cents) || 0),
    0,
  ),
)

const effectiveCreateTotalCents = computed(() =>
  createForm.autoTotal ? computedItemsTotalCents.value : Number(createForm.total_cents) || 0,
)

const editingOrderId = ref<string | null>(null)
const isUpdating = ref(false)
const editForm = reactive({
  user_id: '',
  status: 'PENDING',
  total_cents: 0,
})

function authHeaders() {
  const token = getAuthToken()
  return token ? { Authorization: `Bearer ${token}` } : undefined
}

function extractError(err: unknown, fallback: string): string {
  if (err && typeof err === 'object') {
    const e = err as { error?: string; message?: string; detail?: string }
    if (e.error || e.message || e.detail) {
      return e.error ?? e.message ?? e.detail ?? fallback
    }
  }
  return err instanceof Error ? err.message : fallback
}

function formatMoneyFromCents(cents: number): string {
  return new Intl.NumberFormat('en-US', {
    style: 'currency',
    currency: 'USD',
  }).format((cents || 0) / 100)
}

function formatDate(iso?: string): string {
  if (!iso) return '-'
  const date = new Date(iso)
  return Number.isNaN(date.getTime()) ? iso : date.toLocaleString()
}

function statusSeverity(status: string): 'success' | 'warn' | 'danger' | 'info' | 'secondary' {
  switch (status.toUpperCase()) {
    case 'PAID':
    case 'DELIVERED':
      return 'success'
    case 'PENDING':
    case 'PROCESSING':
      return 'warn'
    case 'CANCELLED':
      return 'danger'
    case 'SHIPPED':
      return 'info'
    default:
      return 'secondary'
  }
}

function normalizeOrders(data: unknown): OrderRow[] {
  if (!data) return []
  if (Array.isArray(data)) return data as OrderRow[]
  return [data as OrderRow]
}

async function searchOrders() {
  const trimmed = searchQuery.value.trim()
  errorMessage.value = ''
  successMessage.value = ''

  if (!trimmed) {
    orders.value = []
    hasSearched.value = false
    errorMessage.value =
      searchMode.value === 'user'
        ? 'Enter a user ID to search orders.'
        : 'Enter an order ID to search.'
    return
  }

  isSubmitting.value = true
  hasSearched.value = true

  try {
    if (searchMode.value === 'user') {
      const res = await getOrdersUserId({
        path: { id: trimmed },
        headers: authHeaders(),
      })

      if (res.error) {
        orders.value = []
        errorMessage.value = extractError(res.error, 'Failure while searching orders by user ID.')
        return
      }

      orders.value = normalizeOrders(res.data)
    } else {
      const res = await getOrderById({
        path: { id: trimmed },
        headers: authHeaders(),
      })

      if (res.error) {
        orders.value = []
        errorMessage.value = extractError(res.error, 'Failure while searching order by ID.')
        return
      }

      orders.value = normalizeOrders(res.data)
    }
  } catch (err) {
    orders.value = []
    errorMessage.value = extractError(err, 'Failure while searching orders.')
  } finally {
    isSubmitting.value = false
  }
}

function clearSearch() {
  searchQuery.value = ''
  orders.value = []
  errorMessage.value = ''
  successMessage.value = ''
  hasSearched.value = false
}

function openDetails(order: OrderRow) {
  selectedOrder.value = order
  detailsVisible.value = true
}

function addItemRow() {
  createForm.items.push({
    product_id: '',
    product_name: '',
    sku: '',
    quantity: 1,
    unit_price_cents: 0,
  })
}

function removeItemRow(index: number) {
  if (createForm.items.length > 1) {
    createForm.items.splice(index, 1)
  }
}

function resetCreateForm() {
  createForm.user_id = ''
  createForm.status = 'PENDING'
  createForm.autoTotal = true
  createForm.total_cents = 0
  createForm.items = [
    {
      product_id: '',
      product_name: '',
      sku: '',
      quantity: 1,
      unit_price_cents: 0,
    },
  ]
}

async function handleCreateOrder() {
  errorMessage.value = ''
  successMessage.value = ''

  const userId = createForm.user_id.trim()
  if (!userId) {
    errorMessage.value = 'Enter a user ID.'
    return
  }

  const invalidItem = createForm.items.some(
    (item) =>
      !item.product_id.trim() ||
      !item.product_name.trim() ||
      !item.sku.trim() ||
      item.quantity < 1 ||
      item.unit_price_cents < 0,
  )

  if (createForm.items.length === 0 || invalidItem) {
    errorMessage.value = 'Complete all required item fields (quantity >= 1).'
    return
  }

  isCreating.value = true
  try {
    const res = await addOrder({
      body: {
        user_id: userId,
        status: createForm.status,
        total_cents: effectiveCreateTotalCents.value,
        items: createForm.items.map((item) => ({
          product_id: item.product_id.trim(),
          product_name: item.product_name.trim(),
          sku: item.sku.trim(),
          quantity: Number(item.quantity),
          unit_price_cents: Number(item.unit_price_cents),
        })),
      },
      headers: authHeaders(),
    })

    if (res.error) {
      errorMessage.value = extractError(res.error, 'Failure while creating order.')
      return
    }

    const accepted = res.data as { order_id?: string; status?: string } | undefined
    successMessage.value = accepted?.order_id
      ? `Order ${accepted.order_id} accepted for processing (${accepted.status ?? 'PENDING'}).`
      : 'Order accepted for processing.'

    if (accepted?.order_id && searchMode.value === 'user' && searchQuery.value.trim() === userId) {
      const placeholder: OrderRow = {
        id: accepted.order_id,
        user_id: userId,
        status: accepted.status ?? createForm.status,
        total_cents: effectiveCreateTotalCents.value,
        items: createForm.items.map((i) => ({ ...i })),
      }
      orders.value = [placeholder, ...orders.value.filter((o) => o.id !== accepted.order_id)]
    }

    resetCreateForm()
    activeTab.value = 'search'
  } catch (err) {
    errorMessage.value = extractError(err, 'Failure while creating order.')
  } finally {
    isCreating.value = false
  }
}

function openEditTab(order: OrderRow) {
  errorMessage.value = ''
  successMessage.value = ''
  editingOrderId.value = order.id
  editForm.user_id = order.user_id
  editForm.status = order.status
  editForm.total_cents = order.total_cents
  activeTab.value = 'edit'
}

function cancelEdit() {
  editingOrderId.value = null
  editForm.user_id = ''
  editForm.status = 'PENDING'
  editForm.total_cents = 0
  activeTab.value = 'search'
}

async function handleUpdateOrder() {
  if (!editingOrderId.value) return

  errorMessage.value = ''
  successMessage.value = ''
  isUpdating.value = true

  try {
    const payload = {
      user_id: editForm.user_id.trim() || undefined,
      status: editForm.status || undefined,
      total_cents: Number(editForm.total_cents),
    }

    const res = await editOrder({
      path: { id: editingOrderId.value },
      body: payload,
      headers: authHeaders(),
    })

    if (res.error) {
      errorMessage.value = extractError(res.error, 'Failure while updating order.')
      return
    }

    orders.value = orders.value.map((o) =>
      o.id === editingOrderId.value
        ? {
            ...o,
            user_id: payload.user_id ?? o.user_id,
            status: payload.status ?? o.status,
            total_cents: payload.total_cents,
          }
        : o,
    )

    successMessage.value = `Order ${editingOrderId.value} updated successfully.`
    activeTab.value = 'search'
  } catch (err) {
    errorMessage.value = extractError(err, 'Failure while updating order.')
  } finally {
    isUpdating.value = false
  }
}

const confirm = useConfirm()
const deletingId = ref<string | null>(null)

function confirmDeleteOrder(order: OrderRow) {
  confirm.require({
    message: `Delete order ${order.id}?`,
    header: 'Confirm deletion',
    icon: 'pi pi-exclamation-triangle',
    rejectLabel: 'Cancel',
    acceptLabel: 'Delete',
    acceptClass: 'p-button-danger',
    accept: () => handleDeleteOrder(order.id),
  })
}

async function handleDeleteOrder(orderId: string) {
  errorMessage.value = ''
  successMessage.value = ''
  deletingId.value = orderId

  try {
    const res = await deleteOrder({
      path: { id: orderId },
      headers: authHeaders(),
    })

    if (res.error) {
      errorMessage.value = extractError(res.error, 'Failure while deleting order.')
      return
    }

    orders.value = orders.value.filter((o) => o.id !== orderId)
    if (editingOrderId.value === orderId) {
      cancelEdit()
    }
    successMessage.value = `Order ${orderId} deleted successfully.`
  } catch (err) {
    errorMessage.value = extractError(err, 'Failure while deleting order.')
  } finally {
    deletingId.value = null
  }
}
</script>

<template>
  <main class="max-w-6xl mx-auto px-4 py-8 space-y-6">
    <header class="flex flex-col gap-1">
      <h2 class="text-2xl font-semibold">Order Management</h2>
      <p class="text-sm text-muted-color">
        Search orders by user or ID, create new orders, edit status or total, or delete
      </p>
    </header>

    <Message v-if="successMessage" severity="success" :closable="false">
      {{ successMessage }}
    </Message>

    <Message v-if="errorMessage" severity="error" :closable="false">
      {{ errorMessage }}
    </Message>

    <Tabs v-model:value="activeTab">
      <TabList>
        <Tab value="search">Search & Manage</Tab>
        <Tab value="create">Create Order</Tab>
        <Tab value="edit" :disabled="!editingOrderId">Edit Order</Tab>
      </TabList>

      <TabPanels>
        <TabPanel value="search">
          <div class="space-y-6 pt-4">
            <form class="flex flex-col sm:flex-row gap-3" @submit.prevent="searchOrders">
              <Select
                v-model="searchMode"
                :options="[
                  { label: 'By User ID', value: 'user' },
                  { label: 'By Order ID', value: 'order' },
                ]"
                optionLabel="label"
                optionValue="value"
                class="sm:w-44"
                :disabled="isSubmitting"
              />

              <IconField class="flex-1" iconPosition="left">
                <InputIcon class="pi pi-search" />
                <InputText
                  v-model="searchQuery"
                  :placeholder="searchMode === 'user' ? 'Enter user_id...' : 'Enter order id...'"
                  fluid
                  :disabled="isSubmitting"
                />
              </IconField>

              <div class="flex gap-2">
                <Button type="submit" label="Search" icon="pi pi-search" :loading="isSubmitting" />
                <Button
                  type="button"
                  label="Clear"
                  severity="secondary"
                  outlined
                  :disabled="isSubmitting || (!searchQuery && !orders.length)"
                  @click="clearSearch"
                />
              </div>
            </form>

            <DataTable
              :value="orders"
              :loading="isSubmitting"
              dataKey="id"
              stripedRows
              scrollable
              scrollHeight="440px"
              tableStyle="min-width: 56rem"
            >
              <Column field="id" header="Order ID" />
              <Column field="user_id" header="User ID" />
              <Column header="Status">
                <template #body="{ data }">
                  <Tag :value="data.status" :severity="statusSeverity(data.status)" />
                </template>
              </Column>
              <Column header="Total">
                <template #body="{ data }">
                  {{ formatMoneyFromCents(data.total_cents) }}
                </template>
              </Column>
              <Column header="Items">
                <template #body="{ data }">
                  {{ data.items?.length ?? 0 }}
                </template>
              </Column>
              <Column header="Created At">
                <template #body="{ data }">
                  {{ formatDate(data.created_at) }}
                </template>
              </Column>

              <Column header="Actions" style="min-width: 18rem">
                <template #body="{ data }">
                  <div class="flex gap-2">
                    <Button
                      type="button"
                      label="Items"
                      icon="pi pi-list"
                      size="small"
                      severity="info"
                      outlined
                      @click="openDetails(data)"
                    />
                    <Button
                      type="button"
                      label="Edit"
                      icon="pi pi-pencil"
                      size="small"
                      severity="secondary"
                      outlined
                      @click="openEditTab(data)"
                    />
                    <Button
                      type="button"
                      label="Delete"
                      icon="pi pi-trash"
                      size="small"
                      severity="danger"
                      :loading="deletingId === data.id"
                      :disabled="deletingId !== null && deletingId !== data.id"
                      @click="confirmDeleteOrder(data)"
                    />
                  </div>
                </template>
              </Column>

              <template #empty>
                <div class="py-6 text-center text-sm text-muted-color">
                  {{
                    hasSearched
                      ? 'No orders found for this query.'
                      : 'Select a search mode, enter an ID, and press Search.'
                  }}
                </div>
              </template>
            </DataTable>
          </div>
        </TabPanel>

        <TabPanel value="create">
          <form class="space-y-6 pt-4 max-w-4xl" @submit.prevent="handleCreateOrder">
            <div class="grid grid-cols-1 sm:grid-cols-3 gap-4">
              <div class="flex flex-col gap-1.5">
                <label for="create-user-id" class="text-sm font-medium">User ID</label>
                <InputText
                  id="create-user-id"
                  v-model="createForm.user_id"
                  fluid
                  :disabled="isCreating"
                />
              </div>

              <div class="flex flex-col gap-1.5">
                <label for="create-status" class="text-sm font-medium">Status</label>
                <Select
                  id="create-status"
                  v-model="createForm.status"
                  :options="ORDER_STATUSES"
                  fluid
                  :disabled="isCreating"
                />
              </div>

              <div class="flex flex-col gap-1.5">
                <label for="create-total" class="text-sm font-medium">
                  Total (cents) - {{ formatMoneyFromCents(effectiveCreateTotalCents) }}
                </label>
                <InputNumber
                  id="create-total"
                  :modelValue="effectiveCreateTotalCents"
                  :min="0"
                  :disabled="isCreating || createForm.autoTotal"
                  fluid
                  @update:modelValue="(val) => (createForm.total_cents = val ?? 0)"
                />
                <label class="flex items-center gap-2 text-xs text-muted-color cursor-pointer">
                  <input v-model="createForm.autoTotal" type="checkbox" :disabled="isCreating" />
                  Calculate automatically from items
                </label>
              </div>
            </div>

            <div class="space-y-3">
              <div class="flex items-center justify-between">
                <h3 class="text-base font-medium">Order Items</h3>
                <Button
                  type="button"
                  label="Add Item"
                  icon="pi pi-plus"
                  size="small"
                  outlined
                  :disabled="isCreating"
                  @click="addItemRow"
                />
              </div>

              <div
                v-for="(item, idx) in createForm.items"
                :key="idx"
                class="grid grid-cols-1 sm:grid-cols-12 gap-3 p-3 border rounded-lg"
              >
                <div class="sm:col-span-2 flex flex-col gap-1">
                  <label class="text-xs font-medium">Product ID</label>
                  <InputText v-model="item.product_id" fluid :disabled="isCreating" />
                </div>
                <div class="sm:col-span-3 flex flex-col gap-1">
                  <label class="text-xs font-medium">Product Name</label>
                  <InputText v-model="item.product_name" fluid :disabled="isCreating" />
                </div>
                <div class="sm:col-span-2 flex flex-col gap-1">
                  <label class="text-xs font-medium">SKU</label>
                  <InputText v-model="item.sku" fluid :disabled="isCreating" />
                </div>
                <div class="sm:col-span-1 flex flex-col gap-1">
                  <label class="text-xs font-medium">Qty</label>
                  <InputNumber v-model="item.quantity" :min="1" fluid :disabled="isCreating" />
                </div>
                <div class="sm:col-span-3 flex flex-col gap-1">
                  <label class="text-xs font-medium">Unit Price (cents)</label>
                  <InputNumber
                    v-model="item.unit_price_cents"
                    :min="0"
                    fluid
                    :disabled="isCreating"
                  />
                </div>
                <div class="sm:col-span-1 flex items-end justify-end">
                  <Button
                    type="button"
                    icon="pi pi-trash"
                    severity="danger"
                    text
                    :disabled="isCreating || createForm.items.length === 1"
                    @click="removeItemRow(idx)"
                  />
                </div>
              </div>
            </div>

            <div class="flex gap-2 pt-2">
              <Button type="submit" label="Submit Order" icon="pi pi-check" :loading="isCreating" />
              <Button
                type="button"
                label="Reset"
                severity="secondary"
                outlined
                :disabled="isCreating"
                @click="resetCreateForm"
              />
            </div>
          </form>
        </TabPanel>

        <TabPanel value="edit">
          <form class="space-y-4 pt-4 max-w-xl" @submit.prevent="handleUpdateOrder">
            <div class="flex flex-col gap-1.5">
              <label class="text-sm font-medium">Order ID</label>
              <InputText :modelValue="editingOrderId ?? ''" disabled fluid />
            </div>

            <div class="flex flex-col gap-1.5">
              <label for="edit-user-id" class="text-sm font-medium">User ID</label>
              <InputText
                id="edit-user-id"
                v-model="editForm.user_id"
                fluid
                :disabled="isUpdating"
              />
            </div>

            <div class="flex flex-col gap-1.5">
              <label for="edit-status" class="text-sm font-medium">Status</label>
              <Select
                id="edit-status"
                v-model="editForm.status"
                :options="ORDER_STATUSES"
                fluid
                :disabled="isUpdating"
              />
            </div>

            <div class="flex flex-col gap-1.5">
              <label for="edit-total" class="text-sm font-medium">
                Total (cents) - {{ formatMoneyFromCents(editForm.total_cents) }}
              </label>
              <InputNumber
                id="edit-total"
                v-model="editForm.total_cents"
                :min="0"
                fluid
                :disabled="isUpdating"
              />
            </div>

            <div class="flex gap-2 pt-2">
              <Button type="submit" label="Save changes" icon="pi pi-check" :loading="isUpdating" />
              <Button
                type="button"
                label="Cancel"
                severity="secondary"
                outlined
                :disabled="isUpdating"
                @click="cancelEdit"
              />
            </div>
          </form>
        </TabPanel>
      </TabPanels>
    </Tabs>

    <Dialog
      v-model:visible="detailsVisible"
      modal
      :header="selectedOrder ? `Order ${selectedOrder.id} Items` : 'Order Items'"
      class="w-full max-w-3xl"
    >
      <DataTable :value="selectedOrder?.items ?? []" stripedRows>
        <Column field="product_id" header="Product ID" />
        <Column field="product_name" header="Product Name" />
        <Column field="sku" header="SKU" />
        <Column field="quantity" header="Qty" />
        <Column header="Unit Price">
          <template #body="{ data }">
            {{ formatMoneyFromCents(data.unit_price_cents) }}
          </template>
        </Column>
      </DataTable>
    </Dialog>

    <ConfirmDialog />
  </main>
</template>
