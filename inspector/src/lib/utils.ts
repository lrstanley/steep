import type { ComponentProps, JSXElementConstructor, ReactNode } from 'react'

export { cn } from 'cn'

// Styled is a component's props with className as a plain string, for the
// wrappers that merge their own classes into it.
export type Styled<C extends JSXElementConstructor<any>> = Omit<ComponentProps<C>, 'className'> & { className?: string }

// WithChildren is Styled with plain children, for the wrappers that render
// parts of their own around them.
export type WithChildren<C extends JSXElementConstructor<any>> = Omit<Styled<C>, 'children'> & { children?: ReactNode }
