<script setup lang="ts">
import { reactive, ref } from 'vue'
import ConfirmDialog from 'primevue/confirmdialog'
import Button from 'primevue/button'
import Column from 'primevue/column'
import DataTable from 'primevue/datatable'
import IconField from 'primevue/iconfield'
import InputIcon from 'primevue/inputicon'
import InputText from 'primevue/inputtext'
import Message from 'primevue/message'
import Tab from 'primevue/tab'
import TabList from 'primevue/tablist'
import TabPanel from 'primevue/tabpanel'
import TabPanels from 'primevue/tabpanels'
import Tabs from 'primevue/tabs'
import { useConfirm } from 'primevue/useconfirm'
import { deleteUser, editUser, getUserEmailEmail } from '@/client'
import { getAuthToken } from '@/auth/token'

interface UserRow {
  id?: string
  name?: string
  email: string
  cpf: string
}

const activeTab = ref<'search' | 'edit'>('search')

const email = ref('')
const users = ref<UserRow[]>([])
const errorMessage = ref('')
const successMessage = ref('')
const hasSearched = ref(false)
const isSubmitting = ref(false)

// Estado do formulário de edição
const editingUserId = ref<string | null>(null)
const isUpdating = ref(false)
const editForm = reactive({
  name: '',
  email: '',
  cpf: '',
})

function normalizeUsers(data: unknown): UserRow[] {
  if (!data) return []
  if (Array.isArray(data)) return data as UserRow[]
  return [data as UserRow]
}

async function searchUserByEmail() {
  const trimmedEmail = email.value.trim()
  errorMessage.value = ''
  successMessage.value = ''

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
  successMessage.value = ''
  hasSearched.value = false
}

function openEditTab(user: UserRow) {
  errorMessage.value = ''
  successMessage.value = ''
  editingUserId.value = user.id ?? null
  editForm.name = user.name ?? ''
  editForm.email = user.email
  editForm.cpf = user.cpf
  activeTab.value = 'edit'
}

function cancelEdit() {
  editingUserId.value = null
  editForm.name = ''
  editForm.email = ''
  editForm.cpf = ''
  activeTab.value = 'search'
}

async function handleUpdateUser() {
  errorMessage.value = ''
  successMessage.value = ''

  const trimmedEmail = editForm.email.trim()
  const trimmedCpf = editForm.cpf.trim()
  const trimmedName = editForm.name.trim()

  if (!trimmedEmail) {
    errorMessage.value = 'Informe um e-mail válido.'
    return
  }

  isUpdating.value = true
  try {
    const token = getAuthToken()

    // Substitua pelo endpoint/assinatura gerado no seu @/client (ex: patchUser / putUser)
    const res = await editUser({
      path: { id: editingUserId.value ?? '' },
      body: {
        name: trimmedName || undefined,
        email: trimmedEmail,
        cpf: trimmedCpf,
      },
      headers: token ? { Authorization: `Bearer ${token}` } : undefined,
    })

    if (res.error) {
      const err = res.error as { error?: string; message?: string; detail?: string }
      errorMessage.value = err.error ?? err.message ?? err.detail ?? 'Failure while updating user.'
      return
    }

    const updatedUser: UserRow = (res.data as unknown as UserRow) ?? {
      id: editingUserId.value ?? undefined,
      name: trimmedName,
      email: trimmedEmail,
      cpf: trimmedCpf,
    }

    users.value = users.value.map((u) =>
      u.id === editingUserId.value || u.email === editForm.email ? { ...u, ...updatedUser } : u,
    )
    email.value = updatedUser.email
    successMessage.value = 'User updated successfully'
    activeTab.value = 'search'
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : 'Failure while updating user.'
  } finally {
    isUpdating.value = false
  }
}

const confirm = useConfirm()
const deletingId = ref<string | null>(null)

function confirmDeleteUser(user: UserRow) {
  confirm.require({
    message: `Delete user ${user.email}?`,
    header: 'Confirm deletion',
    icon: 'pi pi-exclamation-triangle',
    rejectLabel: 'Cancel',
    acceptLabel: 'Delete',
    acceptClass: 'p-button-danger',
    accept: () => handleDeleteUser(user.id),
  })
}

async function handleDeleteUser(userId?: string) {
  if (userId === undefined || userId === null) return

  errorMessage.value = ''
  successMessage.value = ''
  deletingId.value = userId

  try {
    const token = getAuthToken()
    const res = await deleteUser({
      path: { id: userId },
      headers: token ? { Authorization: `Bearer ${token}` } : undefined,
    })

    if (res.error) {
      const err = res.error as { error?: string; message?: string; detail?: string }
      errorMessage.value = err.error ?? err.message ?? err.detail ?? 'Failure while deleting user.'
      return
    }

    users.value = users.value.filter((u) => u.id !== userId)
    if (editingUserId.value === userId) {
      cancelEdit()
    }
    successMessage.value = 'User deleted successfully'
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
      <p class="text-sm text-muted-color">Search, edit, or delete a user by email address</p>
    </header>

    <Message v-if="successMessage" severity="success" :closable="false">
      {{ successMessage }}
    </Message>

    <Message v-if="errorMessage" severity="error" :closable="false">
      {{ errorMessage }}
    </Message>

    <Tabs v-model:value="activeTab">
      <TabList>
        <Tab value="search">Search & Delete</Tab>
        <Tab value="edit" :disabled="editingUserId === null && !editForm.email">Edit User</Tab>
      </TabList>

      <TabPanels>
        <TabPanel value="search">
          <div class="space-y-6 pt-4">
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

              <Column header="Actions" style="min-width: 14rem">
                <template #body="{ data }">
                  <div class="flex gap-2">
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
                      @click="confirmDeleteUser(data)"
                    />
                  </div>
                </template>
              </Column>

              <template #empty>
                <div class="py-6 text-center text-sm text-muted-color">
                  {{
                    hasSearched
                      ? 'No user found with this email.'
                      : 'Type an email and press search.'
                  }}
                </div>
              </template>
            </DataTable>
          </div>
        </TabPanel>

        <TabPanel value="edit">
          <form class="space-y-4 pt-4 max-w-xl" @submit.prevent="handleUpdateUser">
            <div class="flex flex-col gap-1.5">
              <label for="edit-name" class="text-sm font-medium">Name</label>
              <InputText id="edit-name" v-model="editForm.name" fluid :disabled="isUpdating" />
            </div>

            <div class="flex flex-col gap-1.5">
              <label for="edit-email" class="text-sm font-medium">Email</label>
              <InputText
                id="edit-email"
                v-model="editForm.email"
                type="email"
                fluid
                :disabled="isUpdating"
              />
            </div>

            <div class="flex flex-col gap-1.5">
              <label for="edit-cpf" class="text-sm font-medium">CPF</label>
              <InputText id="edit-cpf" v-model="editForm.cpf" fluid :disabled="isUpdating" />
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

    <ConfirmDialog />
  </main>
</template>
