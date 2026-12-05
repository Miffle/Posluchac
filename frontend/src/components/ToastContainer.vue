<script lang="ts" setup>
import { CheckCircle2, AlertTriangle, Bell, Info } from 'lucide-vue-next'
import { useDialogStore } from '../store/dialog'
import { useI18n } from '../i18n'

const dialog = useDialogStore()
const { t } = useI18n()
</script>

<template>
  <div class="toast-container" v-if="dialog.toasts.length">
    <transition-group name="toast-anim">
      <div
        v-for="toast in dialog.toasts"
        :key="toast.id"
        class="toast-card"
        :class="toast.type"
        @click="dialog.removeToast(toast.id)"
        :title="t('common.close')"
      >
        <span class="toast-icon">
          <CheckCircle2 v-if="toast.type === 'success'" :size="16" :stroke-width="2" />
          <AlertTriangle v-else-if="toast.type === 'error'" :size="16" :stroke-width="2" />
          <Bell v-else-if="toast.type === 'warning'" :size="16" :stroke-width="2" />
          <Info v-else :size="16" :stroke-width="2" />
        </span>
        <span class="toast-text">{{ toast.message }}</span>
      </div>
    </transition-group>
  </div>
</template>

<style scoped>
.toast-container {
  position: fixed;
  top: 24px;
  right: 28px;
  z-index: 99999;
  display: flex;
  flex-direction: column;
  gap: 10px;
  pointer-events: none;
  max-width: 380px;
}

.toast-card {
  pointer-events: auto;
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 18px;
  background: var(--bg2);
  border: 1px solid var(--border);
  border-radius: 10px;
  box-shadow: 0 12px 28px rgba(0, 0, 0, 0.6);
  font-size: 13px;
  font-weight: 500;
  color: var(--text);
  cursor: pointer;
  transition: all 0.2s;
  backdrop-filter: blur(8px);
}

.toast-card:hover {
  transform: translateY(-2px);
  filter: brightness(1.1);
}

.toast-card.success {
  border-color: var(--accent-border);
  background: var(--bg2);
}
.toast-card.success .toast-icon {
  color: var(--accent);
}
.toast-card.success .toast-text {
  color: var(--text);
}

.toast-card.error {
  border-color: rgba(217, 83, 79, 0.45);
  background: #221817;
}
.toast-card.error .toast-icon {
  color: var(--danger);
}
.toast-card.error .toast-text {
  color: #f4b6b4;
}

.toast-card.warning {
  border-color: rgba(217, 155, 67, 0.45);
  background: #221d15;
}
.toast-card.warning .toast-icon {
  color: var(--warning);
}
.toast-card.warning .toast-text {
  color: #f5d8a9;
}

.toast-icon {
  display: flex;
  align-items: center;
  color: var(--text2);
  flex-shrink: 0;
}

.toast-text {
  line-height: 1.4;
  word-break: break-word;
}

/* Animations */
.toast-anim-enter-active {
  transition: all 0.25s cubic-bezier(0.175, 0.885, 0.32, 1.275);
}
.toast-anim-leave-active {
  transition: all 0.2s ease-in;
}
.toast-anim-enter-from {
  opacity: 0;
  transform: translateX(30px) scale(0.9);
}
.toast-anim-leave-to {
  opacity: 0;
  transform: translateX(20px) scale(0.95);
}
</style>
