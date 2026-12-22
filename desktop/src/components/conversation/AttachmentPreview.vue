<script setup lang="ts">
import { t } from '@/i18n'

import { onBeforeUnmount, onDeactivated, ref, watch } from 'vue'
import Icon from '@/components/base/Icon.vue'
import BaseButton from '@/components/base/BaseButton.vue'
import CopyButton from '@/components/common/CopyButton.vue'
import { apiErrorMessage, fetchAttachmentBlob, http, saveBlobFile } from '@/services/http'
import { useToastStore } from '@/stores/toast'
import type { Attachment } from '@/types/canonical'
import { formatBytes } from '@/utils/format'

const props = defineProps<{ attachmentId: string; fallbackMime?: string }>()
const toast = useToastStore()

const loading = ref(false)
const error = ref('')
const url = ref('')
const meta = ref<Attachment | null>(null)
const blob = ref<Blob | null>(null)
const lightbox = ref(false)
let currentBlobUrl = ''

async function load() {
  if (!props.attachmentId) return
  loading.value = true
  error.value = ''
  try {
    const [fileBlob, metaRes] = await Promise.all([
      fetchAttachmentBlob(props.attachmentId),
      http.get<Attachment>(`/attachments/${props.attachmentId}`).then((r) => r.data),
    ])
    const objectUrl = URL.createObjectURL(fileBlob)
    if (currentBlobUrl) URL.revokeObjectURL(currentBlobUrl)
    currentBlobUrl = objectUrl
    url.value = objectUrl
    blob.value = fileBlob
    meta.value = metaRes
  } catch (err) {
    error.value = apiErrorMessage(err)
  } finally {
    loading.value = false
  }
}

watch(() => props.attachmentId, () => { void load() }, { immediate: true })

onBeforeUnmount(() => {
  if (currentBlobUrl) URL.revokeObjectURL(currentBlobUrl)
})

onDeactivated(() => {
  lightbox.value = false
})

const isImage = () => (meta.value?.mime_type || props.fallbackMime || '').startsWith('image/')

async function saveAttachment() {
  if (!blob.value) return
  try {
    const name = await saveBlobFile(blob.value, meta.value?.filename || 'attachment')
    if (name) toast.success(t('附件已保存'), name)
  } catch (err) {
    toast.error(t('保存附件失败'), apiErrorMessage(err))
  }
}
</script>

<template>
  <div class="attachment">
    <div v-if="loading" class="attachment__placeholder">
      <span class="spinner" /> {{ t("加载附件…") }} </div>
    <div v-else-if="error" class="attachment__placeholder attachment__placeholder--error">
      <Icon name="alert" :size="14" /> {{ error }}
      <BaseButton size="sm" variant="ghost" icon="refresh" @click="load">{{ t("重试") }}</BaseButton>
    </div>
    <template v-else>
      <button v-if="isImage()" type="button" class="attachment__image" :title='t("点击放大预览")' @click="lightbox = true">
        <img :src="url" :alt="meta?.filename || t('attachment image')" />
      </button>
      <audio v-else-if="(meta?.mime_type || fallbackMime || '').startsWith('audio/')" :src="url" controls class="attachment__audio" />
      <video v-else-if="(meta?.mime_type || fallbackMime || '').startsWith('video/')" :src="url" controls class="attachment__video" />
      <div v-else class="attachment__file">
        <span class="attachment__file-icon"><Icon name="file" :size="18" /></span>
        <div class="grow min0">
          <div class="attachment__file-name truncate">{{ meta?.filename || t('附件文件') }}</div>
          <div class="attachment__meta">{{ meta?.mime_type || fallbackMime || 'application/octet-stream' }} · {{ formatBytes(meta?.size_bytes) }}</div>
        </div>
        <button v-if="url" type="button" class="attachment__download" :title='t("另存为")' @click="saveAttachment">
          <Icon name="download" :size="14" />
        </button>
      </div>
      <div class="attachment__footer">
        <span class="mono">{{ meta?.id || attachmentId }}</span>
        <CopyButton :text="attachmentId" :tooltip='t("复制附件 ID")' />
        <span v-if="meta" class="dim">{{ formatBytes(meta.size_bytes) }}</span>
      </div>
      <Teleport to="body">
        <div v-if="lightbox" class="attachment-lightbox" @click="lightbox = false">
          <button type="button" class="attachment-lightbox__close" :aria-label='t("关闭预览")' @click.stop="lightbox = false">
            <Icon name="x" :size="18" />
          </button>
          <img :src="url" :alt="meta?.filename || t('attachment image')" @click.stop />
          <div class="attachment-lightbox__caption">{{ meta?.filename }} · {{ formatBytes(meta?.size_bytes) }}</div>
        </div>
      </Teleport>
    </template>
  </div>
