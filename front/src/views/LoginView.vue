<script setup lang="ts">
import { setAuthToken } from '@/auth/token'
import { login } from '@/client'
import { ref } from 'vue'
import { useRouter } from 'vue-router'

const router = useRouter()
const email = ref('')
const password = ref('')
const errorMessage = ref('')
const isSubmitting = ref(false)

async function handleLogin() {
  errorMessage.value = ''
  isSubmitting.value = true

  try {
    const res = await login({
      body: {
        email: email.value,
        password: password.value,
      },
    })

    if (res.error) {
      const err = res.error as { error?: string; message?: string; detail?: string }
      errorMessage.value = err.error ?? err.message ?? err.detail ?? 'Failure while logging in.'
      return
    }
    const payload = res.data as
      { token?: string; access_token?: string; expires_in?: number } | undefined
    const token = payload?.token ?? payload?.access_token

    if (!token) {
      errorMessage.value = 'Login succeeded, but no token was returned.'
      return
    }

    setAuthToken(token, payload?.expires_in ?? 3600)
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
      <h1 class="text-2xl font-bold text-center text-gray-800 mb-6">Welcome Back to Vendora!</h1>

      <form @submit.prevent="handleLogin" class="flex flex-col gap-5">
        <div>
          <label for="email" class="block text-sm font-medium text-gray-700 mb-1">Email</label>
          <input
            id="email"
            v-model="email"
            type="email"
            required
            placeholder="you@example.com"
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
            class="w-full p-2.5 rounded-lg border border-gray-300 bg-gray-50 text-gray-900 focus:outline-none focus:ring-2 focus:ring-blue-500 focus:border-transparent transition-all"
          />
        </div>

        <div v-if="errorMessage" class="bg-red-50 text-red-500 text-sm p-3 rounded-lg text-center">
          {{ errorMessage }}
        </div>

        <button
          type="submit"
          :disabled="isSubmitting"
          class="w-full bg-blue-600 hover:bg-blue-700 disabled:opacity-50 disabled:cursor-not-allowed text-white font-semibold py-2.5 px-4 rounded-lg mt-2 transition-colors duration-200"
        >
          {{ isSubmitting ? 'Signing in...' : 'Sign In' }}
        </button>
      </form>

      <div class="mt-6 text-center text-sm text-gray-600">
        Don't have an account?
        <RouterLink
          to="/register"
          class="text-blue-600 hover:text-blue-800 font-semibold hover:underline transition-all"
        >
          Sign up
        </RouterLink>
      </div>
    </div>
  </div>
</template>
