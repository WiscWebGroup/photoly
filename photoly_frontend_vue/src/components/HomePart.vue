<script setup lang="ts">
import { computed, nextTick, onUnmounted, ref, watch } from 'vue'
import { watchDebounced } from '@vueuse/core'
import { toast } from 'vue-sonner'
import {
  Check,
  GripVertical,
  Cloud,
  HardDrive,
  Network,
  Server,
  ChevronLeft,
  ChevronRight,
  Download,
  Folder,
  FolderInput,
  Images,
  Info,
  FolderOpen,
  FolderPlus,
  LayoutGrid,
  Grid3X3,
  List,
  Loader2,
  Pencil,
  Pin,
  PinOff,
  Ellipsis,
  SquareCheck,
  Trash2,
  Upload,
  X,
} from '@lucide/vue'
import { useSourceHealth, sourceHealthMessage } from '@/composables/useSourceHealth'
import { storageFolder } from '@/composables/useStorageRevision'
import EmptyState from '@/components/EmptyState.vue'
import MediaList from '@/components/MediaList.vue'
import FolderDetails from '@/components/FolderDetails.vue'
import { DRAG_TYPE, dragging, startDrag, type DragPayload } from '@/composables/dragDrop'
import MoveToShowFolder from '@/components/MoveToShowFolder.vue'
import PageHeader from '@/components/PageHeader.vue'
import SelectionBar from '@/components/SelectionBar.vue'
import ViewToggle from '@/components/ViewToggle.vue'
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'
import {
  ContextMenu,
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuTrigger,
} from '@/components/ui/context-menu'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { isValidFolderName, useFolders, type Folder as FolderInfo } from '@/composables/useFolders'
import { useFolderReorder } from '@/composables/useFolderReorder'
import { usePhotos } from '@/composables/usePhotos'
import { useCovers } from '@/composables/useCovers'
import { useCardSizing } from '@/composables/useCardSizing'
import { viewMode } from '@/composables/useViewMode'
import { downloadNative } from '@/lib/download'
import { useStorageRevision } from '@/composables/useStorageRevision'
import { photoUrl } from '@/lib/photoUrl'
import { call, ApiError } from '@/lib/http'
import { mediaKind } from '@/lib/media'
import { cn } from '@/lib/utils'
import { useRoute, useRouter } from 'vue-router'
import { useFolderPinsStore } from '@/stores/folderPins'
import type { SourceHealth } from '@/composables/useSourceHealth'
import { useUploadsStore } from '@/stores/uploads'
import { useAuthStore } from '@/stores/auth'

const uploads = useUploadsStore()
const route = useRoute()
const router = useRouter()
const pins = useFolderPinsStore()

const auth = useAuthStore()
const folders = useFolders()
const healthIds = computed(() => {
  const current = folders.current.value
  if (current?.sourceId && (current.sourceType !== 'local' || folders.path.value.length > 1))
    return [current.sourceId]
  return folders.children.value
    .filter((f) => f.isMount && f.sourceType !== 'local' && f.sourceId)
    .map((f) => f.sourceId!)
})
const sourceHealth = useSourceHealth(healthIds)
const folderHealth = computed(() => sourceHealth.states.value[folders.current.value?.sourceId ?? 0])

const reorder = useFolderReorder(folders.children, folders.reorder, () =>
  toast.error('Could not save folder order. Please try again.'),
)
// While dragging, preview the would-be order with CSS `order` so siblings slide aside live.
// The DOM itself must not move: detaching the handle would drop its pointer capture.
const previewOrder = computed(() => {
  const list = folders.children.value
  const id = reorder.moving.value,
    target = reorder.before.value
  if (id === null || target === undefined) return null
  const next = list.filter((f) => f.nsId !== id)
  const at = target === null ? next.length : next.findIndex((f) => f.nsId === target)
  next.splice(
    at < 0 ? next.length : at,
    0,
    list.find((f) => f.nsId === id)!,
  )
  return new Map(next.map((f, i) => [f.nsId, i]))
})
// FLIP: siblings slide into their preview slots. (TransitionGroup skips this because `animate-rise` outlasts its move transition.)
let lastRects = new Map<Element, DOMRect>()
watch(
  previewOrder,
  () => {
    lastRects = new Map(
      [...(folderGrid.value?.children ?? [])].map((el) => [el, el.getBoundingClientRect()]),
    )
  },
  { flush: 'pre' },
)
watch(
  previewOrder,
  () => {
    if (matchMedia('(prefers-reduced-motion: reduce)').matches) return
    for (const [el, from] of lastRects) {
      const to = el.getBoundingClientRect()
      const dx = from.left - to.left,
        dy = from.top - to.top
      if (dx || dy)
        el.animate([{ transform: `translate(${dx}px, ${dy}px)` }, { transform: 'none' }], {
          duration: 200,
          easing: 'ease-out',
        })
    }
  },
  { flush: 'post' },
)
const library = usePhotos()
const pageLoading = ref(true)
const pageError = ref(false)
const mediaList = ref<InstanceType<typeof MediaList>>()
const movePicker = ref<InstanceType<typeof MoveToShowFolder>>()
const detailsFolder = ref<FolderInfo | null>(null)
let detailsFocus: HTMLElement | null = null
function showDetails(folder: FolderInfo) {
  detailsFocus = document.querySelector<HTMLElement>(`[data-folder-id="${folder.nsId}"]`)
  detailsFolder.value = folder
}
async function closeDetails() {
  detailsFolder.value = null
  await nextTick()
  detailsFocus?.focus()
}

