import type { ComponentProps } from 'react'

export function BaseButton({ className = '', type = 'button', ...props }: ComponentProps<'button'>) {
  return <button type={type} className={`tf-button ${className}`} {...props} />
}
