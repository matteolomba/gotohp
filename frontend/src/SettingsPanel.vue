<script setup lang="ts">
import { nextTick, ref, onMounted, watch } from 'vue'
import { ConfigManager } from '../bindings/app/core'
import { Label } from '@/components/ui/label'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import {
    Tooltip,
    TooltipContent,
    TooltipTrigger,
} from '@/components/ui/tooltip'
import { Info } from '@lucide/vue'

import {
    NumberField,
    NumberFieldContent,
    NumberFieldDecrement,
    NumberFieldIncrement,
    NumberFieldInput,
} from '@/components/ui/number-field'

interface Settings {
    proxy: string
    useQuota: boolean
    saver: boolean
    recursive: boolean
    forceUpload: boolean
    pairLivePhotos: boolean
    pairRawJpeg: boolean
    updateExistingPhotosToRawJpeg: boolean
    skipIncompleteLivePhotos: boolean
    updateExistingPhotosToLive: boolean
    deleteFromHost: boolean
    disableUnsupportedFilesFilter: boolean
    setDateFromFilename: boolean
    uploadThreads: number
    albumFolderLevel: number
}

type BooleanSetting = Exclude<keyof Settings, 'proxy' | 'uploadThreads' | 'albumFolderLevel'>

const settings = ref<Settings>({
    proxy: '',
    useQuota: false,
    saver: false,
    recursive: false,
    forceUpload: false,
    pairLivePhotos: false,
    pairRawJpeg: true,
    updateExistingPhotosToRawJpeg: false,
    skipIncompleteLivePhotos: true,
    updateExistingPhotosToLive: false,
    deleteFromHost: false,
    disableUnsupportedFilesFilter: false,
    setDateFromFilename: false,
    uploadThreads: 0,
    albumFolderLevel: 0
})
const isHydrating = ref(true)

const toggleSetting = (setting: BooleanSetting, enabled = true) => {
    if (!enabled) return
    settings.value[setting] = !settings.value[setting]
}

onMounted(async () => {
    try {
        const config = await ConfigManager.GetSettings()
        settings.value = {
            proxy: config.proxy || '',
            useQuota: config.useQuota || false,
            saver: config.saver || false,
            recursive: config.recursive || false,
            forceUpload: config.forceUpload || false,
            pairLivePhotos: config.pairLivePhotos || false,
            pairRawJpeg: config.pairRawJpeg ?? true,
            updateExistingPhotosToRawJpeg: config.updateExistingPhotosToRawJpeg || false,
            skipIncompleteLivePhotos: config.skipIncompleteLivePhotos ?? true,
            updateExistingPhotosToLive: config.updateExistingPhotosToLive || false,
            deleteFromHost: config.deleteFromHost || false,
            disableUnsupportedFilesFilter: config.disableUnsupportedFilesFilter || false,
            setDateFromFilename: config.setDateFromFilename || false,
            uploadThreads: config.uploadThreads || 1,
            albumFolderLevel: config.albumFolderLevel ?? 0
        }
    } finally {
        await nextTick()
        isHydrating.value = false
    }
})

// Watch for changes to proxy value and update backend
watch(() => settings.value.proxy, async (newValue) => {
    if (isHydrating.value) return
    await ConfigManager.SetProxy(newValue)
})

// Create individual watchers for each boolean setting
watch(() => settings.value.useQuota, async (newValue) => {
    if (isHydrating.value) return
    await ConfigManager.SetUseQuota(newValue)
})

watch(() => settings.value.saver, async (newValue) => {
    if (isHydrating.value) return
    await ConfigManager.SetSaver(newValue)
})

watch(() => settings.value.recursive, async (newValue) => {
    if (isHydrating.value) return
    await ConfigManager.SetRecursive(newValue)
})

watch(() => settings.value.forceUpload, async (newValue) => {
    if (isHydrating.value) return
    await ConfigManager.SetForceUpload(newValue)
})

watch(() => settings.value.pairLivePhotos, async (newValue) => {
    if (isHydrating.value) return
    await ConfigManager.SetPairLivePhotos(newValue)
    if (newValue && !settings.value.skipIncompleteLivePhotos) {
        settings.value.skipIncompleteLivePhotos = true
        await ConfigManager.SetSkipIncompleteLivePhotos(true)
    }
})

