<script setup>
import { ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { login } from '../auth'

const route = useRoute()
const router = useRouter()
const username = ref('admin')
const password = ref('')
const showPassword = ref(false)
const busy = ref(false)
const error = ref('')

async function submit() {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    await login(username.value.trim(), password.value)
    const redirect = typeof route.query.redirect === 'string' && route.query.redirect.startsWith('/')
      ? route.query.redirect
      : '/'
    await router.replace(redirect)
  } catch (e) {
    error.value = e.message || 'Sign in failed.'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="login-shell">
    <header class="company-bar login-company-bar">
      <span class="company-mark">FB</span>
      <span class="app-name">FOSSBoooks</span>
      <span class="app-tag">Desktop</span>
      <span class="divider">|</span>
      <span class="company-name">Sample Company, Inc.</span>
      <span class="spacer"></span>
      <span class="company-meta">Sign In</span>
    </header>

    <div class="login-backdrop">
      <form class="qbd-window login-card" @submit.prevent="submit">
        <div class="window-titlebar">
          <span>Sign In to FOSSBoooks</span>
          <span class="spacer"></span>
        </div>

        <div class="login-body">
          <div class="login-brand">
            <span class="login-brand-mark">QB</span>
            <div>
              <strong>Sample Company, Inc.</strong>
              <small>FOSSBoooks Desktop · Accounting</small>
            </div>
          </div>

          <p v-if="error" class="error-bar">{{ error }}</p>

          <div class="field-grid login-fields">
            <div class="field full">
              <label class="required" for="login-user">User Name:</label>
              <div class="control"><input id="login-user" v-model="username" type="text" autocomplete="username" autofocus required /></div>
            </div>
            <div class="field full">
              <label class="required" for="login-password">Password:</label>
              <div class="control"><input id="login-password" v-model="password" :type="showPassword ? 'text' : 'password'" autocomplete="current-password" required /></div>
            </div>
            <div class="field full check">
              <label for="login-show"><input id="login-show" v-model="showPassword" type="checkbox" /> Show password</label>
            </div>
          </div>

          <div class="login-actions">
            <button class="btn primary" type="submit" :disabled="busy || !username || !password">Sign In</button>
            <button class="btn" type="reset" :disabled="busy" @click="password = ''; error = ''">Clear</button>
          </div>

          <div class="login-hint">
            <strong>Demo sign-in:</strong> <code>admin</code> / <code>admin123</code>.
            Change your password under Company → Preferences → Change Password.
          </div>
        </div>
      </form>
    </div>

    <footer class="status-bar">
      <span>Sign In</span><span>Ready</span>
      <span class="status-spacer"></span>
      <span>FOSSBoooks Desktop</span>
    </footer>
  </div>
</template>
