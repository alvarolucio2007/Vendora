<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import Button from 'primevue/button'
import Column from 'primevue/column'
import ConfirmDialog from 'primevue/confirmdialog'
import DataTable from 'primevue/datatable'
import Dialog from 'primevue/dialog'
import InputNumber from 'primevue/inputnumber'
import InputText from 'primevue/inputtext'
import Message from 'primevue/message'
import Textarea from 'primevue/textarea'
import { useConfirm } from 'primevue/useconfirm'
import { addProduct, deleteProduct, editProduct, listProducts, type Product } from '@/api/client'
import { getAuthToken } from '@/auth/token'

const confirm = useConfirm()

const products = ref<Product[]>([])
const loading = ref(false)
const canManageProducts = ref(true)
const errorMessage = ref('')
const successMessage = ref('')
const deletingId = ref<string | number | null>(null)

const editDialogVisible = ref(false)
const isSavingEdit = ref(false)
const editingProduct = ref<Product | null>(null)
const editForm = reactive({
  name: '',
  priceInDollars: 0,
  stock: 0,
  category: '',
  description: '',
  specsJson: '{}',
})

function authHeaders() {
  const token = getAuthToken()
  return token ? { Authorization: `Bearer ${token}` } : undefined
}

function extractError(resError: unknown, fallback: string): string {
  if (!resError || typeof resError !== 'object') return fallback
  const err = resError as { error?: string; message?: string; detail?: string }
  return err.error ?? err.message ?? err.detail ?? fallback
}

function parseSpecsJson(
  raw: string,
): { ok: true; value: Record<string, unknown> } | { ok: false; error: string } {
  const trimmed = raw.trim()
  if (!trimmed) return { ok: true, value: {} }
  try {
    const parsed: unknown = JSON.parse(trimmed)
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
      return { ok: false, error: 'Specs must be a JSON object (e.g. {"voltage":"110V"}).' }
    }
    return { ok: true, value: parsed as Record<string, unknown> }
  } catch {
    return { ok: false, error: 'Invalid JSON in specs.' }
  }
}

async function loadProducts() {
  loading.value = true
  errorMessage.value = ''
  try {
    const res = await listProducts({ query: { limit: 20, offset: 0 } })
    if (res.error) {
      errorMessage.value = extractError(res.error, 'Failure while loading products.')
      return
    }
    products.value = res.data ?? []
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : 'Failure while loading products.'
  } finally {
    loading.value = false
  }
}

function handleEdit(product: Product) {
  errorMessage.value = ''
  successMessage.value = ''
  editingProduct.value = product
  editForm.name = product.name
  editForm.priceInDollars = Number((product.price_in_cents / 100).toFixed(2))
  editForm.stock = product.stock
  editForm.category = product.category ?? ''
  editForm.description = product.description ?? ''
  editForm.specsJson = JSON.stringify(product.specs ?? {}, null, 2)
  editDialogVisible.value = true
}

async function saveEdit() {
  if (!editingProduct.value) return

  const trimmedName = editForm.name.trim()
  if (!trimmedName) {
    errorMessage.value = 'Insert the product name.'
    return
  }

  const parsedSpecs = parseSpecsJson(editForm.specsJson)
  if (!parsedSpecs.ok) {
    errorMessage.value = parsedSpecs.error
    return
  }

  isSavingEdit.value = true
  errorMessage.value = ''
  successMessage.value = ''

  const priceInCents = Math.round(editForm.priceInDollars * 100)

  try {
    const res = await editProduct({
      path: { id: editingProduct.value.id },
      body: {
        name: trimmedName,
        price_in_cents: priceInCents,
        stock: editForm.stock,
        category: editForm.category.trim(),
        description: editForm.description.trim(),
        specs: parsedSpecs.value,
        version: editingProduct.value.version,
      },
      headers: authHeaders(),
    })

    if (res.error) {
      errorMessage.value = extractError(res.error, 'Failure while updating product.')
      return
    }

    const updated: Product = (res.data as Product) ?? {
      ...editingProduct.value,
      name: trimmedName,
      price_in_cents: priceInCents,
      stock: editForm.stock,
      category: editForm.category.trim(),
      description: editForm.description.trim(),
      specs: parsedSpecs.value,
    }

    products.value = products.value.map((item) =>
      item.id === editingProduct.value?.id ? { ...item, ...updated } : item,
    )
    successMessage.value = 'Product Updated'
    editDialogVisible.value = false
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : 'Failure while updating product.'
  } finally {
    isSavingEdit.value = false
  }
}

