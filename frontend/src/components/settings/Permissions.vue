<template>
  <div>
    <h3>{{ $t("settings.permissions") }}</h3>
    <p class="small">{{ $t("settings.permissionsHelp") }}</p>

    <p>
      <input type="checkbox" v-model="admin" />
      {{ $t("settings.administrator") }}
    </p>

    <p>
      <input type="checkbox" :disabled="admin" v-model="props.perm.create" />
      {{ $t("settings.perm.create") }}
    </p>
    <p>
      <input type="checkbox" :disabled="admin" v-model="props.perm.delete" />
      {{ $t("settings.perm.delete") }}
    </p>
    <p>
      <input
        type="checkbox"
        :disabled="admin || props.perm.share"
        v-model="props.perm.download"
      />
      {{ $t("settings.perm.download") }}
    </p>
    <p>
      <input type="checkbox" :disabled="admin" v-model="props.perm.modify" />
      {{ $t("settings.perm.modify") }}
    </p>
    <p v-if="isExecEnabled">
      <input type="checkbox" :disabled="admin" v-model="props.perm.execute" />
      {{ $t("settings.perm.execute") }}
    </p>
    <p>
      <input type="checkbox" :disabled="admin" v-model="props.perm.rename" />
      {{ $t("settings.perm.rename") }}
    </p>
    <p>
      <input type="checkbox" :disabled="admin" v-model="props.perm.share" />
      {{ $t("settings.perm.share") }}
    </p>
  </div>
</template>

<script setup lang="ts">
import { computed, watch } from "vue";
import { enableExec } from "@/utils/constants";

const props = defineProps<{ perm: Permissions }>();

const admin = computed({
  get: () => props.perm.admin,
  set: (value: boolean) => {
    if (value) {
      // The DOM lib also declares a global `Permissions` interface, so the
      // project type merges with it and indexed assignment needs a plain map.
      const perm = props.perm as unknown as Record<string, boolean>;
      for (const key in perm) {
        perm[key] = true;
      }
    }

    props.perm.admin = value;
  },
});

const isExecEnabled = enableExec;

watch(
  () => props.perm,
  () => {
    if (props.perm.share === true) {
      props.perm.download = true;
    }
  },
  { deep: true }
);
</script>
