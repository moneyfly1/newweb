<template>
  <div class="legal-page">
    <div class="legal-header">
      <h1 class="title">{{ title }}</h1>
      <p class="subtitle">{{ subtitle }}</p>
    </div>

    <!-- 手机端：目录（点一下跳到对应条款）。
         吸顶交给全局 .app-sticky-toolbar（贴在吸顶顶栏下沿）；sticky 只能在
         「直接父盒」里移动，所以直接挂在 .legal-page 下，别再套 wrapper。 -->
    <div v-if="appStore.isMobile" class="app-sticky-toolbar legal-toc-bar">
      <button
        v-for="s in tocSections"
        :key="s.id"
        type="button"
        class="legal-toc-chip"
        :class="{ 'is-active': activeSection === s.id }"
        @click="jumpTo(s.id)"
      >
        {{ s.label }}
      </button>
    </div>

    <n-card :bordered="false" class="legal-card">
      <slot />
    </n-card>
  </div>
</template>

<script setup lang="ts">
import { useAppStore } from '@/stores/app'
import { useScrollSpy } from '@/composables/useScrollSpy'

/**
 * 法律条款页公共壳（隐私政策 / 服务条款共用）：
 * 标题、手机端吸顶目录、滚动高亮、卡片容器与全部排版样式。
 * 正文（lead / section）由调用方通过默认插槽传入，样式靠 :deep 作用于插槽内容。
 */
interface LegalTocSection {
  id: string
  label: string
}

const props = withDefaults(
  defineProps<{
    title: string
    subtitle?: string
    tocSections: LegalTocSection[]
  }>(),
  { subtitle: '最后更新：2026 年 8 月' },
)

const appStore = useAppStore()

// 目录滚动高亮 + 锚点跳转：逻辑已抽到 composables/useScrollSpy.ts（与帮助中心共用）
const { activeSection, jumpTo } = useScrollSpy({
  ids: () => props.tocSections.map(s => s.id),
})
</script>

<style scoped>
/* ============================================================
   法律条款页（隐私政策 / 服务条款）—— 手机端按 docs/mobile-app-spec.md 第 1 / 3 节改造：
   · 根容器手机端不再自带左右内边距（全局统一 10px），原来是 8px 叠加成白边
   · 正文 13px / 行高 1.75，条款按卡片分组，不再是小字密集排版
   · 目录吸顶（.app-sticky-toolbar），每个条目可点区域 ≥40px
   ============================================================ */

.legal-page {
  padding: 0;
}

.legal-header {
  margin-bottom: 16px;
}

.title {
  font-size: 28px;
  font-weight: 600;
  margin: 0 0 8px 0;
  background: var(--brand-gradient);
  -webkit-background-clip: text;
  -webkit-text-fill-color: transparent;
  background-clip: text;
}

.subtitle {
  font-size: 13px;
  color: var(--text-color-secondary, #666);
  margin: 0;
}

/* ---------------- 手机端目录条 ----------------
   外观与吸顶（position: sticky + top: var(--mobile-header-h) + 毛玻璃 + 发丝线）
   全部来自全局 .app-sticky-toolbar，这里只排一行可横滑的 chip。 */
.legal-toc-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  overflow-x: auto;
  -webkit-overflow-scrolling: touch;
  scrollbar-width: none;
}
.legal-toc-bar::-webkit-scrollbar {
  display: none;
}

.legal-toc-chip {
  flex: 0 0 auto;
  /* 触控目标 ≥40px */
  min-height: 40px;
  padding: 0 14px;
  border-radius: 20px;
  border: 1px solid color-mix(in srgb, var(--border-color, #e5e7eb) 70%, transparent);
  background: var(--bg-color, #fff);
  color: var(--text-color-secondary, #64748b);
  font-size: 13px;
  font-weight: 500;
  font-family: inherit;
  white-space: nowrap;
  cursor: pointer;
  transition: background-color 0.15s ease, color 0.15s ease;
}
.legal-toc-chip.is-active {
  background: var(--primary-color, #4f46e5);
  border-color: transparent;
  color: #fff;
  font-weight: 600;
}

.legal-card {
  border-radius: 16px;
  box-shadow: 0 1px 2px rgba(15, 23, 42, 0.04), 0 6px 16px rgba(15, 23, 42, 0.04);
}

/* 插槽内容（lead / section / list）来自调用方组件，用 :deep 穿透 scoped 边界 */
.legal-card :deep(.lead) {
  font-size: 14px;
  line-height: 1.8;
  color: var(--text-color);
  margin: 0 0 8px;
}

.legal-card :deep(.legal-section) {
  margin-bottom: 28px;
}

.legal-card :deep(.legal-section:last-child) {
  margin-bottom: 0;
}

.legal-card :deep(.section-title) {
  font-size: 16px;
  font-weight: 600;
  color: var(--text-color);
  margin: 0 0 10px;
  padding-bottom: 8px;
  border-bottom: 1px solid var(--border-color, #eee);
}

.legal-card :deep(.section-para) {
  font-size: 14px;
  line-height: 1.8;
  color: var(--text-color);
  margin: 0 0 8px;
}

.legal-card :deep(.section-list) {
  margin: 0 0 8px;
  padding-left: 20px;
}

.legal-card :deep(.section-list li) {
  font-size: 14px;
  line-height: 1.8;
  color: var(--text-color);
  margin: 4px 0;
}

@media (max-width: 767px) {
  /* 契约 §1：手机端根容器不再自带左右内边距，只保留纵向留白 */
  .legal-page { padding: 8px 0 0; }
  .title { font-size: 22px; }
  .subtitle { font-size: 13px; }
  .legal-header { margin-bottom: 10px; }

  /* 条款分组：每条像一张 App 卡片，长文阅读不再是一整块小字墙 */
  .legal-card :deep(.legal-section) {
    padding: 12px 14px;
    margin-bottom: 10px;
    border-radius: 14px;
    background: var(--bg-page-color, #f8fafc);
    border: 1px solid color-mix(in srgb, var(--border-color, #e5e7eb) 60%, transparent);
  }
  .legal-card :deep(.legal-section:last-child) { margin-bottom: 0; }

  .legal-card :deep(.section-title) {
    font-size: 16px;
    margin: 0 0 8px;
    padding-bottom: 0;
    border-bottom: none;
  }

  /* 正文 13px / 行高 1.75；说明文字字号不再掉到 12px 以下 */
  .legal-card :deep(.lead),
  .legal-card :deep(.section-para),
  .legal-card :deep(.section-list li) {
    font-size: 13px;
    line-height: 1.75;
  }
  .legal-card :deep(.section-para) { margin: 0 0 6px; }
  .legal-card :deep(.section-list) { padding-left: 18px; }
  .legal-card :deep(.section-list li) { margin: 5px 0; }

  /* 从目录跳过来时，标题不被顶栏（52px）+ 吸顶目录条挡住 */
  .legal-card :deep(.legal-section) { scroll-margin-top: calc(var(--mobile-header-h, 52px) + 66px); }
}
</style>