watch(() => settings.value.pairRawJpeg, async (newValue) => {
    if (isHydrating.value) return
    await ConfigManager.SetPairRawJpeg(newValue)
})

watch(() => settings.value.updateExistingPhotosToRawJpeg, async (newValue) => {
    if (isHydrating.value) return
    await ConfigManager.SetUpdateExistingPhotosToRawJpeg(newValue)
})

watch(() => settings.value.skipIncompleteLivePhotos, async (newValue) => {
    if (isHydrating.value) return
    await ConfigManager.SetSkipIncompleteLivePhotos(newValue)
})

watch(() => settings.value.updateExistingPhotosToLive, async (newValue) => {
    if (isHydrating.value) return
    await ConfigManager.SetUpdateExistingPhotosToLive(newValue)
})

watch(() => settings.value.deleteFromHost, async (newValue) => {
    if (isHydrating.value) return
    await ConfigManager.SetDeleteFromHost(newValue)
})

watch(() => settings.value.disableUnsupportedFilesFilter, async (newValue) => {
    if (isHydrating.value) return
    await ConfigManager.SetDisableUnsupportedFilesFilter(newValue)
})

watch(() => settings.value.setDateFromFilename, async (newValue) => {
    if (isHydrating.value) return
    await ConfigManager.SetSetDateFromFilename(newValue)
})

watch(() => settings.value.uploadThreads, async (newValue) => {
    if (isHydrating.value) return
    if (newValue < 1) {
        settings.value.uploadThreads = 1
    } else {
        await ConfigManager.SetUploadThreads(newValue)
    }
})

watch(() => settings.value.albumFolderLevel, async (newValue) => {
    if (isHydrating.value) return
    if (newValue < 0) {
        settings.value.albumFolderLevel = 0
    } else {
        await ConfigManager.SetAlbumFolderLevel(newValue)
    }
})
</script>

