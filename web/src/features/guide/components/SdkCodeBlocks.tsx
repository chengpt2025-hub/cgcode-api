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
import { Terminal } from 'lucide-react'

import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'

import { buildSnippets } from '../data'
import { CopyButton } from './CopyButton'

interface SdkCodeBlocksProps {
  origin: string
}

/** SDK / 命令行代码示例：Python、Node.js、cURL 三个可复制代码块。 */
export function SdkCodeBlocks({ origin }: SdkCodeBlocksProps) {
  const snippets = buildSnippets(origin)
  const [active, setActive] = useState(snippets[0].language)

  return (
    <Tabs value={active} onValueChange={setActive} className='w-full'>
      <TabsList className='flex h-auto w-full flex-wrap'>
        {snippets.map((snippet) => (
          <TabsTrigger
            key={snippet.language}
            value={snippet.language}
            className='text-xs'
          >
            {snippet.label}
          </TabsTrigger>
        ))}
      </TabsList>

      {snippets.map((snippet) => (
        <TabsContent key={snippet.language} value={snippet.language} className='mt-5'>
          <div className='overflow-hidden rounded-xl border bg-zinc-950 dark:bg-zinc-900'>
            <div className='flex items-center justify-between gap-3 border-b border-white/10 px-4 py-2.5'>
              <span className='flex items-center gap-2 text-xs text-zinc-300'>
                <Terminal className='size-3.5' />
                {snippet.label}
              </span>
              <CopyButton
                text={snippet.code}
                className='border-white/15 bg-transparent text-zinc-200 hover:bg-white/10 hover:text-white'
              />
            </div>
            <pre className='overflow-x-auto px-4 py-3.5 text-xs leading-relaxed text-zinc-100'>
              <code>{snippet.code}</code>
            </pre>
          </div>
        </TabsContent>
      ))}
    </Tabs>
  )
}
