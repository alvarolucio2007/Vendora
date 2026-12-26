<script setup lang="ts">
import { onMounted, ref } from 'vue'
import DataTable from 'primevue/datatable'
import Column from 'primevue/column'
import Button from 'primevue/button'
import { listProducts, type Product } from '@/api/client'

const products = ref<Product[]>([])
const loading = ref(false)

async function loadProducts() {
  loading.value = true
  try {
    const res = await listProducts({ query: { limit: 20, offset: 0 } })
    products.value = res.data ?? []
  } finally {
    loading.value = false
  }
}

onMounted(loadProducts)
</script>

<template>
  <main class="max-w-5xl mx-auto px-4 py-8">
    <h2 class="text-2xl font-semibold mb-6">Catálogo</h2>
    <DataTable :value="products" :loading="loading" stripedRows>
      <Column field="name" header="Produto" />
      <Column header="Preço">
        <template #body="{ data }"> R$ {{ (data.price_in_cents / 100).toFixed(2) }} </template>
      </Column>
      <Column field="stock" header="Estoque" />
      <Column header="">
        <template #body="{ data }">
          <Button label="Adicionar" size="small" :disabled="data.stock <= 0" />
        </template>
      </Column>
    </DataTable>
  </main>
</template>
