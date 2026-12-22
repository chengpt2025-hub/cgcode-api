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
import { Link2 } from 'lucide-react'

import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'

import type { EndpointKind } from '../data'
import { CopyButton } from './CopyButton'

/** 依据字段类型与当前站点地址解析出可复制的实际值 */
export function resolveFieldValue(
  kind: EndpointKind,
  staticValue: string | undefined,
  origin: string
): string {
  switch (kind) {
    case 'origin':
      return origin
    case 'origin-v1':
      return `${origin}/v1`
    case 'chat-endpoint':
      return `${origin}/v1/chat/completions`
    default:
      return staticValue ?? ''
  }
}

interface EndpointCardProps {
  origin: string
}

/** 站点接口地址卡片：Base URL 与完整聊天接口地址，均可一键复制。 */
export function EndpointCard({ origin }: EndpointCardProps) {
  const baseUrl = `${origin}/v1`
  const chatEndpoint = `${origin}/v1/chat/completions`

  const rows = [
    { label: 'Base URL（接口地址）', value: baseUrl, hint: '多数 OpenAI 兼容客户端填这个地址。' },
    { label: '完整聊天接口地址', value: chatEndpoint, hint: '需要填写完整接口路径的自定义软件使用这个。' },
  ]

  return (
    <Card>
      <CardHeader>
        <CardTitle className='flex items-center gap-2 text-base'>
          <Link2 className='size-4 text-primary' />
          接口地址
        </CardTitle>
      </CardHeader>
      <CardContent className='space-y-4'>
        {rows.map((row) => (
          <div key={row.label} className='space-y-1.5'>
            <div className='flex items-center justify-between gap-3'>
              <span className='text-sm font-medium'>{row.label}</span>
              <CopyButton text={row.value} />
            </div>
            <div className='bg-muted/60 flex items-center justify-between gap-3 rounded-lg border px-3 py-2'>
              <code className='text-muted-foreground min-w-0 flex-1 break-all text-xs'>
                {row.value}
              </code>
            </div>
            <p className='text-muted-foreground/70 text-xs'>{row.hint}</p>
          </div>
        ))}
        <p className='text-muted-foreground/70 text-xs'>
          提示：部分客户端填 Base URL 需带 /v1，部分原生插件只填域名，以对应客户端的说明为准。
        </p>
      </CardContent>
    </Card>
  )
}
