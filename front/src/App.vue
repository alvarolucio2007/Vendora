<script setup lang="ts">
import ConfirmDialog from 'primevue/confirmdialog'
import { RouterLink, RouterView } from 'vue-router'
</script>

<template>
  <div class="min-h-screen bg-slate-50">
    <header class="bg-white border-b border-slate-200">
      <div class="max-w-5xl mx-auto px-4 h-14 flex items-center justify-between">
        <RouterLink to="/" class="font-bold text-lg">Vendora</RouterLink>
        <nav class="flex gap-4 text-sm">
          <RouterLink
            to="/"
            class="hover:text-indigo-600"
            active-class="text-indigo-600 font-medium"
          >
            Catalogue
          </RouterLink>
          <RouterLink
            to="/users"
            class="hover:text-indigo-600"
            active-class="text-indigo-600 font-medium"
          >
            Users
          </RouterLink>
          <RouterLink
            to="/orders"
            class="hover:text-indigo-600"
            active-class="text-indigo-600 font-medium"
          >
            Orders
          </RouterLink>
          <RouterLink
            to="/login"
            class="hover:text-indigo-600"
            active-class="text-indigo-600 font-medium"
          >
            Login
          </RouterLink>
          <RouterLink
            to="/register"
            class="hover:text-indigo-600"
            active-class="text-indigo-600 font-medium"
          >
            Register
          </RouterLink>
        </nav>
      </div>
    </header>

    <RouterView />
    <ConfirmDialog />
  </div>
</template>

<style scoped></style>
