<template>
  <n-drawer
    v-model:show="show"
    placement="right"
    :width="appStore.isMobile ? 'calc(100vw - 24px)' : 280"
    :style="appStore.isMobile ? { margin: '12px 12px 12px 0', borderRadius: '18px', overflow: 'hidden' } : undefined"
  >
    <n-drawer-content :title="title">
      <div class="theme-picker-grid">
        <div
          v-for="t in appStore.availableThemes"
          :key="t.value"
          class="theme-picker-item"
          :class="{ active: appStore.currentTheme === t.value }"
          @click="appStore.setTheme(t.value)"
        >
          <div class="theme-picker-color" :style="{ background: t.color }"></div>
          <span class="theme-picker-label">{{ t.label }}</span>
        </div>
      </div>
    </n-drawer-content>
  </n-drawer>
</template>

<script setup lang="ts">
import { useAppStore } from '@/stores/app'

/**
 * ThemePickerDrawer —— 全站统一的「选择主题」抽屉（用户端 UserLayout / 后台 AdminLayout 共用）。
 *
 * 原来两个 layout 各写了一份完全相同的抽屉（模板 16 行 + 样式 17 行），只有注释不同；
 * 这里抽成公共组件，触发入口仍由各 layout 自己负责（用户下拉菜单 / 管理员下拉菜单里的
 * 「切换主题」项），通过 v-model:show 控制开关。
 *
 * 用法：
 * ```vue
 * <ThemePickerDrawer v-model:show="showThemeDrawer" />
 * <ThemePickerDrawer v-model:show="showThemeDrawer" title="选择主题" />
 * ```
 */
withDefaults(
  defineProps<{
    /** 抽屉标题，默认「选择主题」 */
    title?: string
  }>(),
  { title: '选择主题' },
)

const show = defineModel<boolean>('show', { default: false })
const appStore = useAppStore()
</script>

<style scoped>
.theme-picker-grid {
  display: grid;
  grid-template-columns: repeat(2, 1fr);
  gap: 12px;
}
.theme-picker-item {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 12px;
  min-height: 56px;
  border-radius: 8px;
  cursor: pointer;
  border: 2px solid transparent;
  transition: background-color 0.2s ease, border-color 0.2s ease, color 0.2s ease, box-shadow 0.2s ease;
  background: var(--primary-color-soft, rgba(102, 126, 234, 0.08));
}
.theme-picker-item:hover {
  border-color: var(--primary-color, var(--primary-color))66;
}
.theme-picker-item.active {
  border-color: var(--primary-color, var(--primary-color));
  background: var(--primary-color, var(--primary-color))11;
}
.theme-picker-color {
  width: 40px;
  height: 40px;
  border-radius: 50%;
  flex-shrink: 0;
  border: 1px solid rgba(0, 0, 0, 0.1);
}
.theme-picker-label {
  font-size: 13px;
}
</style>