const nsId = computed(() => folders.current.value?.nsId ?? -1)
watch(nsId, () => reorder.cancel())
const isRoot = computed(() => folders.path.value.length <= 1)
/** The root folder reads as "Library" everywhere it's shown. */
const folderName = (f: FolderInfo, i: number) => (i === 0 ? 'Library' : f.nsName)
const title = computed(() =>
  isRoot.value ? 'Library' : (folders.current.value?.nsName ?? 'Library'),
)
watch(
  [nsId, title],
  ([id, name]) => {
    uploads.currentFolder = id > 0 ? { nsId: id, name } : null
  },
  { immediate: true },
)
onUnmounted(() => {
  uploads.currentFolder = null
})
const parent = computed(() => {
  const path = folders.path.value
  return path.length > 1 ? { folder: path[path.length - 2]!, i: path.length - 2 } : null
})

const plural = (n: number, one: string) => `${n} ${one}${n === 1 ? '' : 's'}`
const summary = computed(() => {
  const media = library.photos.value
  const videos = media.filter((p) => mediaKind(p.format) === 'video').length
  return [
    plural(folders.children.value.length, 'folder'),
    plural(media.length - videos, 'photo'),
    videos && plural(videos, 'video'),
  ]
    .filter(Boolean)
    .join(' · ')
})

// Folder cards show a mosaic of what's inside and how many items; refetched when the folder's
// children change or photos move in or out of it.
watch(
  () =>
    [
      folders.current.value?.nsId,
      folders.current.value?.sourceId,
      folders.current.value?.nsName,
    ] as const,
  ([id, sourceId, name]) => {
    storageFolder.value = id && sourceId ? { nsId: id, sourceId, name: name || 'Library' } : null
  },
  { immediate: true },
)
onUnmounted(() => {
  storageFolder.value = null
})

const { covers, refresh: refreshCovers } = useCovers('folder')
const folderGrid = ref<HTMLElement>()
const { compactStyle, mobile } = useCardSizing(folderGrid, 'folder')
// Match half of the large card's preview, metadata footer and borders.
const compactFolderHeight = computed(
  () =>
    ((mobile.value ? 96 : 128) +
      (folders.children.value.some((f) => f.isMount || covers.has(f.nsId)) ? 60 : 44) +
      2) /
    2,
)

watchDebounced(
  [folders.children, library.photos],
  () => refreshCovers(folders.children.value.filter((f) => !f.isMount).map((f) => f.nsId)),
  { debounce: 60 },
)

// --- Navigation ---------------------------------------------------------------------------------
let navigation = 0
onUnmounted(() => {
  navigation++
  folders.invalidate()
  library.invalidate()
})
async function queryPhotos() {
  const started = navigation
  pageError.value = false
  try {
    await library.loadByFolder(nsId.value)
    if (started === navigation) mediaList.value?.updatePhotoList(library.photos.value)
  } catch {
    if (started !== navigation) return
    pageError.value = true
    toast.error('Could not load photos. Please retry.')
  }
}

function go(id: number, _name = '') {
  return router.push({ path: '/home/HomePart', query: { folder: String(id) } })
}

async function loadLocation(value: unknown) {
  const started = ++navigation
  const id = typeof value === 'string' && /^[1-9]\d*$/.test(value) ? Number(value) : null
  const useDefault = id !== null && pins.startupFolderId === id
  pins.startupFolderId = null
  folders.invalidate()
  library.invalidate()
  selected.value = []
  pageLoading.value = true
  pageError.value = false
  const active = () => started === navigation
  async function open(root = false) {
    if (root || id === null) await folders.openRoot()
    else await folders.open(id)
    if (!active()) return
    if (useDefault && !root && folders.current.value?.sourceId) {
      const states = await call<SourceHealth[]>({
        url: '/user/storage/health',
        params: { ids: String(folders.current.value.sourceId) },
        timeout: 10000,
      })
      if (!active()) return
      if (states.some((state) => state.state !== 'available'))
        throw new Error('Storage unavailable')
    }
    mediaList.value?.updateNsId(nsId.value)
    await library.loadByFolder(nsId.value)
    if (active()) mediaList.value?.updatePhotoList(library.photos.value)
  }
  try {
    await open()
  } catch {
    if (!active()) return
    if (useDefault) {
      toast.error('Your default folder is unavailable. Opening Library.')
      try {
        await open(true)
      } catch {
        if (active()) pageError.value = true
      }
    } else {
      pageError.value = true
      toast.error('Could not load this folder. Please retry.')
    }
  } finally {
    if (active()) pageLoading.value = false
  }
  if (active() && !pageError.value && nsId.value > 0 && route.params.part === 'HomePart') {
    // Canonicalize root/default entry so a refresh restores the actual current folder.
    if (String(nsId.value) !== route.query.folder)
      await router.replace({
        path: '/home/HomePart',
        query: { ...route.query, folder: String(nsId.value) },
      })
  }
}

function retryContent() {
  return loadLocation(route.query.folder)
}

