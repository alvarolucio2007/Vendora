<script setup lang="ts">
import { ref } from 'vue'
import ConfirmDialog from 'primevue/confirmdialog'
import Button from 'primevue/button'
import Column from 'primevue/column'
import DataTable from 'primevue/datatable'
import IconField from 'primevue/iconfield'
import InputIcon from 'primevue/inputicon'
import InputText from 'primevue/inputtext'
import Message from 'primevue/message'
import { deleteUser, getUserEmailEmail } from '@/client'
import { getAuthToken } from '@/auth/token'
import { useConfirm } from 'primevue/useconfirm'

interface UserRow {
  id?: string | number
  name?: string
  email: string
  cpf: string
}

const email = ref('')
const users = ref<UserRow[]>([])
const errorMessage = ref('')
const hasSearched = ref(false)
const isSubmitting = ref(false)

function normalizeUsers(data: unknown): UserRow[] {
  if (!data) return []
  if (Array.isArray(data)) return data as UserRow[]
  return [data as UserRow]
}

async function searchUserByEmail() {
  const trimmedEmail = email.value.trim()
  errorMessage.value = ''

  if (!trimmedEmail) {
    users.value = []
    hasSearched.value = false
    errorMessage.value = 'Informe um e-mail para buscar.'
    return
  }

  isSubmitting.value = true
  hasSearched.value = true

  const token = getAuthToken()
  try {
    const res = await getUserEmailEmail({
      path: { email: trimmedEmail },
      headers: token ? { Authorization: `Bearer ${token}` } : undefined,
    })

    if (res.error) {
      const err = res.error as { error?: string; message?: string; detail?: string }
      users.value = []
      errorMessage.value =
        err.error ?? err.message ?? err.detail ?? 'Failure while searching users by Email'
      return
    }

    users.value = normalizeUsers(res.data)
  } catch (err) {
    users.value = []
    errorMessage.value =
      err instanceof Error ? err.message : 'Failure while searching users by email'
  } finally {
    isSubmitting.value = false
  }
}

function clearSearch() {
  email.value = ''
  users.value = []
  errorMessage.value = ''
  hasSearched.value = false
}
const confirm = useConfirm()
const deletingId = ref<string | number | null>(null)
function confirmDeleteUser(user: { id: string; name?: string; email: string }) {
  confirm.require({
    message: `Excluir o usuário ${user.email}?`,
    header: 'Confirmar exclusão',
    icon: 'pi pi-exclamation-triangle',
    rejectLabel: 'Cancelar',
    acceptLabel: 'Excluir',
    acceptClass: 'p-button-danger',
    accept: () => handleDeleteUser(user.id),
  })
}
async function handleDeleteUser(userId: string) {
  errorMessage.value = ''
  deletingId.value = userId

  try {
    const token = getAuthToken()
    const res = await deleteUser({
      path: { id: deletingId.value },
      headers: token ? { Authorization: `Bearer ${token}` } : undefined,
    })

    if (res.error) {
      const err = res.error as { error?: string; message?: string; detail?: string }
      errorMessage.value = err.error ?? err.message ?? err.detail ?? 'Failure while deleting user.'
      return
    }
    users.value = users.value.filter((u) => u.id !== userId)
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : 'Failure while deleting user.'
  } finally {
    deletingId.value = null
  }
}
</script>

<template>
  <main class="max-w-5xl mx-auto px-4 py-8 space-y-6">
    <header class="flex flex-col gap-1">
      <h2 class="text-2xl font-semibold">User Management</h2>
      <p class="text-sm text-muted-color">Search for a user by email address</p>
    </header>

    <form class="flex flex-col sm:flex-row gap-3" @submit.prevent="searchUserByEmail">
      <IconField class="flex-1" iconPosition="left">
        <InputIcon class="pi pi-envelope" />
        <InputText
          v-model="email"
          type="email"
          placeholder="user@company.com"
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
          :disabled="isSubmitting || (!email && !users.length)"
          @click="clearSearch"
        />
      </div>
    </form>

    <Message v-if="errorMessage" severity="error" :closable="false">
      {{ errorMessage }}
    </Message>

    <DataTable
      :value="users"
      :loading="isSubmitting"
      dataKey="id"
      stripedRows
      scrollable
      scrollHeight="420px"
      tableStyle="min-width: 40rem"
    >
      <Column field="name" header="Name" />
      <Column field="email" header="Email" />
      <Column field="cpf" header="CPF" />

      <Column header="Actions" style="min-width: 8rem">
        <template #body="{ data }">
          <Button
            type="button"
            label="Delete"
            icon="pi pi-trash"
            size="small"
            severity="danger"
            :loading="deletingId === data.id"
            :disabled="deletingId !== null && deletingId !== data.id"
            @click="confirmDeleteUser(data)"
          />
        </template>
      </Column>

      <template #empty>
        <div class="py-6 text-center text-sm text-muted-color">
          {{ hasSearched ? 'No user found with this email.' : 'Type an email and press search.' }}
        </div>
      </template>
    </DataTable>

    <ConfirmDialog />
  </main>
</template>
