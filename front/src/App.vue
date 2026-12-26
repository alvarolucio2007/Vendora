<script setup lang="ts"></script>

<template>
  <div class="min-h-screen bg-slate-50">
    <header class="bg-white border-b border-slate-200">
      <div class="max-w-5xl mx-auto px-4 h-14 flex items-center justify-between">
        <h1 class="font-bold text-lg">Vendora</h1>
        <nav class="flex gap-4 text-sm">
          <RouterLink to="/" class="hover:text-indigo-600">Catálogo</RouterLink>
          <RouterLink to="/login" class="hover:text-indigo-600">Entrar</RouterLink>
        </nav>
      </div>
    </header>
    <RouterView />
  </div>
</template>

<style scoped></style>