<template>
  <div class="flex flex-col gap-2.5 m-4">
    <NumberField
      v-model="settings.uploadThreads"
      class="flex items-center justify-between"
    >
      <Label
        for="upload-threads"
        class="size-full"
      >Upload Threads</Label>
      <NumberFieldContent>
        <NumberFieldDecrement
          class="cursor-pointer"
          :disabled="settings.uploadThreads <= 1"
        />
        <NumberFieldInput />
        <NumberFieldIncrement class="cursor-pointer" />
      </NumberFieldContent>
    </NumberField>
    <NumberField
      v-model="settings.albumFolderLevel"
      :min="0"
      class="flex items-center justify-between"
    >
      <div class="flex min-w-0 flex-1 items-center gap-1.5 pr-4">
        <Label
          for="album-folder-level"
          class="cursor-pointer"
        >Auto Album Folder Level</Label>
        <Tooltip>
          <TooltipTrigger as-child>
            <button
              type="button"
              class="inline-flex size-5 shrink-0 cursor-help items-center justify-center rounded-full text-muted-foreground hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
              aria-label="About Auto Album Folder Level"
            >
              <Info class="size-3.5" />
            </button>
          </TooltipTrigger>
          <TooltipContent class="max-w-72">
            Used by the Auto Album drop zone. 0 names each album after the file's own folder;
            1 uses its parent, 2 the grandparent, and so on.
          </TooltipContent>
        </Tooltip>
      </div>
      <NumberFieldContent>
        <NumberFieldDecrement
          class="cursor-pointer"
          :disabled="settings.albumFolderLevel <= 0"
        />
        <NumberFieldInput />
        <NumberFieldIncrement class="cursor-pointer" />
      </NumberFieldContent>
    </NumberField>
    <div class="flex items-center justify-between">
      <Label
        for="use-quota"
        class="size-full cursor-pointer"
      >Use Quota</Label>
      <Switch
        id="use-quota"
        v-model="settings.useQuota"
      />
    </div>
    <div class="flex items-center justify-between">
      <Label
        for="saver-mode"
        class="size-full cursor-pointer"
      >Storage Saver Quality</Label>
      <Switch
        id="saver-mode"
        v-model="settings.saver"
      />
    </div>
    <div class="flex items-center justify-between">
      <Label
        for="recursive"
        class="size-full cursor-pointer"
      >Recursive Directory Upload</Label>
      <Switch
        id="recursive"
        v-model="settings.recursive"
      />
    </div>
    <div class="flex items-center justify-between">
      <div
        class="flex min-w-0 flex-1 cursor-pointer items-center gap-1.5"
        @click.self="toggleSetting('forceUpload')"
      >
        <Label
          for="force-upload"
          class="cursor-pointer"
        >Force Upload</Label>
        <Tooltip>
          <TooltipTrigger as-child>
            <button
              type="button"
              class="inline-flex size-5 shrink-0 cursor-help items-center justify-center rounded-full text-muted-foreground hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
              aria-label="About Force Upload"
            >
              <Info class="size-3.5" />
            </button>
          </TooltipTrigger>
          <TooltipContent class="max-w-72">
            Applies to single files. Paired uploads always check both components for duplicates.
          </TooltipContent>
        </Tooltip>
      </div>
      <Switch
        id="force-upload"
        v-model="settings.forceUpload"
      />
    </div>
    <div class="flex items-center justify-between">
      <div
        class="flex min-w-0 flex-1 cursor-pointer items-center gap-1.5 pr-4"
        @click.self="toggleSetting('pairRawJpeg')"
      >
        <Label
          for="pair-raw-jpeg"
          class="cursor-pointer"
        >Pair RAW + JPEG</Label>
        <Tooltip>
          <TooltipTrigger as-child>
            <button
              type="button"
              class="inline-flex size-5 shrink-0 cursor-help items-center justify-center rounded-full text-muted-foreground hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
              aria-label="About Pair RAW + JPEG"
            >
              <Info class="size-3.5" />
            </button>
          </TooltipTrigger>
          <TooltipContent class="max-w-72">
            Match a camera RAW file with a JPEG of the same filename in the same folder and upload
            them as one item. The JPEG is the visible photo and the RAW stays available alongside it.
          </TooltipContent>
        </Tooltip>
      </div>
      <Switch
        id="pair-raw-jpeg"
        v-model="settings.pairRawJpeg"
      />
    </div>
    <div
      class="flex items-center justify-between pl-4 transition-opacity"
      :class="settings.pairRawJpeg ? 'opacity-100' : 'opacity-45'"
    >
      <div
        class="flex min-w-0 flex-1 items-center gap-1.5 pr-4"
        :class="settings.pairRawJpeg ? 'cursor-pointer' : 'cursor-not-allowed'"
        @click.self="toggleSetting('updateExistingPhotosToRawJpeg', settings.pairRawJpeg)"
      >
        <Label
          for="update-existing-photos-to-raw-jpeg"
          :class="settings.pairRawJpeg ? 'cursor-pointer' : 'cursor-not-allowed'"
        >Update Existing Photos to RAW + JPEG</Label>
        <Tooltip>
          <TooltipTrigger as-child>
            <button
              type="button"
              class="inline-flex size-5 shrink-0 cursor-help items-center justify-center rounded-full text-muted-foreground hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
              aria-label="About Update Existing Photos to RAW + JPEG"
            >
              <Info class="size-3.5" />
            </button>
          </TooltipTrigger>
          <TooltipContent class="max-w-72">
            If the JPEG already exists in Google Photos, upload only the RAW and attach it to that
            existing photo using the JPEG checksum. Both local files are still required.
          </TooltipContent>
        </Tooltip>
      </div>
      <Switch
        id="update-existing-photos-to-raw-jpeg"
        v-model="settings.updateExistingPhotosToRawJpeg"
        :disabled="!settings.pairRawJpeg"
      />
    </div>
    <div class="flex items-center justify-between">
      <div
        class="flex min-w-0 flex-1 cursor-pointer items-center gap-1.5 pr-4"
        @click.self="toggleSetting('pairLivePhotos')"
      >
        <Label
          for="pair-live-photos"
          class="cursor-pointer"
        >Pair Apple Live Photos</Label>
        <Tooltip>
          <TooltipTrigger as-child>
            <button
              type="button"
              class="inline-flex size-5 shrink-0 cursor-help items-center justify-center rounded-full text-muted-foreground hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
              aria-label="About Pair Apple Live Photos"
            >
              <Info class="size-3.5" />
            </button>
          </TooltipTrigger>
          <TooltipContent class="max-w-72">
            Identify Apple Live Photo image and MOV/MP4 pairs via embedded metadata and upload them as one item.
          </TooltipContent>
        </Tooltip>
      </div>
      <Switch
        id="pair-live-photos"
        v-model="settings.pairLivePhotos"
      />
    </div>
    <div
      class="flex items-center justify-between pl-4 transition-opacity"
      :class="settings.pairLivePhotos ? 'opacity-100' : 'opacity-45'"
    >
      <div
        class="flex min-w-0 flex-1 items-center gap-1.5 pr-4"
        :class="settings.pairLivePhotos ? 'cursor-pointer' : 'cursor-not-allowed'"
        @click.self="toggleSetting('skipIncompleteLivePhotos', settings.pairLivePhotos)"
      >
        <Label
          for="skip-incomplete-live-photos"
          :class="settings.pairLivePhotos ? 'cursor-pointer' : 'cursor-not-allowed'"
        >Skip Incomplete Live Photos</Label>
        <Tooltip>
          <TooltipTrigger as-child>
            <button
              type="button"
              class="inline-flex size-5 shrink-0 cursor-help items-center justify-center rounded-full text-muted-foreground hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
              aria-label="About Skip Incomplete Live Photos"
            >
              <Info class="size-3.5" />
            </button>
          </TooltipTrigger>
          <TooltipContent class="max-w-72">
            Only upload Live Photos when both photo and video are available. If either is missing,
            don't upload the remaining file separately.
          </TooltipContent>
        </Tooltip>
      </div>
      <Switch
        id="skip-incomplete-live-photos"
        v-model="settings.skipIncompleteLivePhotos"
        :disabled="!settings.pairLivePhotos"
      />
    </div>
    <div
      class="flex items-center justify-between pl-4 transition-opacity"
      :class="settings.pairLivePhotos ? 'opacity-100' : 'opacity-45'"
    >
      <div
        class="flex min-w-0 flex-1 items-center gap-1.5 pr-4"
        :class="settings.pairLivePhotos ? 'cursor-pointer' : 'cursor-not-allowed'"
        @click.self="toggleSetting('updateExistingPhotosToLive', settings.pairLivePhotos)"
      >
        <Label
          for="update-existing-photos-to-live"
          :class="settings.pairLivePhotos ? 'cursor-pointer' : 'cursor-not-allowed'"
        >Update Existing Photos to Live Photos</Label>
        <Tooltip>
          <TooltipTrigger as-child>
            <button
              type="button"
              class="inline-flex size-5 shrink-0 cursor-help items-center justify-center rounded-full text-muted-foreground hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
              aria-label="About Update Existing Photos to Live Photos"
            >
              <Info class="size-3.5" />
            </button>
          </TooltipTrigger>
          <TooltipContent class="max-w-72">
            If a static photo was already uploaded, re-upload it alongside its MOV/MP4 companion to upgrade it to a Live Photo. Both local photo and video files are required.
          </TooltipContent>
        </Tooltip>
      </div>
      <Switch
        id="update-existing-photos-to-live"
        v-model="settings.updateExistingPhotosToLive"
        :disabled="!settings.pairLivePhotos"
      />
    </div>
    <div class="flex items-center justify-between">
      <Label
        for="filter-unsupported"
        class="size-full cursor-pointer"
      >Disable Unsupported Files Filter</Label>
      <Switch
        id="filter-unsupported"
        v-model="settings.disableUnsupportedFilesFilter"
      />
    </div>
    <div class="flex items-center justify-between">
      <Label
        for="set-date-from-filename"
        class="size-full cursor-pointer"
      >Set Upload Date from Filename</Label>
      <Switch
        id="set-date-from-filename"
        v-model="settings.setDateFromFilename"
      />
    </div>
    <div class="flex items-center justify-between">
      <Label
        for="delete-host"
        class="size-full cursor-pointer"
      >Delete From Host After Upload</Label>
      <Switch
        id="delete-host"
        v-model="settings.deleteFromHost"
        variant="destructive"
      />
    </div>
    <div>
      <Input
        v-model="settings.proxy"
        type="text"
        placeholder="Proxy URL (optional)"
      />
    </div>
  </div>
</template>