</template>

<style scoped lang="scss">
.attachment {
  border: 1px solid var(--border);
  border-radius: 7px;
  background: var(--surface-inset);
  padding: 8px;
  max-width: 560px;
  min-width: 0;
}

.attachment__placeholder {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--text-3);
  font-size: 11.5px;
  padding: 8px 4px;
}

.attachment__placeholder--error {
  color: var(--danger);
  flex-wrap: wrap;
}

.attachment__image {
  display: block;
  border-radius: 5px;
  overflow: hidden;
  border: 1px solid var(--border-subtle);
  max-width: 100%;
  cursor: zoom-in;
  background: var(--surface-2);
}

.attachment__image img {
  max-width: 100%;
  max-height: 270px;
  object-fit: contain;
}

.attachment__audio {
  width: 100%;
  height: 34px;
}

.attachment__video {
  width: 100%;
  max-height: 300px;
  border-radius: 5px;
  background: #000;
}

.attachment__file {
  display: flex;
  align-items: center;
  gap: 9px;
  padding: 4px;
}

.attachment__file-icon {
  width: 32px;
  height: 32px;
  border-radius: 6px;
  display: grid;
  place-items: center;
  background: var(--surface-2);
  border: 1px solid var(--border-subtle);
  color: var(--text-3);
  flex-shrink: 0;
}

.attachment__file-name {
  font-size: 12px;
  color: var(--text-1);
  font-weight: 550;
}

.attachment__meta {
  color: var(--text-3);
  font-size: 10.5px;
  margin-top: 2px;
}

.attachment__download {
  width: 26px;
  height: 26px;
  display: grid;
  place-items: center;
  border-radius: 4px;
  color: var(--text-3);
}

.attachment__download:hover {
  background: var(--surface-2);
  color: var(--text-1);
}

.attachment__footer {
  display: flex;
  align-items: center;
  gap: 6px;
  color: var(--text-4);
  font-size: 10px;
  margin-top: 7px;
  padding-top: 6px;
  border-top: 1px solid var(--border-subtle);
}

.attachment__footer .mono {
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.attachment-lightbox {
  position: fixed;
  inset: 0;
  z-index: 1200;
  background: rgba(2, 6, 11, 0.86);
  display: grid;
  place-items: center;
  padding: 34px;
  cursor: zoom-out;
}

.attachment-lightbox img {
  max-width: 92vw;
  max-height: 82vh;
  border-radius: 8px;
  box-shadow: 0 24px 80px rgba(0, 0, 0, 0.6);
  cursor: default;
}

.attachment-lightbox__close {
  position: absolute;
  top: 16px;
  right: 18px;
  width: 34px;
  height: 34px;
  display: grid;
  place-items: center;
  border-radius: 8px;
  background: rgba(255, 255, 255, 0.1);
  color: #fff;
}

.attachment-lightbox__caption {
  position: absolute;
  bottom: 18px;
  left: 0;
  right: 0;
  text-align: center;
  color: rgba(255, 255, 255, 0.72);
  font-size: 11.5px;
}

.min0 {
  min-width: 0;
}
</style>
