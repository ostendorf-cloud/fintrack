import { createGovueI18n } from '@ostendorf-cloud/govue'
import { render, screen, within } from '@testing-library/vue'
import { describe, expect, it } from 'vitest'
import type { Component } from 'vue'

import { fixtureTrend } from '../api/fixtures'
import { createAppI18n } from '../i18n'
import dashboard from '../i18n/locales/en/dashboard.json'
import projects from '../i18n/locales/en/projects.json'
import BudgetMeter from './BudgetMeter.vue'
import CategoryBars from './CategoryBars.vue'
import TrendChart from './TrendChart.vue'

function mount(component: Component, props: Record<string, unknown>) {
  const i18n = createAppI18n('en')
  return render(component, { props, global: { plugins: [i18n, createGovueI18n({ i18n })] } })
}

describe('BudgetMeter', () => {
  it('fills the share of the budget that is spent', () => {
    mount(BudgetMeter, { cost: '250.00', budget: '1000.00' })

    expect(screen.getByRole('meter')).toHaveAttribute('aria-valuenow', '25')
    expect(screen.queryByText(projects.overBudget)).toBeNull()
  })

  it('is over budget by one cent', () => {
    mount(BudgetMeter, { cost: '1000.01', budget: '1000.00' })

    expect(screen.getByRole('meter')).toHaveAttribute('aria-valuenow', '100')
    expect(screen.getByText(projects.overBudget)).toBeInTheDocument()
  })

  it('keeps a net credit at zero and never over budget', () => {
    mount(BudgetMeter, { cost: '-1500.00', budget: '1000.00' })

    expect(screen.getByRole('meter')).toHaveAttribute('aria-valuenow', '0')
    expect(screen.queryByText(projects.overBudget)).toBeNull()
  })

  it('is not over budget at exactly the budget', () => {
    mount(BudgetMeter, { cost: '1000.00', budget: '1000.00' })

    expect(screen.queryByText(projects.overBudget)).toBeNull()
  })
})

describe('CategoryBars', () => {
  const items = [
    { key: 'a', label: 'Small', amount: '-10.00', currency: 'EUR' },
    { key: 'b', label: 'Large', amount: '-40.00', currency: 'EUR' },
    { key: 'c', label: 'Tiny', amount: '-0.01', currency: 'EUR' },
  ]

  it('sorts by size and writes label and value as text', () => {
    mount(CategoryBars, { items, label: 'Spending' })

    const rows = within(screen.getByRole('list', { name: 'Spending' })).getAllByRole('listitem')
    expect(rows.map((row) => row.textContent.trim())).toEqual([
      'Large-€40.00',
      'Small-€10.00',
      'Tiny-€0.01',
    ])
  })

  it('labels a positive net amount as a credit with an explicit plus', () => {
    mount(CategoryBars, {
      items: [
        { key: 'a', label: 'Refunds', amount: '30.00', currency: 'EUR' },
        { key: 'b', label: 'Food', amount: '-10.00', currency: 'EUR' },
      ],
      label: 'Spending',
    })

    const [refunds, food] = screen.getAllByRole('listitem')
    expect(refunds).toHaveTextContent('+€30.00')
    expect(refunds).toHaveTextContent(dashboard.categories.credit)
    expect(food).toHaveTextContent('-€10.00')
    expect(food).not.toHaveTextContent(dashboard.categories.credit)
  })

  it('scales to the largest amount and keeps a tiny one visible', () => {
    mount(CategoryBars, { items, label: 'Spending' })

    const widths = screen
      .getAllByRole('listitem')
      .map((row) => (row.querySelector('span[style]') as HTMLElement).style.width)
    expect(widths).toEqual(['100%', '25%', '1%'])
  })
})

describe('TrendChart', () => {
  it('draws one column per month and a table with the same values', () => {
    const { container } = mount(TrendChart, { items: fixtureTrend, label: 'Leftover' })

    expect(container.querySelectorAll('svg path')).toHaveLength(3)
    const table = screen.getByRole('table', { hidden: true })
    expect(within(table).getAllByRole('row', { hidden: true })).toHaveLength(4)
    expect(table).toHaveTextContent('-€250.00')
  })

  it('marks only the deficit month as negative', () => {
    const { container } = mount(TrendChart, { items: fixtureTrend, label: 'Leftover' })

    const negative = container.querySelectorAll('path[data-negative]')
    expect(negative).toHaveLength(1)
  })

  it('labels the last point only', () => {
    const { container } = mount(TrendChart, { items: fixtureTrend, label: 'Leftover' })

    const labels = [...container.querySelectorAll('svg text')].filter((node) =>
      /€1,137\.70/.test(node.textContent ?? ''),
    )
    expect(labels).toHaveLength(1)
    // The hover titles carry every value, the visible labels only the last one.
    const visible = [...container.querySelectorAll('svg text')].map((node) => node.textContent)
    expect(visible.join(' ')).not.toContain('€850.00')
  })
})
