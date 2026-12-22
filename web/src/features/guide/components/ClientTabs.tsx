/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { useState } from 'react'

import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'

import { CLIENTS } from '../data'
import { CopyButton } from './CopyButton'
import { resolveFieldValue } from './EndpointCard'

interface ClientTabsProps {
  origin: string
}

/** 多客户端配置指南：Tabs 切换不同客户端的操作步骤与填写字段。 */
export function ClientTabs({ origin }: ClientTabsProps) {
  const [active, setActive] = useState(CLIENTS[0].id)

  return (
    <Tabs value={active} onValueChange={setActive} className='w-full'>
      <TabsList className='flex h-auto w-full flex-wrap'>
        {CLIENTS.map((client) => (
          <TabsTrigger key={client.id} value={client.id} className='text-xs'>
            {client.name}
          </TabsTrigger>
        ))}
      </TabsList>

      {CLIENTS.map((client) => (
        <TabsContent key={client.id} value={client.id} className='mt-5 space-y-5'>
          <p className='text-muted-foreground/70 text-sm'>{client.intro}</p>

          <ol className='space-y-2.5'>
            {client.steps.map((step, index) => (
              <li key={index} className='flex gap-3 text-sm leading-relaxed'>
                <span className='bg-primary/10 text-primary flex size-5 shrink-0 items-center justify-center rounded-full text-xs font-semibold'>
                  {index + 1}
                </span>
                <span>{step}</span>
              </li>
            ))}
          </ol>

          <div className='space-y-3'>
            {client.fields.map((field) => {
              const value = resolveFieldValue(field.kind, field.staticValue, origin)
              return (
                <div
                  key={field.label}
                  className='bg-muted/40 space-y-1.5 rounded-xl border p-3.5'
                >
                  <div className='flex items-center justify-between gap-3'>
                    <span className='text-sm font-medium'>{field.label}</span>
                    <CopyButton text={value} />
                  </div>
                  <code className='text-muted-foreground block break-all text-xs'>
                    {value}
                  </code>
                  {field.hint && (
                    <p className='text-muted-foreground/70 text-xs'>{field.hint}</p>
                  )}
                </div>
              )
            })}
          </div>

          {client.note && (
            <p className='text-muted-foreground/70 border-l-2 border-primary/30 pl-3 text-xs leading-relaxed'>
              {client.note}
            </p>
          )}
        </TabsContent>
      ))}
    </Tabs>
  )
}