/** Runs a folder mutation, then reports the outcome. Returns whether it succeeded. */
async function mutate(action: () => Promise<unknown>, success: string, failure: string) {
  try {
    await action()
    await pins.load(true).catch(() => {})
    toast.success(success)
    return true
  } catch {
    toast.warning(failure)
    return false
  }
}

// --- Folder selection ---------------------------------------------------------------------------
const selectMode = ref(false)
/**
 * The phone "+" menu. While it is open the page ignores taps, except the photo grid: its context
 * menu trigger keeps `pointer-events: auto`. So a tap meant to close the menu (on the "+", now an
 * "×", or beside it) would open the photo underneath. The "+" stays tappable to close its own
 * menu, and a shield catches every other tap.
 */
const addOpen = ref(false)
const addButton = ref<HTMLElement>()
const selected = ref<number[]>([])
watch(selectMode, (on) => on || (selected.value = []))
const confirmDeleteSelected = ref(false)

function toggleSelected(id: number) {
  if (folders.children.value.find((f) => f.nsId === id)?.isMount) return
  selected.value = selected.value.includes(id)
    ? selected.value.filter((s) => s !== id)
    : [...selected.value, id]
}

function openFolder(folder: FolderInfo) {
  if (selectMode.value) {
    if (!folder.isMount) toggleSelected(folder.nsId)
  } else go(folder.nsId, folder.nsName)
}

function selectFolder(folder: FolderInfo) {
  if (folder.isMount) return
  toggleSelected(folder.nsId)
  selectMode.value = true
}

const selectedCount = computed(() => selected.value.length + (mediaList.value?.checkedCount ?? 0))

function clearSelection() {
  selected.value = []
  mediaList.value?.setChecked(false)
}

function selectAll() {
  selected.value = folders.children.value.filter((f) => !f.isMount).map((f) => f.nsId)
  mediaList.value?.setChecked(true)
}

async function deleteSelected() {
  confirmDeleteSelected.value = false
  const ids = selected.value
  // Photos first: leaving select mode clears their checkmarks.
  const photosDeleted = mediaList.value?.checkedCount ? mediaList.value.deleteChecked() : undefined
  selectMode.value = false
  await Promise.all([
    photosDeleted,
    ids.length &&
      mutate(() => Promise.all(ids.map(folders.remove)), 'Folder deleted!', 'Delete Error!'),
  ])
}

/** Galleries a selection can be added to; smart galleries fill themselves. */
const galleries = ref<{ gaId: number; gaName: string }[]>([])
async function loadGalleries() {
  try {
    galleries.value = await call<{ gaId: number; gaName: string }[]>({ url: '/gallery/getAll' })
  } catch {
    toast.error('get galleries Response Error!')
  }
}

async function addSelectedTo(gaId: number, name: string) {
  selected.value = []
  await mediaList.value?.addCheckedToGallery(gaId, name)
}

/** Selected photos download one by one; selected folders download as zips. */
async function downloadSelected() {
  const ids = selected.value
  const photos = mediaList.value?.downloadChecked()
  for (const id of ids) {
    const folder = folders.children.value.find((f) => f.nsId === id)
    if (folder) await downloadFolder(folder)
  }
  await photos
}

// --- Create / rename / delete / move one folder ---------------------------------------------------
const creating = ref(false)
const newName = ref('')
const renaming = ref<FolderInfo | null>(null)
const renameTo = ref('')
const deleting = ref<FolderInfo | null>(null)
const movingFolder = ref<FolderInfo | null>(null)

function startCreate() {
  newName.value = ''
  creating.value = true
}

async function createFolder() {
  if (!isValidFolderName(newName.value)) return toast.warning('Please input a valid folder name!')
  if (await mutate(() => folders.create(newName.value), 'Folder created!', 'Creation Error!'))
    creating.value = false
}

function startRename(folder: FolderInfo) {
  renaming.value = folder
  renameTo.value = folder.nsName
}

async function renameFolder() {
  const folder = renaming.value
  if (!folder) return
  if (!isValidFolderName(renameTo.value)) return toast.warning('Please input a valid folder name!')
  if (
    await mutate(
      () => folders.rename(folder.nsId, renameTo.value),
      'Folder Name Updated!',
      'Update Error!',
    )
  )
    renaming.value = null
}

async function deleteFolder() {
  const folder = deleting.value
  if (
    folder &&
    (await mutate(() => folders.remove(folder.nsId), 'Folder deleted!', 'Delete Error!'))
  )
    deleting.value = null
}

function startMove(folder: FolderInfo) {
  movingFolder.value = folder
  movePicker.value?.openModal()
}

/** Move every selected folder and photo; `movingFolder` is null for this. */
function startMoveSelected() {
  movingFolder.value = null
  movePicker.value?.openModal()
}

async function moveFolder(parentId: number) {
  const folder = movingFolder.value
  if (folder)
    return mutate(
      () => folders.move(folder.nsId, parentId),
      'Folder Location Updated!',
      'Update Error!',
    )
  const ids = selected.value.filter((id) => id !== parentId)
  const photosMoved =
    mediaList.value?.checkedCount && parentId !== nsId.value
      ? mediaList.value.moveChecked(parentId)
      : undefined
  selectMode.value = false
  await Promise.all([
    photosMoved,
    ids.length &&
      mutate(
        () => Promise.all(ids.map((id) => folders.move(id, parentId))),
        'Folder Location Updated!',
        'Update Error!',
      ),
  ])
}

