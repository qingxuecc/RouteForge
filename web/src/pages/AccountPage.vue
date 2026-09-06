<script setup lang="ts">
import { reactive, ref } from 'vue'
import { NAlert, NButton, NCard, NForm, NFormItem, NInput } from 'naive-ui'
import { useRouter } from 'vue-router'
import { api } from '../api'
import { useAuthStore } from '../stores/auth'

const auth = useAuthStore()
const router = useRouter()
const form = reactive({ currentPassword: '', newPassword: '', confirmation: '' })
const submitting = ref(false)
const message = ref('')
const failed = ref(false)

async function submit(): Promise<void> {
  message.value = ''
  failed.value = false
  if (form.newPassword !== form.confirmation) { failed.value = true; message.value = '两次输入的新密码不一致。'; return }
  submitting.value = true
  try {
    await api.changePassword(form.currentPassword, form.newPassword)
    auth.markExpired()
    await router.replace('/login')
  } catch (cause) {
    failed.value = true
    message.value = cause instanceof Error ? cause.message : '密码修改失败'
  } finally { submitting.value = false }
}
</script>

<template>
  <NCard title="修改管理员密码" class="settings-card">
    <p>修改成功会撤销全部管理会话。存在活动 ChangeSet 时禁止改密，以免意外触发失联回滚。</p>
    <NAlert v-if="message" :type="failed ? 'error' : 'success'" :title="message" />
    <NForm class="settings-form" @submit.prevent="submit">
      <NFormItem label="当前密码"><NInput v-model:value="form.currentPassword" type="password" autocomplete="current-password" /></NFormItem>
      <NFormItem label="新密码"><NInput v-model:value="form.newPassword" type="password" autocomplete="new-password" minlength="12" maxlength="128" /></NFormItem>
      <NFormItem label="确认新密码"><NInput v-model:value="form.confirmation" type="password" autocomplete="new-password" minlength="12" maxlength="128" /></NFormItem>
      <NButton attr-type="submit" type="primary" :loading="submitting">修改密码并退出</NButton>
    </NForm>
  </NCard>
</template>