function handleDelete(product: Product) {
  confirm.require({
    message: `Delete "${product.name}"?`,
    header: 'Confirm deletion',
    icon: 'pi pi-exclamation-triangle',
    rejectLabel: 'Cancel',
    acceptLabel: 'Delete',
    acceptClass: 'p-button-danger',
    accept: () => executeDelete(product),
  })
}

async function executeDelete(product: Product) {
  errorMessage.value = ''
  successMessage.value = ''
  deletingId.value = product.id

  try {
    const res = await deleteProduct({
      path: { id: product.id },
      headers: authHeaders(),
    })

    if (res.error) {
      errorMessage.value = extractError(res.error, 'Failure while deleting product.')
      return
    }

    products.value = products.value.filter((item) => item.id !== product.id)
    successMessage.value = 'Product Deleted.'
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : 'Failure while deleting product.'
  } finally {
    deletingId.value = null
  }
}

const createDialogVisible = ref(false)
const isCreating = ref(false)
const createForm = reactive({
  name: '',
  priceInDollars: 0,
  stock: 0,
  category: '',
  description: '',
  specsJson: '{}',
})

function openCreateDialog() {
  errorMessage.value = ''
  successMessage.value = ''
  createForm.name = ''
  createForm.priceInDollars = 0
  createForm.stock = 0
  createForm.category = ''
  createForm.description = ''
  createForm.specsJson = '{}'
  createDialogVisible.value = true
}

async function saveCreate() {
  const trimmedName = createForm.name.trim()
  if (!trimmedName) {
    errorMessage.value = 'Insert product name.'
    return
  }

  const parsedSpecs = parseSpecsJson(createForm.specsJson)
  if (!parsedSpecs.ok) {
    errorMessage.value = parsedSpecs.error
    return
  }

  isCreating.value = true
  errorMessage.value = ''
  successMessage.value = ''

  const priceInCents = Math.round(createForm.priceInDollars * 100)

  try {
    const res = await addProduct({
      body: {
        name: trimmedName,
        price_in_cents: priceInCents,
        stock: createForm.stock,
        description: createForm.description.trim(),
        category: createForm.category.trim(),
        specs: parsedSpecs.value,
      },
      headers: authHeaders(),
    })

    if (res.error) {
      errorMessage.value = extractError(res.error, 'Falha ao criar produto.')
      return
    }

    if (res.data) {
      products.value = [res.data as unknown as Product, ...products.value]
    } else {
      await loadProducts()
    }

    successMessage.value = 'Product created'
    createDialogVisible.value = false
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : 'Failure while creating product.'
  } finally {
    isCreating.value = false
  }
}

onMounted(loadProducts)
</script>