const mountIcon = (type?: string) =>
  type === 'smb' ? Server : type === 'webdav' ? Network : type === 'local' ? HardDrive : Cloud
const mountLabel = (type?: string) =>
  type === 'smb' ? 'SMB' : type === 'webdav' ? 'WebDAV' : type === 'local' ? '本机挂载' : 'S3'
const mountColor = (type?: string) =>
  type === 'smb'
    ? 'bg-teal-100 text-teal-700 dark:bg-teal-950 dark:text-teal-300'
    : type === 'webdav'
      ? 'bg-purple-100 text-purple-700 dark:bg-purple-950 dark:text-purple-300'
      : type === 'local'
        ? 'bg-amber-100 text-amber-700 dark:bg-amber-950 dark:text-amber-300'
        : 'bg-sky-100 text-sky-700 dark:bg-sky-950 dark:text-sky-300'

// --- Drag a folder or photo onto a folder (or breadcrumb) to move it ------------------------------
const dragOver = ref<number | null>(null)

function dragFolder(e: DragEvent, folder: FolderInfo) {
  if (folder.isMount) {
    e.preventDefault()
    return
  }
  const multi = selectMode.value && selected.value.includes(folder.nsId)
  startDrag(
    e,
    {
      sourceId: folder.sourceId,
      folders: multi ? selected.value : [folder.nsId],
      photos: multi ? (mediaList.value?.checkedIds() ?? []) : [],
    },
    folder.nsName,
  )
}

function dropOn(target: number) {
  return {
    onDragover(e: DragEvent) {
      if (!e.dataTransfer?.types.includes(DRAG_TYPE)) return
      e.preventDefault()
      dragOver.value = target
    },
    onDragleave() {
      if (dragOver.value === target) dragOver.value = null
    },
    async onDrop(e: DragEvent) {
      dragOver.value = null
      const raw = e.dataTransfer?.getData(DRAG_TYPE)
      if (!raw) return
      e.preventDefault()
      const { folders: dragged, photos, sourceId }: DragPayload = JSON.parse(raw)
      const destination = [...folders.children.value, ...folders.path.value].find(
        (f) => f.nsId === target,
      )
      if (
        destination?.sourceId !== undefined &&
        destination.sourceId !== (sourceId ?? folders.current.value?.sourceId)
      ) {
        toast.error('Moving between storage sources is not supported.')
        return
      }
      const folderIds = dragged.filter((id) => id !== target)
      const photoIds = target === nsId.value ? [] : photos
      if (!folderIds.length && !photoIds.length) return
      selectMode.value = false
      const moved = await mutate(
        () =>
          Promise.all([
            ...folderIds.map((id) => folders.move(id, target)),
            ...photoIds.map((id) => library.moveTo(id, target)),
          ]),
        'Location Updated!',
        'Update Error!',
      )
      if (moved && photoIds.length) await queryPhotos()
    },
  }
}

// --- Download a folder ----------------------------------------------------------------------------
function downloadFolder(folder: FolderInfo) {
  downloadNative(`/namespace/downloadNs/${encodeURIComponent(auth.token ?? '')}`, {
    nsId: folder.nsId,
  })
}

useStorageRevision(
  async () => {
    try {
      await folders.refresh()
    } catch (e) {
      if (!(e instanceof ApiError) || ![400, 404, 409].includes(e.msgCode)) throw e
      await router.replace({ path: '/home/HomePart' })
      return
    }
    await queryPhotos()
    await pins.load(true).catch(() => {})
  },
  () =>
    pageLoading.value ||
    selectMode.value ||
    !!selectedCount.value ||
    !!renaming.value ||
    !!deleting.value ||
    dragging.value ||
    reorder.active.value ||
    folders.ordering.value,
)

// Upload state belongs to the application, so navigating never cancels a transfer.
function startUpload() {
  uploads.start(nsId.value, title.value)
}
watch(
  () => uploads.revision,
  async () => {
    if (nsId.value > 0) await Promise.all([folders.refresh(), queryPhotos()])
  },
)
watch(
  () => route.query.folder,
  (value) => {
    if (route.name === 'home' && route.params.part !== 'HomePart') return
    if (Number(value) === nsId.value && !pageLoading.value && !pageError.value) return
    void loadLocation(value)
  },
  { immediate: true },
)
</script>

