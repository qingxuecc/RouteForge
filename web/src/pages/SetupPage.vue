<script setup lang="ts">
import { reactive, ref } from 'vue'
import { NAlert, NButton, NForm, NFormItem, NInput } from 'naive-ui'
import { useRouter } from 'vue-router'
import AuthFrame from '../layouts/AuthFrame.vue'
import { useAuthStore } from '../stores/auth'

const auth = useAuthStore()
const router = useRouter()
const form = reactive({ username: '', password: '', confirmation: '' })
const submitting = ref(false)
const error = ref('')

async function submit(): Promise<void> {
  error.value = ''
  if (form.password !== form.confirmation) { error.value = '两次输入的密码不一致。'; return }
  submitting.value = true
  try {
    await auth.setup(form.username, form.password)
    await router.replace('/dashboard')
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : '管理员初始化失败'
  } finally { submitting.value = false }
}
</script>

<template>
  <AuthFrame eyebrow="首次启动" title="创建管理员账户" description="设置 RouteForge 唯一管理员。密码只以 Argon2id 摘要保存在本地数据库。">
    <NAlert v-if="!auth.setupAllowed" type="warning" title="当前来源不受信任">请从配置的可信管理网段访问初始化页面。</NAlert>
    <NAlert v-if="error" type="error" :title="error" />
    <NForm class="auth-form" @submit.prevent="submit">
      <NFormItem label="管理员用户名"><NInput v-model:value="form.username" autocomplete="username" minlength="3" maxlength="32" /></NFormItem>
      <NFormItem label="密码"><NInput v-model:value="form.password" type="password" show-password-on="click" autocomplete="new-password" minlength="12" maxlength="128" /></NFormItem>
      <NFormItem label="确认密码"><NInput v-model:value="form.confirmation" type="password" show-password-on="click" autocomplete="new-password" minlength="12" maxlength="128" /></NFormItem>
      <NButton attr-type="submit" type="primary" block :loading="submitting" :disabled="!auth.setupAllowed">创建账户并登录</NButton>
    </NForm>
  </AuthFrame>
</template>
