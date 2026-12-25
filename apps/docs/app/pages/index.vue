<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// The product has no landing page, so the start page of each language leads straight to the first
// page of Getting started. The root address has a page of its own (server/routes/index.html.ts).
// This page replaces the landing page of the duxt layer (Nuxt's layer override). In the static
// export the redirect becomes a prerendered page with a meta refresh and a link, which needs no
// script.
const localeLink = useDuxtLink()

await navigateTo(localeLink('/getting-started/run-fintrack'), { redirectCode: 301 })
</script>

<template>
  <div />
</template>
