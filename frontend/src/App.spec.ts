import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import App from './App.vue'

describe('App shell', () => {
  it('renders TejonMap brand title', () => {
    const wrapper = mount(App)
    expect(wrapper.text()).toContain('TejonMap')
  })
})
