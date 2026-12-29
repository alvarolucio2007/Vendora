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
import { useConfirm } from 'primevue/useconfirm'
import { deleteProduct, listProducts, editProduct, type Product } from '@/api/client'
import { getAuthToken } from '@/auth/token'

const confirm = useConfirm()

const products = ref<Product[]>([])
const loading = ref(false)
const canManageProducts = ref(true) // MVP: ajuste para o seu auth/role real
const errorMessage = ref('')
const successMessage = ref('')
const deletingId = ref<string | number | null>(null)

// Estado do modal de edição
const editDialogVisible = ref(false)
const isSavingEdit = ref(false)
const editingProduct = ref<Product | null>(null)
const editForm = reactive({
  name: '',
  priceInDollars: 0,
  stock: 0,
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

async function loadProducts() {
  loading.value = true
  errorMessage.value = ''
  try {
    const res = await listProducts({ query: { limit: 20, offset: 0 } })
    if (res.error) {
      errorMessage.value = extractError(res.error, 'Falha ao carregar produtos.')
      return
    }
    products.value = res.data ?? []
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : 'Falha ao carregar produtos.'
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
  editDialogVisible.value = true
}

async function saveEdit() {
  if (!editingProduct.value) return

  const trimmedName = editForm.name.trim()
  if (!trimmedName) {
    errorMessage.value = 'Informe o nome do produto.'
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
    message: `Excluir "${product.name}"?`,
    header: 'Confirmar exclusão',
    icon: 'pi pi-exclamation-triangle',
    rejectLabel: 'Cancelar',
    acceptLabel: 'Excluir',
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
      errorMessage.value = extractError(res.error, 'Falha ao excluir produto.')
      return
    }

    products.value = products.value.filter((item) => item.id !== product.id)
    successMessage.value = 'Produto excluído.'
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : 'Falha ao excluir produto.'
  } finally {
    deletingId.value = null
  }
}

onMounted(loadProducts)
</script>

<template>
  <main class="max-w-5xl mx-auto px-4 py-8 space-y-4">
    <div class="flex items-center justify-between">
      <h2 class="text-2xl font-semibold">Catalogue</h2>
      <Button
        :label="canManageProducts ? 'Admin: ON' : 'Admin: OFF'"
        size="small"
        severity="secondary"
        outlined
        @click="canManageProducts = !canManageProducts"
      />
    </div>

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
