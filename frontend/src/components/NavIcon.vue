<script setup>
const props = defineProps({
  name: { type: String, required: true },
  size: { type: [Number, String], default: 22 },
})

const icons = {
  home: {
    color: '#d98b2b',
    paths: ['M3 11 12 3l9 8', 'M5.5 9.5V21h13V9.5', 'M10 21v-6h4v6'],
  },
  customers: {
    color: '#7a4fb3',
    paths: ['M12 12a4 4 0 1 0 0-8 4 4 0 0 0 0 8Z', 'M4 21a8 8 0 0 1 16 0', 'M18.5 5.5a3 3 0 0 1 0 5.8', 'M19 15.2a6 6 0 0 1 2.5 4.8'],
  },
  invoices: {
    color: '#2f8f6b',
    paths: ['M6 2h9l4 4v16H6z', 'M15 2v4h4', 'M9 12h7', 'M9 16h7'],
  },
  vendors: {
    color: '#2e8b8b',
    paths: ['M3 9h18l-1.4-5H4.4z', 'M5 9v11h14V9', 'M8 20a1.5 1.5 0 1 0 0-3 1.5 1.5 0 0 0 0 3Z', 'M17 20a1.5 1.5 0 1 0 0-3 1.5 1.5 0 0 0 0 3Z'],
  },
  expenses: {
    color: '#c0563f',
    paths: ['M12 2a10 10 0 1 0 0 20 10 10 0 0 0 0-20Z', 'M14.3 8.4c-.6-.8-1.4-1.2-2.4-1.2-1.4 0-2.4.7-2.4 1.8 0 2.6 5 1.1 5 3.8 0 1.2-1.1 2-2.6 2-1.1 0-2-.4-2.6-1.3', 'M12 5.6v12.8'],
  },
  items: {
    color: '#d38a2f',
    paths: ['M12 2 3 7v10l9 5 9-5V7z', 'M3 7l9 5 9-5', 'M12 12v10'],
  },
  banking: {
    color: '#3c6fae',
    paths: ['M3 10 12 4l9 6', 'M5 10v9', 'M10 10v9', 'M14 10v9', 'M19 10v9', 'M3 21h18'],
  },
  accounts: {
    color: '#3a7ab5',
    paths: ['M4 3h16v18H4z', 'M4 8h16', 'M8 12h8', 'M8 16h8'],
  },
  reports: {
    color: '#4b8cc4',
    paths: ['M3 21h18', 'M6 17V9', 'M11 17V4', 'M16 17v-6', 'M20 17v-3'],
  },
  company: {
    color: '#5c6f8a',
    paths: ['M4 21V4h10v17', 'M14 9h6v12', 'M7 8h2', 'M11 8h1', 'M7 12h2', 'M11 12h1', 'M7 16h2', 'M11 16h1', 'M17 13h1', 'M17 17h1'],
  },
  estimates: {
    color: '#6b7f3a',
    paths: ['M6 2h9l4 4v16H6z', 'M15 2v4h4', 'M9 11h7', 'M9 15h5', 'M9 18h3'],
  },
  'purchase-orders': {
    color: '#8a5a3c',
    paths: ['M4 3h16v18H4z', 'M8 3v18', 'M4 8h16', 'M11 12h6', 'M11 16h4'],
  },
  bills: {
    color: '#b1662f',
    paths: ['M5 2h14v20l-3-2-4 2-4-2-3 2z', 'M8 7h8', 'M8 11h8', 'M8 15h5'],
  },
  inventory: {
    color: '#557a45',
    paths: ['M3 7 12 2l9 5v10l-9 5-9-5z', 'M3 7l9 5 9-5', 'M12 12v10', 'M7.5 4.5l9 5'],
  },
  time: {
    color: '#3f6f9c',
    paths: ['M12 2a10 10 0 1 0 0 20 10 10 0 0 0 0-20Z', 'M12 6v6l4 2'],
  },
  tax: {
    color: '#7a5aa8',
    paths: ['M6 3h12v18l-3-2-3 2-3-2-3 2z', 'M9 8h6', 'M9 12h6', 'M9 16h3'],
  },
  budgets: {
    color: '#2f7a6b',
    paths: ['M4 20h16', 'M6 20V11', 'M11 20V5', 'M16 20v-6', 'M20 20v-9', 'M3 7h7', 'M3 7l3-3', 'M3 7l3 3'],
  },
  recurring: {
    color: '#4a6fa5',
    paths: ['M20 12a8 8 0 1 1-2.4-5.7', 'M20 4v5h-5', 'M12 8v4l3 2'],
  },
  reminders: {
    color: '#c07a2c',
    paths: ['M12 3a6 6 0 0 0-6 6v4l-2 3h16l-2-3V9a6 6 0 0 0-6-6Z', 'M10 19a2 2 0 0 0 4 0'],
  },
  attachments: {
    color: '#a76b2f',
    paths: ['M5 3h8l4 4v14H5z', 'M13 3v4h4', 'M8 12h7', 'M8 16h7'],
  },
  audit: {
    color: '#5d6f8c',
    paths: ['M5 3h14v18H5z', 'M9 8h6', 'M9 12h6', 'M9 16h4', 'M3 6v14h14'],
  },
  reconciliation: {
    color: '#3f7f8f',
    paths: ['M4 20h16', 'M6 20V9h12v11', 'M9 9V6h6v3', 'M9 13l2 2 4-4'],
  },
  'sales-receipt': {
    color: '#2f8f6b',
    paths: ['M5 3h11l3 3v15H5z', 'M8 9h8', 'M8 13h8', 'M8 17h5', 'M3 7v14h4'],
  },
  'credit-memo': {
    color: '#b5652d',
    paths: ['M5 3h11l3 3v15H5z', 'M8 12h8', 'M12 8v8', 'M15 2v4h4', 'M5 7h4'],
  },
  journal: {
    color: '#5b6e88',
    paths: ['M5 3h14v18H5z', 'M4 6v15h15', 'M8 9h8', 'M8 13h8', 'M8 17h5'],
  },
  payroll: {
    color: '#2f7f5b',
    paths: ['M3 20h18', 'M6 20V8h12v12', 'M9 8V5h6v3', 'M9 12h6', 'M9 16h4'],
  },
  'bank-feeds': {
    color: '#3b78a8',
    paths: ['M4 7a8 8 0 0 1 14-3', 'M20 4v4h-4', 'M20 17a8 8 0 0 1-14 3', 'M4 20v-4h4', 'M8 12h8', 'M12 8v8'],
  },
  users: {
    color: '#5b6e88',
    paths: ['M9 11a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7Z', 'M2.5 21a6.5 6.5 0 0 1 13 0', 'M16 4.5a3.5 3.5 0 0 1 0 6.6', 'M17 15a6 6 0 0 1 4.5 5.8'],
  },
}

const icon = () => icons[props.name] || icons.reports
</script>

<template>
  <svg
    :width="size"
    :height="size"
    viewBox="0 0 24 24"
    fill="none"
    :stroke="icon().color"
    stroke-width="1.7"
    stroke-linecap="round"
    stroke-linejoin="round"
    aria-hidden="true"
  >
    <path v-for="(d, i) in icon().paths" :key="i" :d="d" />
  </svg>
</template>
