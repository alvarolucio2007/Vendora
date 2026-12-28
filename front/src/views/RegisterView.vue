<script setup lang="ts">
import { registerUser } from '@/client'
import { ref } from 'vue'
import { useRouter } from 'vue-router'

const name = ref('')
const email = ref('')
const password = ref('')
const cpf = ref('')

const isSubmitting = ref(false)
const errorMessage = ref('')
const successMessage = ref('')
const router = useRouter()

function formatCpf(value: string) {
  const digits = value.replace(/\D/g, '').slice(0, 11)
  return digits
    .replace(/(\d{3})(\d)/, '$1.$2')
    .replace(/(\d{3})(\d)/, '$1.$2')
    .replace(/(\d{3})(\d{1,2})$/, '$1-$2')
}

function handleCPFInput(event: Event) {
  const target = event.target as HTMLInputElement
  cpf.value = formatCpf(target.value)
}

async function handleRegister() {
  errorMessage.value = ''
  successMessage.value = ''
  isSubmitting.value = true

  try {
    const res = await registerUser({
      body: {
        name: name.value,
        email: email.value,
        cpf: cpf.value.replace(/\D/g, ''), // envie só dígitos se a API esperar isso
        password: password.value,
      },
    })

    if (res.error) {
      const err = res.error as { error?: string; message?: string; detail?: string }
      errorMessage.value = err.error ?? err.message ?? err.detail ?? 'Failure while signing up.'
      return
    }

    successMessage.value = 'Account created!'
    await router.push('/')
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : 'Failure while logging in'
  } finally {
    isSubmitting.value = false
  }
}
</script>

<template>
  <div class="min-h-screen flex items-center justify-center bg-gray-100 p-4">
    <div class="w-full max-w-md bg-white p-8 rounded-xl shadow-lg">
      <h1 class="text-2xl font-bold text-center text-gray-800 mb-6">Registration</h1>

      <form @submit.prevent="handleRegister" class="flex flex-col gap-5">
        <div>
          <label for="name" class="block text-sm font-medium text-gray-700 mb-1">Name</label>
          <input
            id="name"
            v-model="name"
            type="text"
            required
            placeholder="John Doe"
            class="w-full p-2.5 rounded-lg border border-gray-300 bg-gray-50 text-gray-900 focus:outline-none focus:ring-2 focus:ring-blue-500 focus:border-transparent transition-all"
          />
        </div>

        <div>
          <label for="email" class="block text-sm font-medium text-gray-700 mb-1">Email</label>
          <input
            id="email"
            v-model="email"
            type="email"
            required
            placeholder="johndoe@example.com"
            class="w-full p-2.5 rounded-lg border border-gray-300 bg-gray-50 text-gray-900 focus:outline-none focus:ring-2 focus:ring-blue-500 focus:border-transparent transition-all"
          />
        </div>

        <div>
          <label for="cpf" class="block text-sm font-medium text-gray-700 mb-1">CPF</label>
          <input
            id="cpf"
            type="text"
            :value="cpf"
            @input="handleCPFInput"
            required
            placeholder="000.000.000-00"
            maxlength="14"
            class="w-full p-2.5 rounded-lg border border-gray-300 bg-gray-50 text-gray-900 focus:outline-none focus:ring-2 focus:ring-blue-500 focus:border-transparent transition-all"
          />
        </div>

        <div>
          <label for="password" class="block text-sm font-medium text-gray-700 mb-1">
            Password
          </label>
          <input
            id="password"
            v-model="password"
            type="password"
            required
            placeholder="••••••••"
            minlength="8"
            class="w-full p-2.5 rounded-lg border border-gray-300 bg-gray-50 text-gray-900 focus:outline-none focus:ring-2 focus:ring-blue-500 focus:border-transparent transition-all"
          />
        </div>

        <div v-if="errorMessage" class="bg-red-50 text-red-500 text-sm p-3 rounded-lg text-center">
          {{ errorMessage }}
        </div>

        <div
          v-if="successMessage"
          class="bg-green-50 text-green-500 text-sm p-3 rounded-lg text-center"
        >
          {{ successMessage }}
        </div>

        <button
          type="submit"
          :disabled="isSubmitting"
          class="w-full bg-blue-600 hover:bg-blue-700 disabled:opacity-50 text-white font-semibold py-2.5 px-4 rounded-lg mt-2 transition-colors duration-200"
        >
          {{ isSubmitting ? 'Creating Account...' : 'Create Account' }}
        </button>
      </form>

      <div class="mt-6 text-center text-sm text-gray-600">
        Already have an account?
        <RouterLink
          to="/login"
          class="text-blue-600 hover:text-blue-800 font-semibold hover:underline transition-all"
        >
          Log in
        </RouterLink>
      </div>
    </div>
  </div>
</template>