<template>
  <div class="flex min-h-full flex-col">
    <!-- Where you are, plus a way to search, pinned over the library on wide screens. -->
    <div
      class="bg-card sticky top-0 z-20 hidden h-14 shrink-0 items-center gap-4 border-b px-10 md:flex"
    >
      <nav aria-label="Folder path" class="flex min-w-0 flex-wrap items-center gap-1 text-sm">
        <template v-for="(item, i) in folders.path.value" :key="item.nsId">
          <ChevronRight v-if="i" class="text-muted-foreground/70 size-3.5" aria-hidden="true" />
          <span
            v-if="i === folders.path.value.length - 1"
            aria-current="page"
            class="px-1.5 py-1 font-medium"
            >{{ folderName(item, i) }}</span
          >
          <button
            v-else
            type="button"
            :class="
              cn(
                'text-muted-foreground hover:bg-accent hover:text-accent-foreground rounded-md border border-transparent px-1.5 py-1 transition-colors',
                dragging && 'border-muted-foreground/40 border-dashed',
                dragOver === item.nsId && 'bg-primary/15 border-primary border-solid',
              )
            "
            v-bind="dropOn(item.nsId)"
            @click="go(item.nsId, item.nsName)"
          >
            {{ folderName(item, i) }}
          </button>
        </template>
      </nav>
    </div>

    <div
      v-if="nsId === -1 && pageLoading"
      class="flex justify-center py-24"
      role="status"
      aria-label="Loading"
    >
      <Loader2 class="text-muted-foreground size-8 animate-spin" />
    </div>

    <!-- Right-clicking (or long-pressing) empty space offers upload / new folder. -->
    <ContextMenu>
      <ContextMenuTrigger as-child>
        <div
          v-show="nsId !== -1 || pageError"
          class="flex w-full flex-1 flex-col gap-8 px-4 pt-4 pb-32 md:gap-10 md:px-10 md:pt-8"
        >
          <div class="flex flex-col gap-1">
            <button
              v-if="parent"
              type="button"
              class="text-muted-foreground -ml-1 flex h-7 items-center gap-0.5 self-start text-sm md:hidden"
              @click="go(parent.folder.nsId, parent.folder.nsName)"
            >
              <ChevronLeft class="size-4" aria-hidden="true" />{{
                folderName(parent.folder, parent.i)
              }}
            </button>
            <PageHeader
              :eyebrow="isRoot ? undefined : 'Folder'"
              :title="title"
              :description="summary"
            >
              <Button as-child variant="outline" class="md:hidden"
                ><RouterLink to="/home/CategoryPart"><Grid3X3 />Category</RouterLink></Button
              >
              <span class="hidden items-center gap-2 md:flex">
                <ViewToggle />
                <Button variant="outline" @click="startCreate"><FolderPlus /> New Folder</Button>
                <Button @click="startUpload"><Upload /> Upload</Button>
              </span>
            </PageHeader>
          </div>

          <div
            v-if="sourceHealth.error.value || sourceHealthMessage(folderHealth?.state)"
            role="status"
            class="my-3 flex flex-wrap items-center gap-3 rounded-lg border border-orange-400/40 bg-orange-500/10 p-4 text-sm text-orange-800 dark:text-orange-200"
          >
            <span class="flex-1"
              >{{ sourceHealth.error.value || sourceHealthMessage(folderHealth?.state)
              }}<span v-if="folderHealth?.checkedAt" class="mt-1 block text-xs"
                >Checked {{ new Date(folderHealth.checkedAt).toLocaleTimeString() }}</span
              ></span
            >
            <Button
              variant="outline"
              :disabled="sourceHealth.busy.value"
              @click="sourceHealth.refresh(true)"
              >Check again</Button
            >
          </div>
          <p
            v-if="pageError"
            role="alert"
            class="text-muted-foreground flex items-center gap-3 py-10"
          >
            Could not load this folder.<Button variant="outline" @click="retryContent"
              >Retry</Button
            >
          </p>
          <div
            v-else-if="pageLoading"
            role="status"
            aria-label="Loading folder"
            class="flex justify-center py-10"
          >
            <Loader2 class="text-muted-foreground size-6 animate-spin" />
          </div>
          <EmptyState
            v-else-if="!folders.children.value.length && !library.photos.value.length"
            title="Nothing Here"
            class="py-16"
          />
          <section
            v-if="folders.children.value.length && !pageLoading && !pageError"
            aria-labelledby="folders-h"
            class="flex flex-col gap-3"
          >
            <div class="flex items-baseline gap-2">
              <h2 id="folders-h" class="text-base font-semibold">Folders</h2>
              <span v-if="folders.children.value.length" class="text-muted-foreground text-sm">{{
                folders.children.value.length
              }}</span>
            </div>

            <ul
              ref="folderGrid"
              data-folder-order-grid
              :data-layout="viewMode"
              :style="
                viewMode === 'compact'
                  ? { ...compactStyle, '--folder-height': `${compactFolderHeight}px` }
                  : undefined
              "
              :class="
                viewMode === 'list'
                  ? 'flex flex-col gap-1'
                  : '-mx-4 flex gap-3 overflow-x-auto px-4 pb-1 [scrollbar-width:none] sm:mx-0 sm:grid sm:grid-cols-3 sm:gap-4 sm:overflow-visible sm:px-0 sm:pb-0 lg:grid-cols-4 2xl:grid-cols-[repeat(auto-fill,minmax(180px,1fr))]'
              "
            >
              <li
                v-for="(folder, i) in folders.children.value"
                :key="folder.nsId"
                :data-order-id="folder.nsId"
                :class="[
                  'animate-rise group relative',
                  reorder.moving.value === folder.nsId &&
                    reorder.before.value !== undefined &&
                    'z-20 opacity-80',
                  viewMode !== 'list' && 'flex w-36 shrink-0 sm:w-auto',
                  viewMode === 'compact' && 'compact-folder',
                ]"
                :style="{
                  animationDelay: `${Math.min(i, 12) * 30}ms`,
                  order: previewOrder?.get(folder.nsId),
                }"
              >
                <button
                  type="button"
                  class="folder-reorder-handle text-foreground/55 hover:bg-background/85 hover:text-foreground focus-visible:ring-ring absolute top-1.5 right-1.5 z-10 grid size-7 touch-none place-items-center rounded-full opacity-0 transition-[opacity,background-color,color] duration-150 outline-none group-focus-within:opacity-100 group-hover:opacity-100 hover:shadow-sm hover:backdrop-blur-sm focus-visible:opacity-100 focus-visible:ring-2 [@media(hover:none)]:opacity-100"
                  :class="
                    reorder.moving.value === folder.nsId
                      ? 'bg-background/85 text-foreground cursor-grabbing opacity-100 shadow-sm'
                      : 'cursor-grab'
                  "
                  :aria-label="`Reorder ${folder.nsName}`"
                  title="Drag to reorder; use arrow keys to adjust, Home or End to move to an edge"
                  :disabled="reorder.saving.value"
                  :draggable="false"
                  @pointerdown="reorder.down($event, folder.nsId)"
                  @pointermove="reorder.move"
                  @pointerup="reorder.up"
                  @pointercancel="reorder.cancel"
                  @lostpointercapture="reorder.cancel"
                  @keydown="reorder.key($event, folder.nsId)"
                  @click.stop
                  @contextmenu.stop
                >
                  <GripVertical class="size-4" aria-hidden="true" />
                </button>
                <ContextMenu>
                  <ContextMenuTrigger as-child>
                    <button
                      type="button"
                      :data-folder-id="folder.nsId"
                      :aria-pressed="selectMode ? selected.includes(folder.nsId) : undefined"
                      :class="
                        cn(
                          'group bg-card relative flex w-full text-left text-sm shadow-xs transition-[border-color,box-shadow,translate] duration-200 outline-none focus-visible:ring-3 focus-visible:ring-ring/50',
                          viewMode === 'list'
                            ? 'hover:bg-accent h-11 items-center gap-3 rounded-lg border py-0 pl-3 pr-10'
                            : 'hover:border-primary flex-col overflow-hidden rounded-[14px] border hover:-translate-y-0.5 hover:shadow-sm',
                          (selected.includes(folder.nsId) || dragOver === folder.nsId) &&
                            'border-primary ring-primary ring-1',
                        )
                      "
                      :draggable="!folder.isMount"
                      v-bind="dropOn(folder.nsId)"
                      @dragstart="dragFolder($event, folder)"
                      @click="openFolder(folder)"
                      @contextmenu.stop
                    >
                      <span
                        v-if="folder.isMount && viewMode !== 'list'"
                        class="folder-preview grid h-24 place-items-center sm:h-32"
                        :class="mountColor(folder.sourceType)"
                        ><component
                          :is="mountIcon(folder.sourceType)"
                          class="size-10"
                          aria-hidden="true"
                      /></span>
                      <span
                        v-else-if="viewMode !== 'list' && covers.get(folder.nsId)?.ids.length"
                        class="folder-preview bg-muted grid h-24 grid-cols-[2fr_1fr] grid-rows-2 gap-0.5 sm:h-32"
                        aria-hidden="true"
                      >
                        <img
                          v-for="(id, k) in covers.get(folder.nsId)!.ids"
                          :key="id"
                          :src="photoUrl(id, 'renderThumbnail')"
                          alt=""
                          loading="lazy"
                          :class="[
                            'size-full object-cover transition-transform duration-300 group-hover:scale-[1.03]',
                            (k === 0 || covers.get(folder.nsId)!.ids.length < 3) && 'row-span-2',
                            covers.get(folder.nsId)!.ids.length === 1 && 'col-span-2',
                          ]"
                        />
                      </span>
                      <span
                        v-else-if="viewMode !== 'list'"
                        class="folder-preview bg-accent/60 text-primary grid h-24 place-items-center sm:h-32"
                        aria-hidden="true"
                      >
                        <Folder
                          class="size-10 stroke-[1.5] transition-transform duration-300 group-hover:scale-0"
                        />
                        <FolderOpen
                          class="absolute size-10 scale-0 stroke-[1.5] transition-transform duration-300 group-hover:scale-100"
                        />
                      </span>
                      <component
                        :is="mountIcon(folder.sourceType)"
                        v-else-if="folder.isMount"
                        class="size-4 shrink-0"
                        :class="mountColor(folder.sourceType)"
                        aria-hidden="true"
                      /><Folder v-else class="text-primary size-4 shrink-0" aria-hidden="true" />
                      <span
                        :class="
                          viewMode !== 'list'
                            ? 'folder-caption flex min-w-0 w-full items-center gap-2 px-3.5 py-3'
                            : 'flex min-w-0 flex-1 items-center gap-2'
                        "
                      >
                        <span
                          :class="
                            viewMode !== 'list'
                              ? 'flex min-w-0 flex-col'
                              : 'flex min-w-0 flex-1 items-baseline gap-2'
                          "
                        >
                          <span
                            v-if="folder.isMount"
                            class="mount-label mr-1 w-fit rounded px-1 text-xs"
                            :class="mountColor(folder.sourceType)"
                            >{{ mountLabel(folder.sourceType) }}</span
                          ><span class="truncate font-medium" :title="folder.nsName">{{
                            folder.nsName
                          }}</span>
                          <span
                            v-if="
                              folder.isMount &&
                              sourceHealthMessage(
                                sourceHealth.states.value[folder.sourceId ?? 0]?.state,
                              )
                            "
                            class="text-xs text-orange-700 dark:text-orange-300"
                            :title="
                              sourceHealthMessage(
                                sourceHealth.states.value[folder.sourceId ?? 0]?.state,
                              )
                            "
                            >Storage unavailable</span
                          >
                          <span
                            v-if="covers.get(folder.nsId)"
                            class="folder-count text-muted-foreground text-xs"
                            >{{ plural(covers.get(folder.nsId)!.count, 'item') }}</span
                          >
                        </span>
                        <span
                          v-if="selectMode"
                          role="checkbox"
                          :aria-checked="selected.includes(folder.nsId)"
                          :aria-label="`Select ${folder.nsName}`"
                          :class="
                            cn(
                              'animate-in fade-in zoom-in-75 ml-auto grid size-5 shrink-0 place-items-center rounded-full border-2 transition-colors',
                              selected.includes(folder.nsId)
                                ? 'bg-primary border-primary text-primary-foreground'
                                : 'border-input',
                            )
                          "
                          @click.stop="toggleSelected(folder.nsId)"
                          ><Check
                            v-if="selected.includes(folder.nsId)"
                            class="size-3"
                            stroke-width="3"
                            aria-hidden="true"
                        /></span>
                      </span>
                    </button>
                  </ContextMenuTrigger>
                  <ContextMenuContent>
                    <ContextMenuItem
                      :disabled="pins.saving"
                      @select="
                        pins.has(folder.nsId) ? pins.unpin(folder.nsId) : pins.pin(folder.nsId)
                      "
                    >
                      <PinOff v-if="pins.has(folder.nsId)" /><Pin v-else />
                      {{ pins.has(folder.nsId) ? 'Unpin' : 'Pin to sidebar' }}
                    </ContextMenuItem>
                    <ContextMenuItem :disabled="folder.isMount" @select="selectFolder(folder)">
                      <SquareCheck /> {{ selected.includes(folder.nsId) ? 'Deselect' : 'Select' }}
                    </ContextMenuItem>
                    <ContextMenuItem @select="showDetails(folder)"
                      ><Info /> Details</ContextMenuItem
                    >
                    <ContextMenuItem :disabled="folder.isMount" @select="startRename(folder)"
                      ><Pencil /> Rename</ContextMenuItem
                    >
                    <ContextMenuItem @select="downloadFolder(folder)"
                      ><Download /> Download</ContextMenuItem
                    >
                    <ContextMenuItem :disabled="folder.isMount" @select="startMove(folder)"
                      ><FolderInput /> Move To</ContextMenuItem
                    >
                    <ContextMenuItem
                      variant="destructive"
                      :disabled="folder.isMount"
                      @select="deleting = folder"
                      ><Trash2 /> Delete</ContextMenuItem
                    >
                  </ContextMenuContent>
                </ContextMenu>
              </li>
            </ul>
            <p class="sr-only" role="status">{{ reorder.announcement.value }}</p>
          </section>

          <MediaList
            v-show="library.photos.value.length && !pageLoading && !pageError"
            ref="mediaList"
            :context="title"
            :ns-or-not="true"
            :detach-enabled="false"
            v-model:select-mode="selectMode"
            hide-bar
            hide-toggle
            group-by-day
            :drag-folders="selected"
            @query-photos="queryPhotos"
          />
        </div>
      </ContextMenuTrigger>
      <ContextMenuContent>
        <ContextMenuItem @select="startUpload"><Upload /> Upload Photo</ContextMenuItem>
        <ContextMenuItem @select="startCreate"><FolderPlus /> Create Folder</ContextMenuItem>
      </ContextMenuContent>
    </ContextMenu>

    <!-- Phones add through one floating button instead of the header actions. -->
    <div
      v-if="addOpen"
      class="pointer-events-auto fixed inset-0 z-20 md:hidden"
      aria-hidden="true"
      data-testid="add-menu-shield"
    />
    <DropdownMenu v-model:open="addOpen">
      <DropdownMenuTrigger as-child>
        <button
          v-show="!selectMode"
          ref="addButton"
          type="button"
          aria-label="More options"
          class="bg-primary text-primary-foreground pointer-events-auto fixed right-4 bottom-[calc(5rem+env(safe-area-inset-bottom))] z-30 grid size-14 place-items-center rounded-2xl shadow-lg transition-transform active:scale-95 md:hidden"
        >
          <Ellipsis class="size-6" aria-hidden="true" />
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent
        align="end"
        side="top"
        class="w-48"
        @pointer-down-outside="
          (e: Event) => addButton?.contains(e.target as Node) && e.preventDefault()
        "
      >
        <DropdownMenuItem @select="startUpload"><Upload /> Upload Photos</DropdownMenuItem>
        <DropdownMenuItem @select="startCreate"><FolderPlus /> New Folder</DropdownMenuItem>
        <DropdownMenuItem @select="viewMode = 'grid'"><LayoutGrid /> Large cards</DropdownMenuItem>
        <DropdownMenuItem @select="viewMode = 'compact'"><Grid3X3 /> Small cards</DropdownMenuItem>
        <DropdownMenuItem @select="viewMode = 'list'"><List /> List view</DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>

    <SelectionBar :open="selectMode" :count="selectedCount" @close="selectMode = false">
      <button type="button" @click="selectAll">Select All</button>
      <button type="button" :disabled="!selectedCount" @click="startMoveSelected">Move</button>
      <DropdownMenu @update:open="(o: boolean) => o && loadGalleries()">
        <DropdownMenuTrigger as-child>
          <button type="button" :disabled="!mediaList?.checkedCount">Add to Gallery</button>
        </DropdownMenuTrigger>
        <DropdownMenuContent side="top" align="center" class="max-h-72 w-56 overflow-y-auto">
          <DropdownMenuItem
            v-for="g in galleries"
            :key="g.gaId"
            @select="addSelectedTo(g.gaId, g.gaName)"
            ><Images /> <span class="truncate">{{ g.gaName }}</span></DropdownMenuItem
          >
          <p v-if="!galleries.length" class="text-muted-foreground px-2 py-1.5 text-sm">
            No galleries yet
          </p>
        </DropdownMenuContent>
      </DropdownMenu>
      <button type="button" :disabled="!selectedCount" @click="downloadSelected">Download</button>
      <button
        type="button"
        class="text-red-300 dark:text-red-700"
        :disabled="!selectedCount"
        @click="confirmDeleteSelected = true"
      >
        Delete
      </button>
    </SelectionBar>

    <Dialog v-model:open="creating">
      <DialogContent class="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>New Folder</DialogTitle>
          <DialogDescription class="sr-only">It goes inside {{ title }}.</DialogDescription>
        </DialogHeader>
        <form class="flex flex-col gap-2" @submit.prevent="createFolder">
          <Label for="new-folder-name">Name</Label>
          <Input id="new-folder-name" v-model="newName" placeholder="Folder Name" autofocus />
        </form>
        <DialogFooter>
          <Button variant="outline" @click="creating = false">Cancel</Button>
          <Button @click="createFolder">Create</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>

    <Dialog :open="!!renaming" @update:open="renaming = null">
      <DialogContent class="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Rename Folder</DialogTitle>
          <DialogDescription class="sr-only"
            >Choose a new name for {{ renaming?.nsName }}.</DialogDescription
          >
        </DialogHeader>
        <form class="flex flex-col gap-2" @submit.prevent="renameFolder">
          <Label for="rename-folder">Name</Label>
          <Input id="rename-folder" v-model="renameTo" placeholder="Folder Name" />
        </form>
        <DialogFooter>
          <Button variant="outline" @click="renaming = null">Cancel</Button>
          <Button @click="renameFolder">Update Name</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>

    <AlertDialog :open="!!deleting" @update:open="deleting = null">
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>Delete {{ deleting?.nsName }}?</AlertDialogTitle>
          <AlertDialogDescription>
            Every file and folder inside it, including non-media files not shown in Photoly, will be
            deleted. On shared mounts, this also affects other users of the actual folder. This
            can't be undone.
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>Cancel</AlertDialogCancel>
          <Button variant="destructive" @click="deleteFolder">Delete</Button>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>

    <AlertDialog v-model:open="confirmDeleteSelected">
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>Delete {{ plural(selectedCount, 'item') }}?</AlertDialogTitle>
          <AlertDialogDescription>
            Selected folders are deleted with everything inside them, including non-media files.
            Shared mounts also affect other users of the actual folder. This can't be undone.
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>Cancel</AlertDialogCancel>
          <Button variant="destructive" @click="deleteSelected">Delete</Button>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>

    <MoveToShowFolder
      ref="movePicker"
      :original-ns-id="movingFolder?.nsId"
      :source-id="folders.current.value?.sourceId"
      :disable-org-ns-id="true"
      :count="movingFolder ? 1 : selectedCount"
      :item-name="movingFolder?.nsName"
      @move-to-update="moveFolder"
    />
    <FolderDetails :folder="detailsFolder" @close="closeDetails" />
  </div>
</template>

<style scoped>
.compact-folder {
  width: 72px;
}
.compact-folder > button[data-folder-id] {
  height: var(--folder-height);
  border-radius: 8px;
  font-size: 12px;
  gap: 0;
}
.compact-folder .folder-preview {
  height: auto;
  min-height: 0;
  flex: 1;
}
.compact-folder .folder-preview svg {
  width: 20px;
  height: 20px;
}
.compact-folder .folder-caption {
  padding: 2px 4px;
  gap: 0;
  height: 32px;
  flex-shrink: 0;
}
.compact-folder .folder-caption > span:first-child {
  width: 100%;
}
.compact-folder .folder-caption .truncate {
  line-height: 14px;
}
.compact-folder .folder-count,
.compact-folder .mount-label {
  font-size: 11px;
  line-height: 14px;
}
.compact-folder .mount-label {
  order: 1;
  width: fit-content;
  max-width: 100%;
  overflow: hidden;
  white-space: nowrap;
}
.compact-folder [role='checkbox'] {
  position: absolute;
  top: 4px;
  left: 4px;
}
@media (min-width: 640px) {
  .compact-folder {
    width: auto;
  }
}
</style>