<template>
  <main class="max-w-5xl mx-auto px-4 py-8 space-y-4">
    <div class="flex items-center justify-between">
      <h2 class="text-2xl font-semibold">Catalogue</h2>
      <div class="flex gap-2">
        <Button
          v-if="canManageProducts"
          label="New product"
          icon="pi pi-plus"
          size="small"
          @click="openCreateDialog"
        />
        <Button
          :label="canManageProducts ? 'Admin: ON' : 'Admin: OFF'"
          size="small"
          severity="secondary"
          outlined
          @click="canManageProducts = !canManageProducts"
        />
      </div>
    </div>

    <Dialog
      v-model:visible="createDialogVisible"
      modal
      header="New Product"
      class="w-full max-w-md"
    >
      <form class="space-y-4" @submit.prevent="saveCreate">
        <div class="flex flex-col gap-1.5">
          <label for="create-prod-name" class="text-sm font-medium">Name</label>
          <InputText id="create-prod-name" v-model="createForm.name" fluid :disabled="isCreating" />
        </div>

        <div class="flex flex-col gap-1.5">
          <label for="create-prod-category" class="text-sm font-medium">Category</label>
          <InputText
            id="create-prod-category"
            v-model="createForm.category"
            fluid
            :disabled="isCreating"
          />
        </div>

        <div class="flex flex-col gap-1.5">
          <label for="create-prod-price" class="text-sm font-medium">Price ($)</label>
          <InputNumber
            id="create-prod-price"
            v-model="createForm.priceInDollars"
            mode="decimal"
            :min="0"
            :minFractionDigits="2"
            :maxFractionDigits="2"
            fluid
            :disabled="isCreating"
          />
        </div>

        <div class="flex flex-col gap-1.5">
          <label for="create-prod-stock" class="text-sm font-medium">Stock</label>
          <InputNumber
            id="create-prod-stock"
            v-model="createForm.stock"
            :min="0"
            fluid
            :disabled="isCreating"
          />
        </div>

        <div class="flex flex-col gap-1.5">
          <label for="create-prod-desc" class="text-sm font-medium">Description</label>
          <Textarea
            id="create-prod-desc"
            v-model="createForm.description"
            rows="2"
            fluid
            :disabled="isCreating"
          />
        </div>

        <div class="flex flex-col gap-1.5">
          <label for="create-prod-specs" class="text-sm font-medium">Specs (JSON)</label>
          <Textarea
            id="create-prod-specs"
            v-model="createForm.specsJson"
            rows="4"
            fluid
            :disabled="isCreating"
          />
        </div>

        <div class="flex justify-end gap-2 pt-2">
          <Button
            type="button"
            label="Cancel"
            severity="secondary"
            outlined
            :disabled="isCreating"
            @click="createDialogVisible = false"
          />
          <Button type="submit" label="Create" icon="pi pi-check" :loading="isCreating" />
        </div>
      </form>
    </Dialog>

    <Message v-if="successMessage" severity="success" :closable="false">
      {{ successMessage }}
    </Message>
    <Message v-if="errorMessage" severity="error" :closable="false">
      {{ errorMessage }}
    </Message>

    <DataTable :value="products" :loading="loading" dataKey="id" stripedRows>
      <Column field="name" header="Product" />
      <Column header="Price">
        <template #body="{ data }"> $ {{ (data.price_in_cents / 100).toFixed(2) }} </template>
      </Column>
      <Column field="stock" header="Stock" />
      <Column header="Actions">
        <template #body="{ data }">
          <div class="flex gap-2">
            <Button label="Add to cart" size="small" :disabled="data.stock <= 0" />
            <Button
              v-if="canManageProducts"
              icon="pi pi-pencil"
              label="Edit"
              severity="secondary"
              outlined
              size="small"
              aria-label="Edit product"
              @click="handleEdit(data)"
            />
            <Button
              v-if="canManageProducts"
              icon="pi pi-trash"
              label="Delete"
              severity="danger"
              outlined
              size="small"
              aria-label="Delete product"
              :loading="deletingId === data.id"
              :disabled="deletingId !== null && deletingId !== data.id"
              @click="handleDelete(data)"
            />
          </div>
        </template>
      </Column>
    </DataTable>

    <Dialog v-model:visible="editDialogVisible" modal header="Edit Product" class="w-full max-w-md">
      <form class="space-y-4" @submit.prevent="saveEdit">
        <div class="flex flex-col gap-1.5">
          <label for="prod-name" class="text-sm font-medium">Name</label>
          <InputText id="prod-name" v-model="editForm.name" fluid :disabled="isSavingEdit" />
        </div>

        <div class="flex flex-col gap-1.5">
          <label for="prod-category" class="text-sm font-medium">Category</label>
          <InputText
            id="prod-category"
            v-model="editForm.category"
            fluid
            :disabled="isSavingEdit"
          />
        </div>

        <div class="flex flex-col gap-1.5">
          <label for="prod-price" class="text-sm font-medium">Price ($)</label>
          <InputNumber
            id="prod-price"
            v-model="editForm.priceInDollars"
            mode="decimal"
            :min="0"
            :minFractionDigits="2"
            :maxFractionDigits="2"
            fluid
            :disabled="isSavingEdit"
          />
        </div>

        <div class="flex flex-col gap-1.5">
          <label for="prod-stock" class="text-sm font-medium">Stock</label>
          <InputNumber
            id="prod-stock"
            v-model="editForm.stock"
            :min="0"
            fluid
            :disabled="isSavingEdit"
          />
        </div>

        <div class="flex flex-col gap-1.5">
          <label for="prod-desc" class="text-sm font-medium">Description</label>
          <Textarea
            id="prod-desc"
            v-model="editForm.description"
            rows="2"
            fluid
            :disabled="isSavingEdit"
          />
        </div>

        <div class="flex flex-col gap-1.5">
          <label for="prod-specs" class="text-sm font-medium">Specs (JSON)</label>
          <Textarea
            id="prod-specs"
            v-model="editForm.specsJson"
            rows="4"
            fluid
            :disabled="isSavingEdit"
          />
        </div>

        <div class="flex justify-end gap-2 pt-2">
          <Button
            type="button"
            label="Cancel"
            severity="secondary"
            outlined
            :disabled="isSavingEdit"
            @click="editDialogVisible = false"
          />
          <Button type="submit" label="Save" icon="pi pi-check" :loading="isSavingEdit" />
        </div>
      </form>
    </Dialog>

    <ConfirmDialog />
  </main>
</template>
