import type { ComponentProps } from 'react';
import { cva, type VariantProps } from 'class-variance-authority';
import { cn } from '@/lib/utils';
// 采用 shadcn/ui 的源码组件约定，仅保留当前页面使用的按钮变体。
export const buttonVariants = cva(
  'inline-flex cursor-pointer items-center justify-center gap-2 rounded-xl px-5 py-3 text-sm font-medium transition-colors disabled:cursor-not-allowed disabled:opacity-50 focus-visible:outline-2 focus-visible:outline-offset-4',
  {
    variants: {
      variant: {
        default: 'bg-[#143f35] text-white hover:bg-[#215e4d]',
        outline: 'border border-[#b9ccc1] bg-white text-[#163e36] hover:bg-[#f2faf3]',
        ghost: 'text-[#235949] hover:bg-[#e6f2ea]',
      },
    },
    defaultVariants: { variant: 'default' },
  }
);
// 使用原生按钮保留键盘及表单行为。
export function Button({
  variant,
  className,
  ...props
}: ComponentProps<'button'> & VariantProps<typeof buttonVariants>) {
  return <button className={cn(buttonVariants({ variant }), className)} {...props} />;
}
