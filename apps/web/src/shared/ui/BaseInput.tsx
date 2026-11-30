import type { ComponentProps } from 'react'

export function BaseInput({ className = '', ...props }: ComponentProps<'input'>) {
  return <input className={`tf-input ${className}`} {...props} />
}
