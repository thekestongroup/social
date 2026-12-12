import { ref } from 'vue'

/**
 * Who you're setting a nickname for, from anywhere (a profile's ⋯ menu, or
 * right-clicking / holding someone's name). The NicknameEditor in the
 * layout shows while it's set.
 */
export const naming = ref<{ id: string; name: string } | null>(null)

export function nameSomeone(user: { id: string; name: string }) {
  naming.value = { id: user.id, name: user.name }
}
