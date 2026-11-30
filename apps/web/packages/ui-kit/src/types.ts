export type TableAlign = 'left' | 'center' | 'right'

export type SelectOption = {
  value: string
  label: string
}

export type TabItem = {
  value: string
  label: string
}

export type TableColumn = {
  key: string
  label: string
  align?: TableAlign
}

export type TableRow = Record<string, unknown> & { children?: TableRow[] }
