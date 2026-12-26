// Vue compiler helpers for the isolated, DOM-free renderer.
export * from '@vue/runtime-core'
export const withModifiers = (fn) => fn
function sync(el, binding, vnode) {
  const update = vnode.props['onUpdate:modelValue']
  const checkbox = vnode.props.type === 'checkbox'
  const value = binding.value
  const option = vnode.props.value
  if (checkbox) el.props.checked = Array.isArray(value) ? value.includes(option) : !!value
  else el.props.value = value
  const event = el.tag === 'select' || checkbox ? 'change' : 'input'
  el.model = (name, target) => {
    if (name !== event) return
    if (checkbox) {
      update(
        Array.isArray(value)
          ? target.checked
            ? [...value, option]
            : value.filter((x) => x !== option)
          : target.checked,
      )
    } else {
      const number = binding.modifiers.number || vnode.props.type === 'number'
      update(number && target.value !== '' ? Number(target.value) : target.value)
    }
  }
}
export const vModelText = { mounted: sync, updated: sync }
export const vModelSelect = vModelText
export const vModelCheckbox = vModelText
