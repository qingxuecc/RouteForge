<script setup lang="ts">
import { reactive, ref } from 'vue'
import { NAlert, NButton, NForm, NFormItem, NInput } from 'naive-ui'
import { useRouter } from 'vue-router'
import AuthFrame from '../layouts/AuthFrame.vue'
import { useAuthStore } from '../stores/auth'

const auth = useAuthStore()
const router = useRouter()
const form = reactive({ username: '', password: '' })
const submitting = ref(false)
const error = ref('')

async function submit(): Promise<void> {
  submitting.value = true
  error.value = ''
  try {
    await auth.login(form.username, form.password)
    form.password = ''
    await router.replace('/dashboard')
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : '登录失败'
  } finally { submitting.value = false }
}
</script>

<template>
  <AuthFrame eyebrow="管理会话" title="登录 RouteForge" description="使用本机管理员账户进入网络控制台。高风险变更仍需要 ChangeSet 确认。">
    <NAlert v-if="error" type="error" :title="error" />
    <NForm class="auth-form" @submit.prevent="submit">
      <NFormItem label="用户名"><NInput v-model:value="form.username" autocomplete="username" /></NFormItem>
      <NFormItem label="密码"><NInput v-model:value="form.password" type="password" show-password-on="click" autocomplete="current-password" /></NFormItem>
      <NButton attr-type="submit" type="primary" block :loading="submitting">登录</NButton>
    </NForm>
  </AuthFrame>
</template>
